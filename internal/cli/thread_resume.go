package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func transferScope(ctx context.Context, tool string) (config.Config, threadScope, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return config.Config{}, threadScope{}, err
	}
	if !slices.Contains(service.ProjectAgents(), tool) || !slices.Contains(prefs.Portable.Providers, tool) {
		return config.Config{}, threadScope{}, errors.New("choose a connected project agent")
	}
	w, scope, err := threadProject(prefs)
	if err != nil {
		return config.Config{}, threadScope{}, err
	}
	err = w.checkGrantContext(ctx, prefs)
	if err != nil {
		return config.Config{}, threadScope{}, err
	}
	// Reconnecting the same checkout creates a new grant with identical contents.
	path := filepath.Join(prefs.PrivateDir, w.accessFile())
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return config.Config{}, threadScope{}, errors.New("cannot verify project access")
	}
	receipt, err := filesystem.FileID(path)
	if err != nil {
		return config.Config{}, threadScope{}, err
	}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	head, err := gittransport.CurrentHead(probe, w.Repo)
	birth := head.BranchBirth(probe, w.Repo)
	if probe.Err() != nil {
		return config.Config{}, threadScope{}, errors.New("could not verify the current branch")
	}
	if err != nil {
		return config.Config{}, threadScope{}, errors.New(
			"check out a local branch with a commit before continuing a discussion",
		)
	}
	scope.access = digestJSON([]any{scope.access, scope.checkout, receipt, info.ModTime().UnixNano(), birth})
	scope.head = head
	return prefs.Config, scope, nil
}

type threadTransfer struct {
	db     *repository.Notes
	thread models.Thread
	key    string
}

func openThreadTransfer(ctx context.Context, open OpenStore, id, tool string, write bool) (threadTransfer, error) {
	if open == nil {
		return threadTransfer{}, errors.New("private storage unavailable")
	}
	cfg, scope, err := transferScope(ctx, tool)
	if err != nil {
		return threadTransfer{}, err
	}
	cfg.ReadOnly = !write
	db, err := open(ctx, cfg)
	if err != nil {
		return threadTransfer{}, err
	}
	db.ThreadCheckout = scope.checkout
	thread, err := db.Thread(ctx, scope.project, id)
	if err != nil {
		_ = db.DB.Close()
		return threadTransfer{}, err
	}
	store, err := db.StoreID(ctx)
	if err != nil || store == "" {
		_ = db.DB.Close()
		return threadTransfer{}, errors.New("cannot verify private storage")
	}
	_, current, err := transferScope(ctx, tool)
	if err != nil || scope != current || ctx.Err() != nil {
		_ = db.DB.Close()
		return threadTransfer{}, errors.New("checkout or agent access changed, review again")
	}
	key := digestJSON([]any{store, scope.access, scope.head, scope.project, tool})
	return threadTransfer{db, thread, key}, nil
}

// ThreadResumeOptions selects the exact evidence and the new question.
type ThreadResumeOptions struct {
	ID, To, Mode, Question string
	Anchor                 int
	Turns                  []int
}

// ThreadResumePlan is an in-memory preview. No pending transfer is stored.
type ThreadResumePlan struct {
	service.ThreadExcerpt

	ID       string `json:"id"`
	Project  string `json:"project"`
	Revision int64  `json:"revision"`
	To       string `json:"to"`
	Anchor   int    `json:"anchor"`
	Mode     string `json:"mode"`
	Approval string `json:"approval"`
	request  ThreadResumeOptions
}

// PrepareThreadResume previews the exact copy for one recipient and branch.
func PrepareThreadResume(ctx context.Context, open OpenStore, o ThreadResumeOptions) (ThreadResumePlan, error) {
	t, err := openThreadTransfer(ctx, open, o.ID, o.To, false)
	if err != nil {
		return ThreadResumePlan{}, err
	}
	defer t.db.DB.Close()
	if o.Mode == "" {
		o.Mode = "quotes"
	}
	o.Turns = slices.Clone(o.Turns)
	excerpt, err := service.ResumeThread(t.thread, o.Turns, o.Anchor, o.Mode, o.Question)
	if err != nil {
		return ThreadResumePlan{}, err
	}
	return ThreadResumePlan{
		ThreadExcerpt: excerpt, ID: o.ID, Project: t.thread.Project, Revision: t.thread.Revision,
		To: o.To, Anchor: o.Anchor, Mode: o.Mode, request: o,
		Approval: digestJSON([]any{"thread-resume", t.key, t.thread, o, excerpt.Payload})[:16],
	}, ctx.Err()
}

