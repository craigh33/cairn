package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// GitPlan is the review of one portable exchange. Private paths stay out of JSON.
type GitPlan struct {
	Binding       backup.Binding `json:"-"`
	Destination   string         `json:"destination"`
	Branch        string         `json:"branch"`
	Folder        string         `json:"folder"`
	Incoming      []string       `json:"incoming,omitempty"`
	Outgoing      []string       `json:"outgoing,omitempty"`
	Pending       []string       `json:"pending,omitempty"`
	PathConflicts []string       `json:"path_conflicts,omitempty"`
	Items         []string       `json:"items,omitempty"`
	Modules       []string       `json:"changed_modules,omitempty"`
	Recipients    []string       `json:"recipients,omitempty"`
	Effects       []string       `json:"settings_effects,omitempty"`
	Code          string         `json:"approval"`

	review        bool
	initial       bool
	choices       map[string]string
	local, remote backup.Inventory
}

// Summary lists changes and the audience for this and subsequent syncs.
func (p *GitPlan) Summary() string {
	var out strings.Builder
	fmt.Fprintf(&out, "Two-way Git sync · %s · %s · %s\n", p.Destination, p.Branch, p.Folder)
	fmt.Fprintf(
		&out,
		"Repository readers can see portable files and history. All-project recipients · %s (local filters apply)\n",
		cmp.Or(strings.Join(p.Recipients, ", "), "none"),
	)
	fmt.Fprintln(&out, backup.OmittedPreferences)
	for _, effect := range p.Effects {
		fmt.Fprintln(&out, effect)
	}
	fmt.Fprintln(
		&out,
		"Opening Cairn, sync and scheduled refresh may publish future portable notes and retirements. New skills, settings and module references need review. Local approvals stay here.",
	)
	fmt.Fprintf(
		&out,
		"Receive · %s\nPublish · %s",
		cmp.Or(strings.Join(p.Incoming, ", "), "none"),
		cmp.Or(strings.Join(p.Outgoing, ", "), "none"),
	)
	if len(p.Modules) > 0 {
		fmt.Fprintf(
			&out,
			"\nChanged subscriptions · %s\nPrevious delivery stops. Managed skills are withdrawn. Review local module access separately.",
			strings.Join(p.Modules, ", "),
		)
	}
	if len(p.PathConflicts) > 0 {
		fmt.Fprintf(
			&out,
			"\nPath conflict · %s\nMove or retire an entry to free its path. Both copies stay in place.",
			strings.Join(p.PathConflicts, ", "),
		)
	}
	if len(p.Pending) > len(p.PathConflicts) {
		conflicts := slices.DeleteFunc(
			slices.Clone(p.Pending),
			func(key string) bool { return slices.Contains(p.PathConflicts, key) },
		)
		fmt.Fprintf(
			&out,
			"\nKeep both pending · %s\nUse cairn repo sync review --local KEY or --remote KEY to choose a side.",
			strings.Join(conflicts, ", "),
		)
	}
	for _, item := range p.Items {
		fmt.Fprintf(&out, "\n%s", item)
	}
	return out.String()
}

// Diff shows a single portable change only when specifically requested.
func (p *GitPlan) Diff(key string) (string, error) {
	if !p.review || !slices.Contains(slices.Concat(p.Incoming, p.Outgoing, p.Pending), key) {
		return "", errors.New("select an item from the Git sync review")
	}
	left, err := p.local.ItemFiles(key)
	if err != nil {
		return "", err
	}
	right, err := p.remote.ItemFiles(key)
	if err != nil {
		return "", err
	}
	names := slices.Concat(slices.Collect(maps.Keys(left)), slices.Collect(maps.Keys(right)))
	slices.Sort(names)
	var out strings.Builder
	for _, name := range slices.Compact(names) {
		a, local := left[name]
		b, remote := right[name]
		if a.Executable != b.Executable {
			fmt.Fprintf(&out, "%s · executable local %t, remote %t\n", name, a.Executable, b.Executable)
		}
		if bytes.Equal(a.Data, b.Data) {
			if !local {
				fmt.Fprintf(&out, "%s · empty file on remote only\n", name)
			} else if !remote {
				fmt.Fprintf(&out, "%s · empty file on local only\n", name)
			}
			continue
		}
		if !utf8.Valid(a.Data) || !utf8.Valid(b.Data) || bytes.IndexByte(a.Data, 0) >= 0 ||
			bytes.IndexByte(b.Data, 0) >= 0 {
			fmt.Fprintf(&out, "%s · binary file omitted\n", name)
			continue
		}
		out.WriteString(udiff.Unified("local/"+name, "remote/"+name, string(a.Data), string(b.Data)))
	}
	return reviewText(out.String()), nil
}

