package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	handoff                 = "handoff"
	wrapUp                  = "wrap-up"
	clearHandoff            = "clear-handoff"
	sessionStart            = "session-start"
	unassignedHandoffPrefix = "unassigned/"
	worktreeTimeout         = 250 * time.Millisecond
	handoffRetry            = 2 * time.Second
)

var errBranchTimeout = errors.New("branch check timed out, refresh the branch and retry")

type handoffTarget struct {
	access, legacy string
	receipt        string
	head           gittransport.Head
	noBranch       bool
}

func (w Workspace) handoffTarget(ctx context.Context, prefs config.Settings, retry bool) (handoffTarget, error) {
	grant, err := w.grantContext(ctx, prefs)
	if err != nil {
		return handoffTarget{}, err
	}
	// A new approval invalidates reviews but keeps the stored handoff.
	path := filepath.Join(prefs.PrivateDir, w.accessFile())
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return handoffTarget{}, errors.New("cannot verify project access")
	}
	receipt, err := filesystem.FileID(path)
	if err != nil {
		return handoffTarget{}, err
	}
	if grant.generation != nil {
		receipt = digestJSON([]any{receipt, grant.generation})
	}
	var head gittransport.Head
	var headErr error
	for _, budget := range []time.Duration{time.Second, handoffRetry} {
		probe, cancel := context.WithTimeout(ctx, budget)
		head, headErr = gittransport.CurrentHead(probe, w.Repo)
		timedOut := errors.Is(probe.Err(), context.DeadlineExceeded)
		cancel()
		if err := ctx.Err(); err != nil {
			return handoffTarget{}, err
		}
		if !timedOut {
			break
		}
		if !retry || budget == handoffRetry {
			return handoffTarget{}, errBranchTimeout
		}
	}
	generation, found, err := filesystem.NewPlan(prefs.PrivateDir).
		ReadLimit("checkouts/"+grant.checkout+".generation", setupFileLimit)
	if err != nil || found != (grant.generation != nil) || !bytes.Equal(generation, grant.generation) {
		return handoffTarget{}, errors.New("project access changed, review the handoff again")
	}
	latest, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, latest) || !info.ModTime().Equal(latest.ModTime()) {
		return handoffTarget{}, errors.New("project access changed, review the handoff again")
	}
	return handoffTarget{
		access:   string(grant.binding),
		legacy:   w.accessFile(),
		receipt:  digestJSON([]any{receipt, info.ModTime().UnixNano()}),
		head:     head,
		noBranch: errors.Is(headErr, gittransport.ErrNoBranch),
	}, nil
}

func (target handoffTarget) key() string {
	if target.head.Ref == "" {
		return ""
	}
	return digestJSON([2]string{target.access, target.head.Ref})
}

func (target handoffTarget) binding() string {
	if target.head.Ref == "" {
		return unassignedHandoffPrefix + target.access
	}
	return service.BranchHandoffPrefix + target.key()
}

func (target handoffTarget) review(revision int64, tree, reminders string) string {
	token := digestJSON(
		[]any{target.binding(), target.receipt, target.head.Commit, target.head.Birth, revision, tree, reminders},
	)
	return fmt.Sprintf("%d.%s", revision, token[:16])
}

func (target handoffTarget) check(ctx context.Context, retry bool) error {
	prefs, w, err := reviewProjectContext(ctx)
	if err != nil {
		return err
	}
	current, err := w.handoffTarget(ctx, prefs, retry)
	if err != nil {
		return err
	}
	if current != target {
		return errors.New("checkout or branch changed, review the handoff again")
	}
	return ctx.Err()
}

// HandoffKey identifies the approved checkout and branch without inspecting worktree files.
func HandoffKey(ctx context.Context) (string, error) {
	prefs, w, err := reviewProjectContext(ctx)
	if err != nil {
		return "", err
	}
	target, err := w.handoffTarget(ctx, prefs, true)
	if err != nil {
		return "", err
	}
	if target.key() == "" {
		return "", gittransport.ErrNoBranch
	}
	return target.key(), nil
}

// BranchHandoff is one private review of the active checkout and local branch.
type BranchHandoff struct {
	Project   string           `json:"project"`
	Status    string           `json:"status"`
	Revision  int64            `json:"revision"`
	Review    string           `json:"review,omitempty"`
	Text      string           `json:"text,omitempty"`
	Branch    string           `json:"branch,omitempty"`
	Base      string           `json:"base,omitempty"`
	Commit    string           `json:"commit,omitempty"`
	Warning   string           `json:"warning,omitempty"`
	Stale     bool             `json:"stale,omitempty"`
	Uncertain bool             `json:"uncertain,omitempty"`
	CanSave   bool             `json:"-"`
	Earlier   []EarlierHandoff `json:"-"`
	target    handoffTarget
	tree      string
	treeErr   error
	reminders string
}

