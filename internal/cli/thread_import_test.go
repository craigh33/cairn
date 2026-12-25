package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestThreadImport(t *testing.T) {
	home := privateHome(t)
	repo := filepath.Join(home, "garden")
	write(t, repo, ".git/HEAD", "fixture")
	t.Chdir(repo)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	in := cli.ThreadImport{
		Source: "codex",
		Stream: "rollout",
		Turns:  "1,3",
		Redact: []string{"3:7-13"},
		Input: []byte(
			"Title: Migration\n1 user: When?\n2 agent: password=ignored\n3 agent: After staging tests.\n",
		),
	}
	plan, err := in.Review(ctx, prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Previous != 0 || plan.Approval == "" || plan.Omitted != 1 || plan.Redactions != 1 ||
		plan.Bytes == 0 || len(plan.Selected) != 2 || plan.Selected[1].SourcePosition != 3 ||
		plan.Selected[1].Text != "After [redacted] tests." ||
		strings.Contains(plan.Summary(), "ignored") || strings.Contains(plan.Summary(), "staging") {
		t.Fatal("incorrect private review")
	}
	if prefs.Config.Driver == config.SQLite {
		if _, err = os.Stat(prefs.Config.Database); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("preview created storage")
		}
	}
	if _, err = in.Apply(ctx, prefs, testStore, ""); err == nil {
		t.Fatal("applied without a review")
	}
	changed := in
	changed.Input = bytes.ReplaceAll(in.Input, []byte("ignored"), []byte("other"))
	if _, err = changed.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
		t.Fatal("approved modified source")
	}
	changed = in
	changed.Turns = "1,3-3"
	if _, err = changed.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
		t.Fatal("approved modified selection")
	}
}

func TestThreadImportScope(t *testing.T) {
	home := privateHome(t)
	first := filepath.Join(home, "garden-demo")
	second := filepath.Join(home, "garden", "demo")
	write(t, first, ".git/HEAD", "fixture")
	write(t, second, ".git/HEAD", "fixture")
	t.Chdir(first)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	in := cli.ThreadImport{Source: "codex", Stream: "rollout", Input: []byte("Title: Debate\n1 user: PRIVATE")}
	plan, err := in.Review(ctx, prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := in.Apply(ctx, prefs, testStore, plan.Approval)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(second)
	project, items, err := cli.ProjectThreads(ctx, testStore, "")
	if err != nil || project != saved.Project || len(items) != 0 {
		t.Fatal("inherited another checkout's discussion list", err)
	}
	transferCommand(t, 1, "", "show", saved.ID)
	raw, err := service.ExportThread(saved)
	if err != nil {
		t.Fatal(err)
	}
	restore := cli.ThreadImport{Input: raw}
	if _, err = restore.Review(ctx, prefs, testStore); err == nil {
		t.Fatal("approved an export owned by another checkout")
	}
	in.Input = []byte("Title: Release\n1 user: Different discussion")
	in.Redact = []string{"1"}
	plan, err = in.Review(ctx, prefs, testStore)
	if err != nil || plan.Previous != 0 || plan.Thread.ID == saved.ID {
		t.Fatal("reused a different checkout's stream", err)
	}
	other, err := in.Apply(ctx, prefs, testStore, plan.Approval)
	if err != nil {
		t.Fatal(err)
	}
	in.Redact = nil
	replay, err := in.Review(ctx, prefs, testStore)
	if err != nil || replay.Thread.ID != other.ID || replay.Previous != 1 || !replay.Selected[0].Redacted {
		t.Fatal("lost the local redaction on replay", err)
	}
	approvedSource(t, "project", "bind", saved.Project)
	transferCommand(t, 0, "", "show", saved.ID)
	shared, err := restore.Review(ctx, prefs, testStore)
	if err != nil || shared.Previous != 1 || shared.Thread.ID != saved.ID {
		t.Fatal("lost the shared discussion", err)
	}
	in.Input = append(in.Input, []byte("\n2 agent: Later reply")...)
	in.Turns = "2"
	later, err := in.Review(ctx, prefs, testStore)
	if err != nil || later.Thread.ID != other.ID || !later.Thread.Turns[0].Redacted {
		t.Fatal("continued the wrong discussion after binding", err)
	}
	if _, err = in.Apply(ctx, prefs, testStore, later.Approval); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "project", "undo")
	transferCommand(t, 1, "", "show", saved.ID)
	transferCommand(t, 0, "", "show", other.ID, "--turns", "2")
	approvedSource(t, "thread", "delete", other.ID)
	approvedSource(t, "project", "bind", saved.Project)
	transferCommand(t, 1, string(in.Input), "import", "--source", in.Source, "--stream", in.Stream, "--turns", "2")
	t.Chdir(first)
	transferCommand(t, 0, "", "show", saved.ID)
	transferCommand(t, 1, "", "show", saved.ID, "--turns", "2")
	if err = os.Rename(filepath.Join(first, ".git"), filepath.Join(home, "old-git")); err != nil {
		t.Fatal(err)
	}
	write(t, first, ".git/HEAD", "fixture")
	transferCommand(t, 1, "", "show", saved.ID)
}