// PrepareGitSync previews initial setup or, with an empty binding, the current connection.
func PrepareGitSync(
	ctx context.Context,
	open OpenStore,
	binding backup.Binding,
	choices ...map[string]string,
) (GitPlan, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return GitPlan{}, err
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return GitPlan{}, err
	}
	defer db.DB.Close()
	p := GitPlan{Binding: binding, review: true, initial: binding.Remote != ""}
	if len(choices) > 1 {
		return GitPlan{}, errors.New("provide one set of Git sync choices")
	}
	if len(choices) > 0 {
		p.choices = maps.Clone(choices[0])
	}
	err = p.exchange(ctx, prefs, db, nil)
	return p, err
}

// Apply reopens both sides and checks the review again before recording consent.
func (p *GitPlan) Apply(ctx context.Context, open OpenStore) error {
	if !p.review || p.Code == "" {
		return errors.New("preview Git sync before approving")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	review := *p
	return review.run(ctx, prefs, open)
}

// RunGitSync runs an already enabled connection without approving any pending items.
func RunGitSync(ctx context.Context, prefs config.Settings, open OpenStore) (GitStatus, error) {
	status, err := GitSyncStatus(prefs)
	if err != nil || !status.Enabled || status.Paused {
		return status, err
	}
	var p GitPlan
	if err = p.run(ctx, prefs, open); err != nil {
		return status, err
	}
	return GitSyncStatus(prefs)
}

func (p *GitPlan) run(ctx context.Context, prefs config.Settings, open OpenStore) error {
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "refresh.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	db, err := GuardDelivery(open)(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	return p.exchange(ctx, prefs, db, nil)
}

// exchange runs under refresh.lock for writes. Never hold the consent lock during a fetch.
func (p *GitPlan) exchange(ctx context.Context, prefs config.Settings, db *repository.Notes, report *SyncReport) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	state, prior, err := readGitState(prefs)
	if err != nil {
		return err
	}
	if !p.review && (state.Paused || state.Binding.Remote == "") {
		return nil
	}
	if err = state.bind(ctx, prefs, db, p); err != nil {
		return err
	}
	local, err := backup.Build(ctx, prefs, backup.Selection{All: true, Sync: true}, nil)
	if err != nil {
		return err
	}
	x, err := backup.OpenExchange(ctx, state.Binding, state.Head != "")
	if err != nil {
		return err
	}
	defer x.Close()
	m, err := state.reconcile(ctx, db, local, x, p)
	if err != nil {
		return err
	}
	p.Incoming, p.Outgoing, p.Pending = m.Incoming, m.Outgoing, m.Pending
	p.PathConflicts = m.PathConflicts
	install, err := state.prepareInstall(prefs, local, m.Local)
	if err != nil {
		return err
	}
	defer install.Close()
	commit, err := x.Stage(ctx, m.Remote)
	if err != nil {
		return err
	}
	access, raw, err := readAccess(prefs)
	if err != nil {
		return err
	}
	if p.review {
		approved := p.Code
		p.describe(state.Binding, local, x, access.Providers, prefs.Portable)
		if len(m.Deadlines) > 0 {
			p.Effects = append(
				p.Effects,
				"Matching dates keep the published expiry identifier. Expired notes stay archived.",
			)
		}
		p.Modules = slices.Sorted(maps.Keys(install.grants))
		p.Code = digestJSON([]any{
			"git-sync", state, prior, raw, install.grants, install.Removals(),
			x.Tips, local.Digest(), m.Local.Digest(), m.Remote.Digest(), p.choices,
		})[:16]
		if approved == "" {
			return nil
		}
		if approved != p.Code {
			return errors.New("git sync review changed, preview again")
		}
	}
	if err = x.Check(ctx); err != nil {
		return err
	}
	if len(x.Remote.Files) > 0 {
		state.Head = x.Tips.Head
	}
	return state.commit(ctx, prefs, db, prior, access.Generation, install, x, m, commit, report)
}

