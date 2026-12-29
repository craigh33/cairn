package cli_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func shareNote(t *testing.T, db *repository.Notes, project string) models.Memory {
	t.Helper()
	note, err := service.NewMemories(db).
		Add(t.Context(), models.Scope{Project: project}, "Run unit tests before review.")
	if err != nil {
		t.Fatal(err)
	}
	return note
}

func TestShareGuidance(t *testing.T) {
	prefs, db := portableStore(t)
	home := filepath.Dir(prefs.Config.Root)
	for _, tt := range []struct{ tool, client, project, personal string }{
		{"claude", "", ".claude/rules/cairn.md", ".claude/rules/cairn.md"},
		{"codex", "", "AGENTS.md", ".codex/AGENTS.md"},
		{"kiro", "v3", ".kiro/steering/cairn.md", ".kiro/steering/cairn-personal.md"},
		{"cursor", "", ".cursor/rules/cairn.mdc", ""},
		{"antigravity", "cli", ".agents/rules/cairn.md", ".gemini/config/rules/cairn.md"},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			w := cli.Workspace{
				Tool:    tt.tool,
				Client:  tt.client,
				Root:    filepath.Join(home, ".cairn"),
				Project: "demo",
				Repo:    t.TempDir(),
			}
			checkShare(t, db, w, w.Repo, tt.project, shareNote(t, db, w.Project))
			w.Project, w.Repo = "", ""
			if tt.personal != "" {
				checkShare(t, db, w, home, tt.personal, shareNote(t, db, ""))
			} else if _, err := w.ShareMemory(t.Context(), db, shareNote(t, db, "")); err == nil {
				t.Fatal("shared project guidance at home")
			}
		})
	}
}

func checkShare(t *testing.T, db *repository.Notes, w cli.Workspace, base, name string, note models.Memory) {
	t.Helper()
	path := filepath.Join(base, name)
	ctx, cancel := context.WithCancel(t.Context())
	review, err := w.ShareMemory(ctx, db, note)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Files()) != 1 || review.Files()[0].Path != name || !strings.Contains(review.Details(), base) {
		t.Fatal("wrong destination")
	}
	if name == "AGENTS.md" && !strings.Contains(review.Details(), "shared") {
		t.Fatal("missing reader warning")
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview wrote guidance")
	}
	if err = review.Apply(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	again, err := w.ShareMemory(t.Context(), db, note)
	if err != nil || again.Changed() {
		t.Fatalf("repeat share changed the destination %v", err)
	}
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) == 0 {
		t.Fatalf("discovery failed %v", err)
	}
	for _, item := range items {
		if item.Kind == models.Guidance && strings.Contains(string(item.Files[0].Data), note.Content) {
			return
		}
	}
	t.Fatal("missing active guidance")
}

func TestShareUpdate(t *testing.T) {
	prefs, db := portableStore(t)
	home := filepath.Dir(prefs.Config.Root)
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: t.TempDir()}
	note := shareNote(t, db, w.Project)
	const name = "AGENTS.md"
	original := "Preserve custom instructions.\n"
	write(t, w.Repo, name, original)
	review, err := w.ShareMemory(t.Context(), db, note)
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	backups, err := os.ReadDir(filepath.Join(home, ".local", "state", "cairn", "backups"))
	if err != nil || len(backups) != 1 {
		t.Fatal("no backup")
	}
	note, err = service.NewMemories(db).Update(t.Context(), note.ID, note.Revision, "Review all documentation.")
	if err != nil {
		t.Fatal(err)
	}
	update, err := w.ShareMemory(t.Context(), db, note)
	if err != nil {
		t.Fatal(err)
	}
	data := string(update.Files()[0].Data)
	if !strings.HasPrefix(data, original) || !strings.Contains(data, note.Content) ||
		strings.Contains(data, "unit tests") {
		t.Fatal("unrelated text changed or duplicates")
	}
	write(t, w.Repo, name, strings.ReplaceAll(data, note.Content, "Native edits."))
	if update.Apply(t.Context(), db) == nil {
		t.Fatal("missed file drift")
	}
	_, err = w.ShareMemory(t.Context(), db, note)
	conflict, ok := errors.AsType[*cli.EditedGuidanceError](err)
	if !ok || !strings.Contains(conflict.Diff, "Native edits.") || strings.Contains(conflict.Error(), "Native edits.") {
		t.Fatal("missing private comparison for edited block")
	}
}