// Summary shows the private copy and the separate confirmation step.
func (p ThreadResumePlan) Summary() string {
	return fmt.Sprintf(
		"Local preview · %s → %s · %d bytes · about %d tokens\nCopy only into a fresh session. Nothing is sent automatically.\n\n%s\n\nRepeat with --approve %s to print only the payload.",
		p.Project,
		p.To,
		p.Bytes,
		p.Tokens,
		p.Payload,
		p.Approval,
	)
}

// Apply rechecks the current review and writes just the approved bytes.
func (p ThreadResumePlan) Apply(ctx context.Context, open OpenStore, out io.Writer) error {
	current, err := PrepareThreadResume(ctx, open, p.request)
	if err != nil {
		return err
	}
	if out == nil || p.Approval == "" || digestJSON(p) != digestJSON(current) {
		return errors.New("discussion, recipient or checkout changed, preview again")
	}
	n, err := io.WriteString(out, current.Payload)
	if err != nil || n != current.Bytes {
		return errors.New("copy failed, discard any partial output and retry")
	}
	return nil
}

// ThreadReplyOptions identifies a pasted visible answer and its optional question.
type ThreadReplyOptions struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	Retry    string `json:"retry"`
	Anchor   int    `json:"anchor"`
	Question string `json:"question,omitempty"`
	Text     string `json:"text"`
}

// ThreadReplyPlan reviews a private append to an existing discussion.
type ThreadReplyPlan struct {
	ThreadReplyOptions

	AnchorID string `json:"-"`
	Project  string `json:"project"`
	Revision int64  `json:"revision"`
	Added    int    `json:"added"`
	Approval string `json:"approval"`
}

// PrepareThreadReply checks provenance, the anchor and any prior retry.
func PrepareThreadReply(ctx context.Context, open OpenStore, o ThreadReplyOptions) (ThreadReplyPlan, error) {
	t, err := openThreadTransfer(ctx, open, o.ID, o.From, false)
	if err != nil {
		return ThreadReplyPlan{}, err
	}
	defer t.db.DB.Close()
	plan, _, err := t.reply(o)
	return plan, err
}

func (t threadTransfer) reply(o ThreadReplyOptions) (ThreadReplyPlan, models.Thread, error) {
	next, err := service.ReplyThread(t.thread, o.Anchor, o.From, o.Retry, o.Question, o.Text)
	if err != nil {
		return ThreadReplyPlan{}, models.Thread{}, err
	}
	// The proposed revision is also the state after a successful retry.
	p := ThreadReplyPlan{ThreadReplyOptions: o, Project: next.Project, Revision: next.Revision,
		AnchorID: t.thread.Turns[o.Anchor-1].ID,
		Added:    len(next.Turns) - len(t.thread.Turns),
		Approval: digestJSON([]any{"thread-reply", t.key, next, o})[:16],
	}
	return p, next, nil
}

// Summary previews exactly the visible messages to append.
func (p ThreadReplyPlan) Summary() string {
	if p.Added == 0 {
		return "Already saved. No changes."
	}
	body := ""
	if p.Question != "" {
		body = "User\n" + p.Question + "\n\n"
	}
	return fmt.Sprintf(
		"Private reply · %s · turn #%d · retry %s\n\n%sAgent · %s\n%s\n\nConfirm with --approve %s",
		p.Project,
		p.Anchor,
		p.Retry,
		body,
		p.From,
		p.Text,
		p.Approval,
	)
}

// Apply appends the approved messages atomically, leaving concurrent siblings intact.
func (p ThreadReplyPlan) Apply(ctx context.Context, open OpenStore) error {
	t, err := openThreadTransfer(ctx, open, p.ID, p.From, true)
	if err != nil {
		return err
	}
	defer t.db.DB.Close()
	fresh, next, err := t.reply(p.ThreadReplyOptions)
	if err != nil {
		return err
	}
	if p.Approval != fresh.Approval || p.Project != fresh.Project || p.Revision != fresh.Revision {
		return errors.New("discussion or checkout changed, review the reply again")
	}
	if fresh.Added == 0 {
		return nil
	}
	return t.db.SaveThread(ctx, next, t.thread.Revision)
}