func (p *GitPlan) describe(
	b backup.Binding,
	local backup.Inventory,
	x *backup.Exchange,
	providers []string,
	current config.Preferences,
) {
	p.local, p.remote = local, x.Remote
	p.Binding, p.Destination, p.Branch, p.Folder, p.Recipients = b, b.Remote, b.Branch, b.Folder, providers
	if filepath.IsAbs(b.Remote) {
		p.Destination = localRepoLabel
	}
	keys := slices.Concat(p.Incoming, p.Outgoing, p.Pending)
	slices.Sort(keys)
	p.Items = nil
	left, right := local.Descriptions(), x.Remote.Descriptions()
	for _, key := range slices.Compact(keys) {
		item := fmt.Sprintf("%s · local %s · remote %s", key, cmp.Or(left[key], "absent"), cmp.Or(right[key], "absent"))
		if side := p.choices[key]; side != "" {
			item += " · keep " + side
		}
		p.Items = append(p.Items, item)
	}
	p.Effects = nil
	if !slices.Contains(p.Incoming, "settings") {
		return
	}
	next := x.Preferences
	for _, agent := range service.ProjectAgents() {
		was, now := slices.Contains(current.Providers, agent), slices.Contains(next.Providers, agent)
		access := "project access, startup and capture"
		if agent == claudeTool || agent == codexTool {
			access = "project access, startup, capture and session-end reminders"
		}
		switch {
		case !was && now:
			p.Effects = append(
				p.Effects,
				"Previously approved "+access+" can resume for "+agent+".",
			)
		case was && !now:
			p.Effects = append(p.Effects, "Pause "+access+" for "+agent+".")
		}
	}
	if current.ImportsClaudeTopics() != next.ImportsClaudeTopics() {
		if next.ImportsClaudeTopics() {
			p.Effects = append(p.Effects, "Import Claude Code project topics on this machine.")
		} else {
			p.Effects = append(p.Effects, "Stop importing Claude Code project topics on this machine.")
		}
	}
}

func (s *gitState) commit(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	prior []byte,
	generation string,
	install gitInstall,
	x *backup.Exchange,
	m backup.Merge,
	commit string,
	report *SyncReport,
) error {
	// Keep the journal until installation, publication and local refresh finish.
	consent, err := filesystem.Lock(ctx, prefs.PrivateDir, gitConsentLock)
	if err != nil {
		return err
	}
	defer consent.Close()
	err = s.verify(ctx, prefs, db, prior, generation, install, false)
	if err != nil {
		return err
	}
	retry := s.Journal != nil
	cleanup := len(install.grants) > 0 || retry && s.Journal.Modules
	s.Paused, s.Pending = false, m.Pending
	s.PathConflicts = m.PathConflicts
	removals := install.Removals()
	if len(m.Incoming) > 0 || commit != x.Tips.Head || len(removals) > 0 {
		if retry && len(s.Journal.Deadlines) > 0 {
			maps.Copy(s.Journal.Deadlines, m.Deadlines)
			m.Deadlines = s.Journal.Deadlines
		}
		s.Journal = &gitReceipt{
			Removals:  removals,
			Before:    x.Tips,
			Modules:   cleanup,
			Commit:    commit,
			Local:     m.Local.Digest(),
			Remote:    m.Remote.Digest(),
			Outgoing:  m.Outgoing,
			Agreement: m.Agreement,
			Deadlines: m.Deadlines,
		}
		prior, err = s.save(ctx, prefs, prior)
		if err != nil {
			return err
		}
		if err = install.apply(ctx, prefs, m.Incoming); err != nil {
			return err
		}
	}
	if cleanup {
		if err = afterModuleChange(ctx, prefs, nil); err != nil {
			return err
		}
	}
	if s.Journal != nil {
		err = x.Send(ctx, func() error {
			return s.verify(ctx, prefs, db, prior, generation, install, true)
		})
	}
	if len(m.Incoming) > 0 || retry {
		err = errors.Join(err, s.Journal.refreshGitLibrary(ctx, prefs, db, report))
	}
	if err != nil {
		return err
	}
	s.Head, s.Agreement, s.Journal = commit, m.Agreement, nil
	_, err = s.save(ctx, prefs, prior)
	return err
}