// Key returns the opaque identifier of a reviewed branch or an empty string.
func (v BranchHandoff) Key() string { return v.target.key() }

// Startup has a single short budget. A user reviewing or changing a handoff
// can wait for one more comparison if the first one timed out.
func (w Workspace) handoffTree(ctx context.Context, startup bool) (string, error) {
	for _, budget := range []time.Duration{worktreeTimeout, handoffRetry} {
		probe, cancel := context.WithTimeout(ctx, budget)
		tree := gittransport.Worktree(probe, w.Repo)
		timedOut := errors.Is(probe.Err(), context.DeadlineExceeded)
		cancel()
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if tree != "" {
			return tree, nil
		}
		if !timedOut {
			return "", errors.New("worktree comparison unavailable (2,048 files, 16 MiB max). Check Git and links")
		}
		if startup {
			break
		}
	}
	return "", errors.New("worktree check timed out, refresh the branch and retry")
}

func (w Workspace) loadHandoff(
	ctx context.Context,
	prefs config.Settings,
	target handoffTarget,
	db service.HandoffStore,
	action string,
) (BranchHandoff, error) {
	v := BranchHandoff{
		Project: w.Project, Status: "empty", target: target,
		Branch: strings.TrimPrefix(target.head.Ref, "refs/heads/"), Commit: target.head.Commit,
		CanSave: target.head.Ref != "",
	}
	if !v.CanSave {
		v.Uncertain = true
		v.Warning = "Git metadata unavailable. This checkout handoff is unassigned to any branch."
		if target.noBranch || action != handoff {
			v.Status = "unavailable"
			v.Warning = gittransport.ErrNoBranch.Error()
			return v, nil
		}
	}
	h, err := db.Handoff(ctx, target.binding())
	if err != nil {
		return BranchHandoff{}, err
	}
	v.Revision, v.Text, v.Base = h.Revision, h.Text, h.Base
	if h.Text != "" {
		v.Status = "available"
	}
	if v.CanSave && (action != sessionStart || h.Text != "") {
		v.tree, v.treeErr = w.handoffTree(ctx, action == sessionStart)
		v = v.compare(h)
	}
	if action == sessionStart {
		return v, nil
	}
	if v.CanSave {
		pending, readErr := pendingHandoffReminders(prefs, target.key())
		if readErr == nil {
			v.reminders = digestJSON(pending)
		}
	}
	if v.treeErr != nil {
		v.CanSave = false
	} else {
		v.Review = target.review(h.Revision, v.tree, v.reminders)
	}
	return v, nil
}

func (v BranchHandoff) compare(h service.Handoff) BranchHandoff {
	var warnings []string
	switch {
	case v.target.head.Birth == "" || h.Text != "" && h.Branch == "":
		v.Uncertain = true
		warnings = append(warnings, "Cannot verify whether this branch was recreated.")
	case h.Branch != "" && h.Branch != v.target.head.Birth:
		v.Stale = true
		warnings = append(warnings, "Branch history changed. This branch name may have been reused.")
	}
	if h.Base != "" && h.Base != v.target.head.Commit {
		v.Stale = true
		warnings = append(warnings, "The commit changed.")
	}
	switch {
	case v.treeErr != nil:
		v.Uncertain = true
		warnings = append(warnings, v.treeErr.Error()+".")
	case h.Text != "" && h.Tree == "":
		v.Uncertain = true
		warnings = append(warnings, "Worktree comparison unavailable.")
	case h.Tree != "" && h.Tree != v.tree:
		v.Stale = true
		warnings = append(warnings, "The working tree changed.")
	}
	if len(warnings) > 0 {
		v.Warning = strings.Join(warnings, " ") + " Verify the current tree before relying on previous work."
	}
	return v
}