func threadResumeCommand(open OpenStore) *cobra.Command {
	var o ThreadResumeOptions
	var turns, approval string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "resume ID",
		Short: "Preview selected evidence for a fresh session, with a question on stdin",
		Args:  cobra.ExactArgs(1),
	}
	flags := cmd.Flags()
	flags.StringVar(&o.To, "to", "", "receiving project agent")
	flags.IntVar(&o.Anchor, "anchor", 0, "last selected turn")
	flags.StringVar(&turns, "turns", "", "ascending turn numbers or ranges, e.g. 1-3,5")
	flags.StringVar(&o.Mode, "mode", "quotes", "quotes, recap or both")
	flags.StringVar(&approval, "approve", "", "print only the reviewed copy")
	flags.BoolVar(&asJSON, "json", false, "show the local preview as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if turns == "" || o.To == "" || o.Mode == "" || flags.Changed("approve") && approval == "" {
			return errors.New("choose agent, turns and anchor")
		}
		o.ID = args[0]
		var err error
		o.Turns, err = service.TurnPositions(turns, o.Anchor)
		if err == nil {
			err = o.run(cmd, open, approval, asJSON)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func (o ThreadResumeOptions) run(cmd *cobra.Command, open OpenStore, approval string, asJSON bool) error {
	data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), models.MaxTurnBytes+1))
	if err != nil {
		return errors.New("cannot read follow-up question")
	}
	o.Question = string(data)
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	plan, err := PrepareThreadResume(ctx, open, o)
	if err != nil {
		return err
	}
	if approval != "" {
		if approval != plan.Approval {
			return errors.New("review the current recipient and selection again")
		}
		return plan.Apply(ctx, open, out)
	}
	if asJSON {
		return writeJSON(out, plan)
	}
	if _, err = fmt.Fprintln(out, plan.Summary()); err != nil {
		return errors.New("cannot write discussion preview")
	}
	return nil
}

func threadReplyCommand(open OpenStore) *cobra.Command {
	var o ThreadReplyOptions
	var approval string
	var asJSON, pair bool
	cmd := &cobra.Command{Use: "reply ID", Short: "Review a visible agent reply from stdin", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	flags.StringVar(&o.From, "from", "", "agent that answered")
	flags.IntVar(&o.Anchor, "anchor", 0, "turn being answered")
	flags.StringVar(&o.Retry, "retry", "", "stable name for this exchange")
	flags.BoolVar(&pair, "pair", false, "read question and answer strings as one JSON object")
	flags.StringVar(&approval, "approve", "", "confirm the reviewed reply")
	flags.BoolVar(&asJSON, "json", false, "print the private preview or saved revision as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if o.From == "" || o.Retry == "" || flags.Changed("approve") && approval == "" {
			return errors.New("choose source, retry and anchor")
		}
		o.ID = args[0]
		if err := o.run(cmd, open, approval, pair, asJSON); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func (o ThreadReplyOptions) run(cmd *cobra.Command, open OpenStore, approval string, pair, asJSON bool) error {
	data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), models.MaxThreadBytes+1))
	if err != nil {
		return errors.New("cannot read visible reply")
	}
	o.Text = string(data)
	if pair {
		o.Question, o.Text, err = service.ReplyPair(data)
		if err != nil {
			return err
		}
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	plan, err := PrepareThreadReply(ctx, open, o)
	if err != nil {
		return err
	}
	if approval == "" {
		if asJSON {
			return writeJSON(out, plan)
		}
		if _, err = fmt.Fprintln(out, plan.Summary()); err != nil {
			return errors.New("cannot write reply preview")
		}
		return nil
	}
	if approval != plan.Approval {
		return errors.New("review the current reply again")
	}
	if err = plan.Apply(ctx, open); err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, struct {
			ID       string `json:"id"`
			Revision int64  `json:"revision"`
			Added    int    `json:"added"`
		}{o.ID, plan.Revision, plan.Added})
	}
	if _, err = fmt.Fprintf(out, "Private discussion %s · revision %d\n", o.ID, plan.Revision); err != nil {
		return errors.New("cannot write reply status")
	}
	return nil
}