func (j *gitReceipt) refreshGitLibrary(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	prior *SyncReport,
) error {
	current, err := config.ReadSettings("")
	if err != nil || current.Config != prefs.Config {
		return errors.New("local library changed, run cairn sync")
	}
	notes, err := db.ListAll(ctx)
	if err != nil {
		return err
	}
	if len(j.Deadlines) > 0 {
		if err = j.applyDeadlines(ctx, current, db, notes); err != nil {
			return err
		}
	}
	report, err := refreshNotes(ctx, current, db, notes, Workspace{})
	if err != nil {
		return err
	}
	err = publishMemories(ctx, current, db, &report)
	if prior != nil {
		// GitIncoming counts the received changes. Use the final review state after importing them.
		prior.Conflicts, prior.Withheld, prior.HookReview = report.Conflicts, report.Withheld, report.HookReview
		prior.VaultConflicts, prior.VaultPending = report.VaultConflicts, report.VaultPending
		prior.VaultMissing, prior.VaultUnavailable = report.VaultMissing, report.VaultUnavailable
		prior.Portable, prior.ClaudeTopics, prior.VaultNotes = report.Portable, report.ClaudeTopics, report.VaultNotes
		prior.Published += report.Published
		prior.Unchanged = min(prior.Unchanged, report.Unchanged)
		prior.Skipped = prior.SkillSkipped + report.Skipped
	}
	return err
}

func (j *gitReceipt) applyDeadlines(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	notes []models.Memory,
) error {
	plan := filesystem.NewPlan(prefs.Config.Root)
	private := filesystem.NewPlan(prefs.PrivateDir)
	var changes []service.Change
	for i, old := range notes {
		review, ok := j.Deadlines[old.ID]
		if !ok || old.Expiry == nil || old.Expiry.At == "" {
			continue
		}
		next, err := dotfiles.SelectedNote(plan, old.ID)
		before, oldErr := service.Fingerprint(old)
		after, nextErr := service.Fingerprint(next)
		if err != nil || oldErr != nil || nextErr != nil || before != review.Before || after != review.After ||
			next.Expiry == nil || next.Expiry.At != old.Expiry.At {
			continue
		}
		// A clock correction must not reactivate a deadline already observed here.
		status := MemoryExpiries(ctx, prefs, []models.Memory{old})[old.ID]
		if status.Unresolved {
			return errors.New("cannot verify private expiry state, retry Git sync")
		}
		if status.Expired && !MemoryExpiries(ctx, prefs, []models.Memory{next})[next.ID].Expired {
			if err = private.Add(
				models.File{Path: expiryPath(next) + ".ended", Data: []byte("expired\n")},
				nil,
			); err != nil {
				return err
			}
		}
		changes = append(changes, service.Change{Memory: next, Expected: old.Revision})
		notes[i] = next
	}
	if len(changes) == 0 {
		return nil
	}
	if err := private.Apply(""); err != nil {
		return err
	}
	return db.Save(ctx, changes)
}