func TestThreadImportCheckout(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		repo := filepath.Join(home, "garden")
		write(t, repo, ".git/HEAD", "fixture")
		t.Chdir(repo)
		approvedSource(t, "project", "bind", "garden")
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		in := cli.ThreadImport{Source: "codex", Stream: "rollout", Input: []byte("Title: Rollout\n1 user: When?")}
		plan, err := in.Review(ctx, prefs, testStore)
		if err != nil || plan.Thread.Project != "garden" {
			t.Fatal("owner review", err)
		}
		if err = os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
			t.Fatal(err)
		}
		write(t, repo, ".git/HEAD", "fixture")
		if _, err = in.Review(ctx, prefs, testStore); err == nil || !strings.Contains(err.Error(), "project bind") {
			t.Fatal("accepted a replaced checkout", err)
		}
		approvedSource(t, "project", "bind", "garden")
		if _, err = in.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
			t.Fatal("reused the old approval after rebinding")
		}
		next, err := in.Review(ctx, prefs, testStore)
		if err != nil || next.Thread.Project != "garden" {
			t.Fatal("review after rebinding", err)
		}
		if _, err = in.Apply(ctx, prefs, testStore, next.Approval); err != nil {
			t.Fatal(err)
		}
	})
}

func TestThreadImportReplay(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		repo := filepath.Join(home, "garden")
		write(t, repo, ".git/HEAD", "fixture")
		t.Chdir(repo)
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		in := cli.ThreadImport{
			Source: "codex",
			Stream: "rollout",
			Turns:  "1,3",
			Redact: []string{"3:7-13"},
			Input: []byte(
				"Title: Migration\n1 user: When?\n2 agent: password=ignored\n3 agent: After staging tests.\n",
			),
		}
		plan, err := in.Review(ctx, prefs, testStore)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := in.Apply(ctx, prefs, testStore, plan.Approval)
		if err != nil || saved.Revision != 1 {
			t.Fatal("first import", err)
		}
		retry, err := in.Review(ctx, prefs, testStore)
		if err != nil || retry.Previous != 1 || retry.Thread.Revision != 1 {
			t.Fatal("replay", err)
		}
		if _, err = in.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
			t.Fatal("reused stale approval")
		}
		in.Redact = nil
		if _, err = in.Review(ctx, prefs, testStore); err == nil {
			t.Fatal("restored partially redacted text")
		}
		in.Input = append(in.Input, []byte("4 user: Ready?\n")...)
		in.Turns = "4"
		more, err := in.Review(ctx, prefs, testStore)
		if err != nil || more.Thread.ID != saved.ID || len(more.Selected) != 1 ||
			strings.Contains(more.Summary(), "When?") {
			t.Fatal("unexpected continuation", err)
		}
		next, err := in.Apply(ctx, prefs, testStore, more.Approval)
		if err != nil || next.Revision != 2 || len(next.Turns) != 3 || next.Turns[2].SourcePosition != 4 ||
			next.Turns[1].Text != saved.Turns[1].Text {
			t.Fatal("failed to extend", err)
		}
	})
}

func TestThreadImportDelete(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		repo := filepath.Join(home, "garden")
		write(t, repo, ".git/HEAD", "fixture")
		t.Chdir(repo)
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		in := cli.ThreadImport{Source: "codex", Stream: "rollout", Input: []byte("Title: Topic\n1 user: When?")}
		plan, err := in.Review(ctx, prefs, testStore)
		if err != nil {
			t.Fatal(err)
		}
		next, err := in.Apply(ctx, prefs, testStore, plan.Approval)
		if err != nil {
			t.Fatal(err)
		}
		db, err := testStore(ctx, prefs.Config)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.Close()
		if notes, e := db.ListAll(ctx); e != nil || len(notes) != 0 {
			t.Fatal("discussion entered memory search", e)
		}
		if _, e := os.Stat(prefs.Config.Root); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("discussion entered portable library")
		}
		if err = db.DeleteThread(ctx, next.Project, next.ID, next.Revision); err != nil {
			t.Fatal(err)
		}
		if gone, readErr := in.Review(
			ctx,
			prefs,
			testStore,
		); readErr == nil || len(gone.Selected) != 0 ||
			gone.Approval != "" {
			t.Fatal("previewed deleted discussion")
		}
		if _, err = in.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
			t.Fatal("restored deleted discussion")
		}
	})
}