func (w Workspace) projectHandoff(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	action string,
	args []string,
	out io.Writer,
) error {
	target, err := w.handoffTarget(ctx, prefs, true)
	if err != nil {
		return err
	}
	prefs.Config.ReadOnly = action == handoff
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if action == handoff {
		v, readErr := w.loadHandoff(ctx, prefs, target, db, action)
		if readErr != nil {
			return readErr
		}
		if err = target.check(ctx, true); err != nil {
			return err
		}
		return writeJSON(out, v)
	}
	revision, _, reviewed := strings.Cut(args[0], ".")
	expected, err := strconv.ParseInt(revision, 10, 64)
	if err != nil || expected < 0 || !reviewed && target.head.Ref != "" {
		return errors.New("use the review from cairn agent handoff")
	}
	change := HandoffChange{target: target, revision: expected}
	if reviewed {
		change.review = args[0]
	}
	if action == wrapUp {
		change.text = &args[1]
	}
	h, err := change.save(ctx, prefs, w, db)
	if err != nil {
		return err
	}
	return writeJSON(out, h)
}

// ReadHandoff reads the current branch and checks for a separate legacy review.
func ReadHandoff(ctx context.Context, open OpenStore) (BranchHandoff, error) {
	prefs, w, err := reviewProjectContext(ctx)
	if err != nil {
		return BranchHandoff{}, err
	}
	if open == nil {
		return BranchHandoff{}, errors.New("private storage unavailable")
	}
	target, err := w.handoffTarget(ctx, prefs, true)
	if err != nil {
		return BranchHandoff{}, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return BranchHandoff{}, err
	}
	defer db.DB.Close()
	v, err := w.loadHandoff(ctx, prefs, target, db, cmdStatus)
	if err != nil {
		return BranchHandoff{}, err
	}
	for _, item := range []EarlierHandoff{
		{Label: "Before 0.6", binding: target.access},
		{Label: "Before 0.5", binding: target.legacy},
		{Label: "Unassigned", binding: unassignedHandoffPrefix + target.access},
	} {
		h, readErr := db.Handoff(ctx, item.binding)
		if readErr != nil {
			return BranchHandoff{}, readErr
		}
		if h.Text != "" {
			item.target, item.revision = target, h.Revision
			v.Earlier = append(v.Earlier, item)
		}
	}
	if err = target.check(ctx, true); err != nil {
		return BranchHandoff{}, err
	}
	return v, nil
}

// EarlierHandoff identifies one unassigned checkout summary for local review.
type EarlierHandoff struct {
	Label    string
	target   handoffTarget
	binding  string
	revision int64
}

// Read returns the selected earlier summary while its checkout and revision match.
func (h EarlierHandoff) Read(ctx context.Context, open OpenStore) (string, error) {
	prefs, _, err := reviewProjectContext(ctx)
	if err != nil {
		return "", err
	}
	if open == nil || h.binding == "" {
		return "", errors.New("review the earlier handoff in the approved checkout")
	}
	if err = h.target.check(ctx, true); err != nil {
		return "", err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return "", err
	}
	defer db.DB.Close()
	item, err := db.Handoff(ctx, h.binding)
	if err != nil {
		return "", err
	}
	if item.Revision != h.revision || item.Text == "" {
		return "", errors.New("earlier handoff changed, refresh the branch")
	}
	if err = h.target.check(ctx, true); err != nil {
		return "", err
	}
	return item.Text, nil
}

