package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ThreadImport selects a numbered paste or an explicitly supplied Cairn export.
// Input stays in memory and is never passed to a client.
type ThreadImport struct {
	Source, Stream, File, Turns string
	Redact                      []string
	Input                       []byte
}

// ThreadImportReview previews only selected input. Thread includes prior saved
// turns for the atomic update and must not be printed as the selection.
type ThreadImportReview struct {
	Thread                     models.Thread
	Selected                   []models.Turn
	Positions                  []int
	Omitted, Redactions, Bytes int
	Previous                   int64
	Approval                   string
	store, checkout            string
}

func (in ThreadImport) read(project string) (models.Thread, []byte, error) {
	raw := in.Input
	if in.File != "" {
		if len(raw) != 0 || in.Source != "" || in.Stream != "" {
			return models.Thread{}, nil, errors.New("select a Cairn export or paste a transcript, not both")
		}
		file, err := filepath.Abs(in.File)
		if err != nil {
			return models.Thread{}, nil, errors.New("cannot locate selected export")
		}
		raw, err = readThreadExport(file)
		if err != nil {
			return models.Thread{}, nil, err
		}
	}
	if in.Source != "" || in.Stream != "" {
		thread, err := service.ParseTranscript(raw, project, in.Source, in.Stream)
		return thread, raw, err
	}
	thread, err := service.DecodeThread(raw)
	if err != nil {
		return models.Thread{}, nil, err
	}
	if thread.Project != project {
		return models.Thread{}, nil, errors.New("the export belongs to a different project")
	}
	return thread, raw, nil
}

func readThreadExport(file string) ([]byte, error) {
	invalid := errors.New("select a regular Cairn export outside agent profiles, without links")
	if runtime.GOOS == "darwin" && (strings.HasPrefix(file, "/tmp/") || strings.HasPrefix(file, "/var/")) {
		file = "/private" + file
	}
	if !outsideAgentProfiles(file) {
		return nil, invalid
	}
	root := filepath.VolumeName(file) + string(filepath.Separator)
	name := filepath.ToSlash(strings.TrimPrefix(file, root))
	raw, ok, err := filesystem.NewPlan(root).ReadLimit(name, models.MaxThreadBytes)
	if err != nil || !ok {
		return nil, invalid
	}
	return raw, nil
}

func outsideAgentProfiles(file string, protected ...string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	profiles := []string{
		"agents", codexTool, claudeTool, "gemini", antigravityTool, cursorTool, kiroTool, "opencode", "copilot",
	}
	protected = append(protected, os.Getenv("CODEX_HOME"), os.Getenv("CLAUDE_CONFIG_DIR"))
	for _, name := range profiles {
		protected = append(protected, filepath.Join(home, "."+name))
	}
	var roots []os.FileInfo
	for _, path := range protected {
		if path == "" {
			continue
		}
		info, err := fs.Stat(os.DirFS(path), ".")
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false
		}
		roots = append(roots, info)
	}
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		name, hidden := strings.CutPrefix(strings.ToLower(filepath.Base(dir)), ".")
		if hidden && slices.Contains(profiles, name) {
			return false
		}
		info, err := os.Stat(dir)
		if err != nil || slices.ContainsFunc(roots, func(root os.FileInfo) bool { return os.SameFile(root, info) }) {
			return false
		}
		if dir == filepath.Dir(dir) {
			return true
		}
	}
}