func TestThreadImportCommand(t *testing.T) {
	home, repo := switchHome(t)
	const sample = "Title: Rollout\n1 user: Next step?\n2 agent: SYNTHETIC_PRIVATE\n"
	args := []string{"thread", "import", "--source", "claude", "--stream", "rollout", "--redact", "2"}
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, testStore, nil)
	cmd.SetIn(strings.NewReader(sample))
	cmd.SetArgs(args)
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	preview, code, ok := strings.Cut(out.String(), "Confirm with --approve ")
	if !ok || !strings.Contains(preview, "Next step?") || !strings.Contains(preview, "[redacted]") ||
		strings.Contains(out.String()+diag.String(), "SYNTHETIC_PRIVATE") {
		t.Fatal("wrong import preview")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	in := cli.ThreadImport{Source: "claude", Stream: "rollout", Redact: []string{"2"}, Input: []byte(sample)}
	t.Run("checkout", func(t *testing.T) {
		other := filepath.Join(home, "other")
		write(t, other, ".git/HEAD", "fixture")
		t.Chdir(other)
		if _, e := in.Apply(t.Context(), prefs, testStore, strings.TrimSpace(code)); e == nil {
			t.Fatal("accepted other checkout")
		}
	})
	saved, err := in.Apply(t.Context(), prefs, testStore, strings.TrimSpace(code))
	if err != nil || !saved.Turns[1].Redacted {
		t.Fatal("missing redaction", err)
	}
	in.Redact = nil
	replay, err := in.Review(t.Context(), prefs, testStore)
	if err != nil || replay.Thread.Revision != 1 || strings.Contains(replay.Summary(), "SYNTHETIC_PRIVATE") {
		t.Fatal("replay", err)
	}
	raw, err := service.ExportThread(saved)
	if err != nil {
		t.Fatal(err)
	}
	file := noteFile(t, repo, "export.json", string(raw))
	fileArgs := []string{"thread", "import", "--file", file}
	execute(t, testStore, 0, reviewedSource(t, fileArgs...)...)
	saved.Project = "other"
	wrong, err := service.ExportThread(saved)
	if err != nil {
		t.Fatal(err)
	}
	noteFile(t, repo, "export.json", string(wrong))
	runProject(t, 1, fileArgs...)
}