// Clear removes only the selected earlier revision, leaving branch handoffs intact.
func (h EarlierHandoff) Clear(ctx context.Context, open OpenStore) error {
	if open == nil || h.binding == "" || strings.HasPrefix(h.binding, service.BranchHandoffPrefix) {
		return errors.New("review an earlier handoff first")
	}
	prefs, _, err := reviewProjectContext(ctx)
	if err != nil {
		return err
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if err = h.target.check(ctx, true); err != nil {
		return err
	}
	_, err = service.ReplaceHandoff(ctx, db, h.binding, h.revision, nil)
	return err
}

// HandoffDraft captures only the progress the user chooses to keep.
type HandoffDraft struct{ Decision, Remaining, Next string }

// HandoffChange retains the original branch and revision through confirmation.
type HandoffChange struct {
	target   handoffTarget
	revision int64
	review   string
	text     *string
}

// Prepare previews a new or replacement handoff without writing it.
func (v BranchHandoff) Prepare(d HandoffDraft) (HandoffChange, error) {
	if v.treeErr != nil {
		return HandoffChange{}, v.treeErr
	}
	if !v.CanSave || v.Key() == "" {
		return HandoffChange{}, gittransport.ErrNoBranch
	}
	if strings.TrimSpace(d.Next) == "" {
		return HandoffChange{}, errors.New("enter the next step")
	}
	var parts []string
	if s := strings.TrimSpace(d.Decision); s != "" {
		parts = append(parts, "Decision · "+s)
	}
	if s := strings.TrimSpace(d.Remaining); s != "" {
		parts = append(parts, "Remaining · "+s)
	}
	text := strings.Join(append(parts, "Next · "+strings.TrimSpace(d.Next)), " | ")
	if err := (service.Handoff{Revision: 1, Text: text}).Check(); err != nil {
		return HandoffChange{}, err
	}
	return HandoffChange{
		target: v.target, revision: v.Revision, review: v.Review, text: &text,
	}, nil
}

// PrepareClear previews removal of this branch's handoff only.
func (v BranchHandoff) PrepareClear() (HandoffChange, error) {
	if v.treeErr != nil {
		return HandoffChange{}, v.treeErr
	}
	if !v.CanSave || v.Key() == "" || v.Text == "" {
		return HandoffChange{}, errors.New("no branch handoff to clear")
	}
	return HandoffChange{target: v.target, revision: v.Revision, review: v.Review}, nil
}

// Summary describes the private change before confirmation.
func (c HandoffChange) Summary() string {
	branch := strings.TrimPrefix(c.target.head.Ref, "refs/heads/")
	if c.text == nil {
		return fmt.Sprintf("Clear private handoff for %s · revision %d", branch, c.revision)
	}
	return fmt.Sprintf("Save private handoff for %s · %s\n%s", branch, c.target.head.Commit, *c.text)
}

// Apply rechecks the grant, branch, worktree and revision before writing.
func (c HandoffChange) Apply(ctx context.Context, open OpenStore) (BranchHandoff, error) {
	if c.target.key() == "" || c.review == "" || open == nil {
		return BranchHandoff{}, errors.New("review a branch handoff first")
	}
	prefs, w, err := reviewProjectContext(ctx)
	if err != nil {
		return BranchHandoff{}, err
	}
	if err = c.target.check(ctx, true); err != nil {
		return BranchHandoff{}, err
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return BranchHandoff{}, err
	}
	defer db.DB.Close()
	return c.save(ctx, prefs, w, db)
}

func (c HandoffChange) save(
	ctx context.Context,
	prefs config.Settings,
	w Workspace,
	db service.HandoffStore,
) (BranchHandoff, error) {
	if c.target.noBranch {
		return BranchHandoff{}, gittransport.ErrNoBranch
	}
	state := service.HandoffState{Base: c.target.head.Commit, Branch: c.target.head.Birth}
	if err := c.target.check(ctx, true); err != nil {
		return BranchHandoff{}, err
	}
	var pending map[string][]byte
	var reminderErr error
	var reminders string
	if c.target.key() != "" {
		tree, err := w.handoffTree(ctx, false)
		if err != nil {
			return BranchHandoff{}, err
		}
		state.Tree = tree
		pending, reminderErr = pendingHandoffReminders(prefs, c.target.key())
		if reminderErr == nil {
			reminders = digestJSON(pending)
		}
	}
	if c.review != "" && c.review != c.target.review(c.revision, state.Tree, reminders) {
		return BranchHandoff{}, errors.New(
			"checkout, branch, commit, reminder or working tree changed, review the handoff again",
		)
	}
	// A retry here would reuse the tree from before the timeout.
	if err := c.target.check(ctx, false); err != nil {
		return BranchHandoff{}, err
	}
	h, err := state.Replace(ctx, db, c.target.binding(), c.revision, c.text)
	if err != nil {
		return BranchHandoff{}, err
	}
	status := "cleared"
	if c.text != nil {
		status = statusSaved
	}
	if c.revision == h.Revision {
		status = "unchanged"
	}
	result := BranchHandoff{
		Project:  w.Project,
		Status:   status,
		Revision: h.Revision,
		Base:     h.Base,
		Commit:   c.target.head.Commit,
		Branch:   strings.TrimPrefix(c.target.head.Ref, "refs/heads/"),
	}
	if c.target.head.Ref == "" {
		result.Warning = "Git metadata unavailable. This checkout handoff is unassigned to any branch."
		result.Uncertain = true
	} else if h.Text != "" {
		result.target, result.tree = c.target, h.Tree
		result = result.compare(h)
	}
	if reminderErr != nil || len(pending) != 0 && consumeHandoffReminder(prefs, c.target.key(), pending) != nil {
		result.Warning = strings.TrimSpace(
			"Reminder not confirmed. Choose Dismiss reminder in Branch handoff. " + result.Warning,
		)
	}
	return result, nil
}