// Review binds this input, selection, checkout, project, private store and exact
// saved revision without creating a database or granting any agent access.
func (in ThreadImport) Review(ctx context.Context, prefs config.Settings, open OpenStore) (ThreadImportReview, error) {
	var r ThreadImportReview
	if err := ctx.Err(); err != nil {
		return r, err
	}
	w, scope, err := threadProject(prefs)
	if err != nil {
		return r, err
	}
	draft, raw, err := in.read(w.Project)
	if err != nil {
		return r, err
	}
	selected, err := service.SelectTurns(draft, in.Turns, in.Redact)
	if err != nil {
		return r, err
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return r, err
	}
	defer db.DB.Close()
	r.store, err = db.StoreID(ctx)
	if err != nil {
		return r, err
	}
	r.checkout = scope.checkout
	db.ThreadCheckout = r.checkout
	before, err := db.Thread(ctx, w.Project, draft.ID)
	// A project binding expands visibility but must not redirect a checkout's existing paste stream.
	if in.Source != "" && scope.streamCheckout != "" {
		const version = 8
		id := uuid.NewHash(sha256.New(), uuid.MustParse(draft.ID), []byte(scope.streamCheckout), version).String()
		local, issue := db.Thread(ctx, w.Project, id)
		if errors.Is(err, repository.ErrThreadOutsideCheckout) || errors.Is(issue, repository.ErrThreadDeleted) ||
			!errors.Is(issue, repository.ErrThreadNotFound) {
			draft.ID, before, err = id, local, issue
		}
	}
	if errors.Is(err, repository.ErrThreadOutsideCheckout) {
		return r, errors.New("confirm the project with cairn project bind before importing this discussion")
	}
	if errors.Is(err, repository.ErrThreadDeleted) {
		return r, errors.New("this discussion was deleted and cannot be re-imported")
	}
	if errors.Is(err, repository.ErrThreadNotFound) {
		before = models.Thread{ID: draft.ID, Project: w.Project, Title: draft.Title}
	} else if err != nil {
		return r, err
	}
	r.Previous = before.Revision
	r.Omitted = len(draft.Turns) - len(selected)
	r.Redactions = len(in.Redact)
	if err = r.merge(before, draft, selected); err != nil {
		return ThreadImportReview{}, err
	}
	r.Approval = digestJSON([]any{"thread-import", scope.access, r.checkout, r.store, before, r.Thread,
		in.Source, in.Stream, in.File, in.Turns, in.Redact, raw})
	return r, nil
}

func (r *ThreadImportReview) merge(before, draft models.Thread, selected []models.Turn) error {
	known := make(map[string]int, len(before.Turns)+len(selected))
	for _, turn := range before.Turns {
		known[turn.ID] = turn.Position
	}
	for i, turn := range selected {
		r.Positions = append(r.Positions, turn.Position)
		selected[i].Position = 0
		if turn.ParentID != "" && known[turn.ParentID] == 0 {
			return errors.New("include the earlier parent when importing a reply")
		}
		if known[turn.ID] == 0 {
			known[turn.ID] = len(known) + 1
		}
	}
	next, err := service.AppendTurns(before, selected)
	if err != nil {
		return err
	}
	if before.Revision == 0 && r.Omitted == 0 && r.Redactions == 0 {
		next.Revision = draft.Revision
	}
	raw, err := service.ExportThread(next)
	if err != nil {
		return err
	}
	r.Thread = next
	r.Bytes = len(raw)
	for _, item := range selected {
		r.Selected = append(r.Selected, next.Turns[known[item.ID]-1])
	}
	return nil
}

// Apply rereads the input and current project before saving the exact approval.
func (in ThreadImport) Apply(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	code string,
) (models.Thread, error) {
	stale := errors.New("discussion, source or project changed, review the import again")
	live, err := config.ReadSettings("")
	if err != nil {
		return models.Thread{}, err
	}
	if code == "" || prefs.StorageID() != live.StorageID() {
		return models.Thread{}, stale
	}
	r, err := in.Review(ctx, live, open)
	if err != nil {
		return models.Thread{}, err
	}
	if r.Approval != code {
		return models.Thread{}, stale
	}
	if r.Previous == r.Thread.Revision {
		return r.Thread, nil
	}
	db, err := open(ctx, live.Config)
	if err != nil {
		return models.Thread{}, err
	}
	defer db.DB.Close()
	store, err := db.StoreID(ctx)
	if err != nil {
		return models.Thread{}, err
	}
	if store == "" || r.store != "" && store != r.store {
		return models.Thread{}, stale
	}
	db.ThreadCheckout = r.checkout
	if err = db.SaveThread(ctx, r.Thread, r.Previous); err != nil {
		return models.Thread{}, err
	}
	return r.Thread, nil
}