func TestThreadImportReview(t *testing.T) {
	home, _ := switchHome(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	in := cli.ThreadImport{Source: "codex", Stream: "review", Input: []byte("Title: Topic\n1 user: Decide")}
	if _, err = in.Review(cancelled, prefs, testStore); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	db, err := testStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.DB.Close(); err != nil {
		t.Fatal(err)
	}
	preview, err := in.Review(ctx, prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	alternate := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		cfg.Database = filepath.Join(home, "other.db")
		return testStore(ctx, cfg)
	}
	other, err := alternate(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer other.DB.Close()
	if _, err = in.Apply(ctx, prefs, alternate, preview.Approval); err == nil {
		t.Fatal("approved other database")
	}
	raw, err := service.ExportThread(preview.Thread)
	if err != nil {
		t.Fatal(err)
	}
	file := noteFile(t, home, "selected.json", string(raw))
	selected := cli.ThreadImport{File: file}
	plan, err := selected.Review(ctx, prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	noteFile(t, home, "selected.json", string(raw)+"\n")
	if _, err = selected.Apply(ctx, prefs, testStore, plan.Approval); err == nil {
		t.Fatal("approved modified export")
	}
	t.Setenv("CODEX_HOME", filepath.Join(home, "other-profile"))
	paths := []string{
		".codex/sessions/session.json", ".agents/skills/review/session.json", "other-profile/sessions/session.json",
	}
	if _, err = os.Stat(filepath.Join(home, "SELECTED.JSON")); err == nil {
		paths = append(paths, "OTHER-PROFILE/sessions/session.json")
	}
	for _, name := range paths {
		selected.File = noteFile(t, home, name, string(raw))
		if _, err = selected.Review(ctx, prefs, testStore); err == nil {
			t.Error("read a client profile", name)
		}
	}
	selected.File = filepath.Join(home, "alias.json")
	if err = os.Symlink(file, selected.File); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err = selected.Review(ctx, prefs, testStore); err == nil {
		t.Fatal("followed link")
	}
	t.Run("profile alias", func(t *testing.T) {
		target := noteFile(t, home, "profile-data/discussion.json", string(raw))
		if err := os.Symlink(filepath.Dir(target), filepath.Join(home, ".claude")); err != nil {
			t.Fatal(err)
		}
		transferCommand(t, 1, "", "import", "--file", target)
	})
}

func TestThreadImportBranch(t *testing.T) {
	switchHome(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	in := cli.ThreadImport{Source: "codex", Stream: "branch",
		Input: []byte("Title: Migration\n1 user: When?\n2 agent: Later\n3 agent: After deployment")}
	draft, err := in.Review(t.Context(), prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	thread := draft.Thread
	thread.Revision = 4
	thread.Turns[2].ParentID = thread.Turns[0].ID
	thread.Turns[2].Origin = "claude"
	thread.Turns[2].SourceID = "follow-up"
	thread.Turns[2].SourcePosition = 1
	raw, err := service.ExportThread(thread)
	if err != nil {
		t.Fatal(err)
	}
	exported := cli.ThreadImport{Input: raw, Turns: "3"}
	if _, err = exported.Review(t.Context(), prefs, testStore); err == nil {
		t.Fatal("lost parent")
	}
	exported.Turns = "1,3"
	preview, err := exported.Review(t.Context(), prefs, testStore)
	if err != nil || len(preview.Selected) != 2 || preview.Selected[1].Origin != "claude" ||
		preview.Selected[1].ParentID != preview.Selected[0].ID ||
		!strings.Contains(preview.Summary(), "reply to saved turn 1") {
		t.Fatal("lost attribution", err)
	}
	exported.Turns = ""
	full, err := exported.Review(t.Context(), prefs, testStore)
	if err != nil || full.Thread.Revision != 4 {
		t.Fatal("lost export revision", err)
	}
	if _, err = exported.Apply(t.Context(), prefs, testStore, full.Approval); err != nil {
		t.Fatal(err)
	}
	exported.Turns = "3"
	if _, err = exported.Review(t.Context(), prefs, testStore); err != nil {
		t.Fatal(err)
	}
}

func TestThreadImportPrivacy(t *testing.T) {
	switchHome(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	in := cli.ThreadImport{
		Source: "codex",
		Stream: "review",
		Input:  []byte("Title: Rollout\n1 user: SYNTHETIC_PRIVATE"),
	}
	plan, err := in.Review(t.Context(), prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := in.Apply(t.Context(), prefs, testStore, plan.Approval)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "memory", "add", "Visible note")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	hook := startWithStore(t, "codex", testStore)
	search := runProject(t, 0, "memory", "search", "--project", saved.Project, "SYNTHETIC_PRIVATE")
	if !strings.Contains(hook, "Visible note") || strings.Contains(hook, "SYNTHETIC_PRIVATE") ||
		strings.Contains(search, saved.ID) ||
		strings.Contains(search, "SYNTHETIC_PRIVATE") {
		t.Fatal("discussion exposed to memory readers")
	}
}

func TestThreadImportInput(t *testing.T) {
	switchHome(t)
	for _, msg := range []string{"<think>SYNTHETIC_PRIVATE</think>", "system: SYNTHETIC_PRIVATE", "tool: SYNTHETIC_PRIVATE",
		"{\"role\":\"assistant\",\"text\":\"SYNTHETIC_PRIVATE\"}", "token=SYNTHETIC_PRIVATE",
		"SYNTHETIC_PRIVATE\x00", strings.Repeat("x", models.MaxThreadBytes)} {
		cmdIn := "Title: T\n1 agent: " + msg
		var out, diag bytes.Buffer
		cmd := cli.Command("test", &out, &diag, testStore, nil)
		cmd.SetIn(strings.NewReader(cmdIn))
		cmd.SetArgs([]string{"thread", "import", "--source", "codex", "--stream", "review"})
		if err := cmd.ExecuteContext(
			t.Context(),
		); err == nil || out.Len() != 0 ||
			strings.Contains(diag.String(), "SYNTHETIC_PRIVATE") {
			t.Fatal("accepted or exposed excluded input")
		}
	}
}