func TestShareBoundaries(t *testing.T) {
	prefs, db := portableStore(t)
	home := filepath.Dir(prefs.Config.Root)
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: t.TempDir()}
	note := shareNote(t, db, w.Project)
	reject := func(candidate models.Memory) {
		t.Helper()
		if _, err := w.ShareMemory(t.Context(), db, candidate); err == nil {
			t.Fatal("unsafe destination accepted")
		}
	}
	reject(shareNote(t, db, "other"))
	reject(shareNote(t, db, ""))
	sub := note
	sub.Scope.Directory = "docs"
	reject(sub)
	restricted := note
	restricted.Targets = []string{"claude"}
	reject(restricted)
	for _, body := range []string{"secret=example", "@include.md", "<!-- cairn:reference -->", "#[[file:settings]]"} {
		other, err := service.NewMemories(db).Add(t.Context(), note.Scope, body)
		if err != nil {
			t.Fatal(err)
		}
		reject(other)
	}
	preview, err := w.ShareMemory(t.Context(), db, note)
	if err != nil {
		t.Fatal(err)
	}
	write(t, w.Repo, "AGENTS.override.md", "Do something else.")
	if preview.Apply(t.Context(), db) == nil {
		t.Fatal("ignored new override")
	}
	reject(note)
	w.Repo = home
	reject(note)
	w.Repo, w.Project = "", ""
	t.Setenv("CODEX_HOME", t.TempDir())
	reject(shareNote(t, db, ""))
}

func TestShareLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires directory links")
	}
	_, db := portableStore(t)
	w := cli.Workspace{Tool: "claude", Project: "demo", Repo: t.TempDir()}
	note := shareNote(t, db, w.Project)
	preview, err := w.ShareMemory(t.Context(), db, note)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(t.TempDir(), filepath.Join(w.Repo, ".claude")); err != nil {
		t.Fatal(err)
	}
	if preview.Apply(t.Context(), db) == nil {
		t.Fatal("missed late symlink")
	}
	if _, err = w.ShareMemory(t.Context(), db, note); err == nil {
		t.Fatal("accepted linked provider path")
	}
}

func TestShareProjectDoesNotWriteToPersonalProfile(t *testing.T) {
	prefs, db := portableStore(t)
	home := filepath.Dir(prefs.Config.Root)
	repo := filepath.Join(home, ".codex")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: repo}
	if _, err := w.ShareMemory(t.Context(), db, shareNote(t, db, w.Project)); err == nil {
		t.Fatal("project guidance would leak to all projects")
	}
}

func TestShareRespectsProviderControls(t *testing.T) {
	_, db := portableStore(t)
	for _, tt := range []struct{ tool, client, name, existing string }{
		{"claude", "", ".claude/rules/cairn.md", "---\npaths: ['src/*.go']\n---\nGo only."},
		{"cursor", "", ".cursor/rules/cairn.mdc", "---\nalwaysApply: false\n---\nManual note."},
		{"kiro", "v3", ".kiro/steering/cairn.md", "---\ninclusion: manual\n---\nRead on request."},
		{"antigravity", "cli", ".agents/rules.json", `{"exclude":["cairn.md"]}`},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			w := cli.Workspace{Tool: tt.tool, Client: tt.client, Project: "demo", Repo: t.TempDir()}
			write(t, w.Repo, tt.name, tt.existing)
			if _, err := w.ShareMemory(t.Context(), db, shareNote(t, db, w.Project)); err == nil {
				t.Fatal("ignored provider controls")
			}
		})
	}
}