func threadImportCommand(open OpenStore) *cobra.Command {
	var in ThreadImport
	var approval string
	var asJSON bool
	const command = "import"
	cmd := &cobra.Command{Use: command, Short: "Review a private transcript from stdin or a Cairn export",
		Long: "Read a Cairn v1 export or paste visible messages from stdin with --source and --stream.\n" +
			"Begin with Title: Rollout, then number messages on separate lines, e.g. 1 user: Why? and 2 agent: For compatibility.\n" +
			"Start continuation lines with | and a space. Review the selection before repeating with --approve.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("pass private text on stdin")
			}
			return nil
		}}
	f := cmd.Flags()
	f.StringVar(&in.Source, "source", "", "agent name for a numbered transcript")
	f.StringVar(&in.Stream, "stream", "", "stable source discussion name")
	f.StringVar(&in.File, "file", "", "review a Cairn v1 export from this file")
	f.StringVar(&in.Turns, "turns", "", "turn numbers or ranges, e.g. 1-3,5 (default all)")
	f.StringArrayVar(&in.Redact, "redact", nil, "turn number or Unicode character range, e.g. 2:4-8 (repeatable)")
	f.StringVar(&approval, "approve", "", "code from the exact import preview")
	f.BoolVar(&asJSON, "json", false, "print the reviewed selection or saved identity as JSON")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if f.Changed("turns") && in.Turns == "" || f.Changed("file") && in.File == "" ||
			f.Changed("approve") && approval == "" {
			return errors.New("provide a value for each import option")
		}
		if err := in.run(cmd, open, approval, asJSON); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func (in ThreadImport) run(cmd *cobra.Command, open OpenStore, approval string, asJSON bool) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	if in.File == "" {
		in.Input, err = io.ReadAll(io.LimitReader(cmd.InOrStdin(), models.MaxThreadBytes+1))
		if err != nil || len(in.Input) > models.MaxThreadBytes {
			return errors.New("read up to 1 MiB of UTF-8 from stdin")
		}
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	if approval != "" {
		t, e := in.Apply(ctx, prefs, open, approval)
		if e != nil {
			return e
		}
		if asJSON {
			return writeJSON(out, struct {
				ID       string `json:"id"`
				Revision int64  `json:"revision"`
			}{t.ID, t.Revision})
		}
		_, e = fmt.Fprintf(out, "Private discussion %s · revision %d\n", t.ID, t.Revision)
		return e
	}
	r, err := in.Review(ctx, prefs, open)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, map[string]any{"id": r.Thread.ID, "project": r.Thread.Project,
			"title": r.Thread.Title, "revision": r.Thread.Revision, "previous": r.Previous,
			"selected": r.Selected, "positions": r.Positions, "omitted": r.Omitted, "redactions": r.Redactions,
			"bytes": r.Bytes, "approval": r.Approval})
	}
	summary := r.Summary()
	if r.Previous != r.Thread.Revision {
		summary += "\nConfirm with --approve " + r.Approval
	}
	_, err = fmt.Fprintln(out, summary)
	return err
}

// Summary displays the approved words and source labels without terminal controls.
func (r *ThreadImportReview) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Private discussion · %s · %s\n", r.Thread.Project, reviewText(r.Thread.Title))
	fmt.Fprintf(&b, "%d selected · %d omitted · %d redactions · %d bytes after import · revision %d → %d\n",
		len(r.Selected), r.Omitted, r.Redactions, r.Bytes, r.Previous, r.Thread.Revision)
	parents := make(map[string]int, len(r.Thread.Turns))
	for _, t := range r.Thread.Turns {
		parents[t.ID] = t.Position
	}
	for i, turn := range r.Selected {
		fmt.Fprintf(&b, "\n%d · %s · %s", r.Positions[i], turn.Speaker, turn.Origin)
		if turn.SourceID != "" {
			fmt.Fprintf(&b, " · %s", turn.SourceID)
		}
		if turn.SourcePosition > 0 {
			fmt.Fprintf(&b, " · source turn %d", turn.SourcePosition)
		}
		if turn.ParentID != "" {
			fmt.Fprintf(&b, " · reply to saved turn %d", parents[turn.ParentID])
		}
		fmt.Fprintf(&b, "\n  %s\n", strings.ReplaceAll(reviewText(turn.Text), "\n", "\n  "))
	}
	if r.Omitted > 0 {
		b.WriteString("\nGaps reflect the selected range. No missing replies are inferred.\n")
	}
	if r.Previous == r.Thread.Revision {
		b.WriteString("\nAlready saved. No changes.")
	}
	return b.String()
}