func TestShareMemory(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			privateHome(t)
			if driver == "postgres" {
				if os.Getenv("CAIRN_TEST_POSTGRES") == "" {
					t.Skip("requires disposable PostgreSQL")
				}
				modulePostgres(t)
			}
			prefs, err := config.ReadSettings("")
			if err != nil {
				t.Fatal(err)
			}
			db, err := testStore(t.Context(), prefs.Config)
			if err != nil {
				t.Fatal(err)
			}
			defer db.DB.Close()
			t.Run("stores", func(t *testing.T) { checkShareStores(t, db) })
			t.Run("writers", func(t *testing.T) { checkShareWriters(t, db) })
			t.Run("retry", func(t *testing.T) { checkShareRetry(t, db, driver) })
		})
	}
}

func checkShareStores(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Project: "garden", Repo: t.TempDir()}
	n := shareNote(t, db, w.Project)
	checkShare(t, db, w, w.Repo, "AGENTS.md", n)
	w.Tool = "claude"
	checkShare(t, db, w, w.Repo, ".claude/rules/cairn.md", n)
	w.Tool = "codex"
	path := filepath.Join(w.Repo, "AGENTS.md")
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if histories, e := db.RefreshHistories(ctx, ""); e != nil || len(histories) != 0 {
		t.Fatal("provider export entered ordinary sync", e)
	}
	firstHome := os.Getenv("HOME")
	_, other := portableStore(t)
	if err := other.Save(ctx, []service.Change{{Memory: n}}); err != nil {
		t.Fatal(err)
	}
	known, err := w.ShareMemory(ctx, db, n)
	if err != nil || known.Changed() || known.Apply(ctx, other) == nil {
		t.Fatal("a second store inherited approval", err)
	}
	adopt, err := w.ShareMemory(ctx, other, n)
	if err != nil || !adopt.Changed() || len(adopt.Files()) != 0 ||
		!strings.Contains(adopt.Details(), "no record") {
		t.Fatal("untracked block did not require confirmation", err)
	}
	if err = adopt.Apply(ctx, other); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, string(old))
	next, err := service.NewMemories(other).Update(ctx, n.ID, n.Revision, "Second machine")
	if err != nil {
		t.Fatal(err)
	}
	update, err := w.ShareMemory(ctx, other, next)
	if err != nil {
		t.Fatal(err)
	}
	if err = update.Apply(ctx, other); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", firstHome)
	t.Setenv("USERPROFILE", firstHome)
	conflict, err := w.ShareMemory(ctx, db, n)
	if err != nil || !strings.Contains(conflict.Details(), "replaced") ||
		!strings.Contains(conflict.Details(), "Second machine") {
		t.Fatal("foreign revision was not identified", err)
	}
	w.Tool = "claude"
	current, err := w.ShareMemory(ctx, db, n)
	if err != nil || current.Changed() {
		t.Fatal("unrelated provider agreement changed", err)
	}
	if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
		t.Fatal(err)
	}
	if conflict.Apply(ctx, db) == nil {
		t.Fatal("stale review applied after private deletion")
	}
	deleted, err := db.PortableDeletions(ctx, n.ID)
	if err != nil || deleted[n.ID].Revision != n.Revision || len(deleted[n.ID].Fingerprints) != 0 {
		t.Fatal("expected a local deletion without the provider receipt", err)
	}
}

func checkShareWriters(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Project: "garden", Repo: t.TempDir()}
	first, err := w.ShareMemory(ctx, db, shareNote(t, db, w.Project))
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.ShareMemory(ctx, db, shareNote(t, db, w.Project))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- first.Apply(ctx, db) }()
	right := second.Apply(ctx, db)
	left := <-done
	if (left == nil) == (right == nil) {
		t.Fatal("expected one successful export", left, right)
	}
	if right == nil {
		first = second
	}
	checkFile(t, filepath.Join(w.Repo, "AGENTS.md"), string(first.Files()[0].Data))
}

func checkShareRetry(t *testing.T, db *repository.Notes, driver string) {
	t.Helper()
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Project: "garden", Repo: t.TempDir()}
	path := filepath.Join(w.Repo, "AGENTS.md")
	n := shareNote(t, db, w.Project)
	first, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	n, err = service.NewMemories(db).Update(ctx, n.ID, n.Revision, "Revised policy")
	if err != nil {
		t.Fatal(err)
	}
	update, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	db.DB.SetMaxOpenConns(1)
	stop, resume := "PRAGMA query_only=ON", "PRAGMA query_only=OFF"
	if driver == "postgres" {
		stop, resume = "SET default_transaction_read_only=on", "SET default_transaction_read_only=off"
	}
	if _, err = db.DB.ExecContext(ctx, stop); err != nil {
		t.Fatal(err)
	}
	if err = update.Apply(ctx, db); err == nil || !strings.Contains(err.Error(), "tracking failed") {
		t.Fatal("expected failed receipt", err)
	}
	if _, err = db.DB.ExecContext(ctx, resume); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, string(update.Files()[0].Data))
	const channel = repository.ReviewedFilePrefix + "export-codex"
	rows, err := db.SourceHistories(ctx, channel, n.ID)
	if err != nil || len(rows) != 1 || rows[0].Version != 1 || strings.Contains(rows[0].Root, w.Repo) {
		t.Fatal("receipt advanced or disclosed the destination", err)
	}
	retry, err := w.ShareMemory(ctx, db, n)
	if err != nil || !retry.Changed() || len(retry.Files()) != 0 {
		t.Fatal("recovery proposed rewriting the block", err)
	}
	stale, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = retry.Apply(ctx, db); err != nil || stale.Apply(ctx, db) == nil {
		t.Fatal("failed to distinguish competing confirmations", err)
	}
	same, err := w.ShareMemory(ctx, db, n)
	if err != nil || same.Changed() {
		t.Fatal("repeat confirmation was not quiet", err)
	}
	rows, err = db.SourceHistories(ctx, channel, n.ID)
	if err != nil || len(rows) != 1 || rows[0].Version != 2 || rows[0].Agreement.Base.Content != n.Content {
		t.Fatal("unexpected retry agreement", err)
	}
}

func TestShareRemoved(t *testing.T) {
	_, db := portableStore(t)
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Project: "garden", Repo: t.TempDir()}
	n := shareNote(t, db, w.Project)
	first, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(w.Repo, "AGENTS.md")
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	missing, err := w.ShareMemory(ctx, db, n)
	if err != nil || !strings.Contains(missing.Details(), "missing") {
		t.Fatal("removed file treated as a new export", err)
	}
	sibling, err := markdown.WithMemory([]byte("Handwritten guidance.\r\n"), shareNote(t, db, w.Project))
	if err != nil {
		t.Fatal(err)
	}
	write(t, w.Repo, "AGENTS.md", string(sibling))
	if missing.Apply(ctx, db) == nil {
		t.Fatal("stale file approval accepted")
	}
	restore, err := w.ShareMemory(ctx, db, n)
	if err != nil || !strings.Contains(restore.Details(), "missing") {
		t.Fatal("removed block treated as a new export", err)
	}
	checkFile(t, path, string(sibling))
	if err = restore.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, string(sibling)+"\n"+string(first.Files()[0].Data))
	n, err = service.NewMemories(db).Update(ctx, n.ID, n.Revision, "Updated policy")
	if err != nil {
		t.Fatal(err)
	}
	update, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = update.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(saved), string(sibling)+"\n") ||
		!strings.Contains(string(saved), n.Content) {
		t.Fatal("lost surrounding guidance or a sibling block", err)
	}
	write(t, w.Repo, "AGENTS.md", string(restore.Files()[0].Data))
	replay, err := w.ShareMemory(ctx, db, n)
	if err != nil || !strings.Contains(replay.Details(), "replaced") {
		t.Fatal("accepted an older copy with a valid marker", err)
	}
}

func TestShareDirectory(t *testing.T) {
	_, db := portableStore(t)
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Project: "garden", Repo: t.TempDir()}
	n := shareNote(t, db, w.Project)
	plan, err := w.ShareMemory(ctx, db, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(w.Repo, filepath.Join(t.TempDir(), "old")); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(w.Repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if plan.Apply(ctx, db) == nil {
		t.Fatal("wrote to a replacement checkout")
	}
	if _, err = os.Stat(filepath.Join(w.Repo, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("unexpected guidance file", err)
	}
}
