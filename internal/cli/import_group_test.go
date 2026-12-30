package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/service"
)

func TestGroupImportProject(t *testing.T) {
	home, repo := switchHome(t)
	approvedSource(t, "project", "bind", "garden")
	path := noteFile(t, home, "decision.md", "Use native plants")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "codex", Repo: repo, Project: "garden"}
	items, err := w.ReviewedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, path, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := group.Preview(t.Context(), switchStore, false)
	if err != nil || plan.New != 1 {
		t.Fatal(err, plan.New)
	}
	approvedSource(t, "project", "undo")
	if err = plan.Save(t.Context(), switchStore); err == nil {
		t.Fatal("saved to a project after undoing its binding")
	}
}

func TestGroupSyncSettings(t *testing.T) {
	home, _ := switchHome(t)
	path := noteFile(t, home, "decision.md", "Keep the original text")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "codex"}
	items, err := w.ReviewedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, path, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := group.Preview(t.Context(), switchStore, false)
	if err != nil || plan.SyncNotice != "" {
		t.Fatal(err, plan.SyncNotice)
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if err = plan.Save(
		t.Context(),
		switchStore,
	); err == nil ||
		!strings.Contains(err.Error(), "sync settings changed") {
		t.Fatal(err)
	}
	plan, err = group.Preview(t.Context(), switchStore, false)
	if err != nil || plan.New != 1 || !strings.Contains(plan.SyncNotice, ".cairn and codex") {
		t.Fatal(err, plan.New, plan.SyncNotice)
	}
	notice := plan.SyncNoticeWithNames(func(tools []string) string {
		tools[0] = "Codex"
		return strings.Join(tools, ", ")
	})
	if !strings.Contains(notice, ".cairn and Codex") || !strings.Contains(plan.SyncNotice, ".cairn and codex") {
		t.Fatal(notice, plan.SyncNotice)
	}
	if err = plan.Save(t.Context(), switchStore); err != nil {
		t.Fatal("display names changed reviewed targets", err)
	}
}

func TestGroupBindsReviewedFileAndSettings(t *testing.T) {
	home := privateHome(t)
	path := noteFile(t, home, "decision.md", "Keep the original text")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "codex"}
	items, err := w.ReviewedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{items[0].ID}
	if _, err = w.GroupImport(prefs, items, ids, "", false); err == nil {
		t.Fatal("accepted private note as configuration")
	}
	if _, err = w.GroupImport(prefs, items, append([]string{ids[0]}, ids...), path, false); err == nil {
		t.Fatal("accepted ambiguous selection")
	}
	group, err := w.GroupImport(prefs, items, ids, path, false)
	if err != nil {
		t.Fatal(err)
	}
	items[0].Files[0].Data[0] = 'X'
	ids[0] = "changed"
	group.Items()[0].Files[0].Data[0] = 'X'
	plan, err := group.Preview(ctx, testStore, false)
	if err != nil || plan.New != 1 || plan.Action(items[0].ID) != "new" {
		t.Fatal("selection changed", err)
	}
	aborted, cancel := context.WithCancel(ctx)
	cancel()
	if !errors.Is(plan.Save(aborted, testStore), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude']\n")
	if err = plan.Save(ctx, testStore); err == nil {
		t.Fatal("approved a disconnected provider")
	}
	if _, err = os.Stat(prefs.Config.Database); !os.IsNotExist(err) {
		t.Fatal("created private store during preview or cancellation")
	}
}

func TestGroupManualFile(t *testing.T) {
	home := privateHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=[]\n")
	path := noteFile(t, home, "decision.md", "Original decision")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "manual"}
	items, err := w.ReviewedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, path, false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := group.Preview(t.Context(), testStore, false)
	if err != nil || plan.New != 1 || plan.SyncNotice != "" {
		t.Fatal("expected one private note", err)
	}
	write(t, home, "decision.md", "Changed after review")
	if err := plan.Save(t.Context(), testStore); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatal("manual import did not recheck the source", err)
	}
}

func TestGroupLimitsClaudeTopics(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "memory")
	write(t, dir, "a.md", "Reviewed decision")
	write(t, dir, "b.md", "Other decision")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if err = prefs.Change(config.ProjectKey, "demo="+t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err = prefs.Save(config.ProjectKey); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	w := cli.Workspace{Root: prefs.Config.Root, Project: "demo", Repo: prefs.Machine.Repository, Tool: "claude"}
	items, err := w.Topics(ctx, dir, io.Discard)
	if err != nil || len(items) != 2 {
		t.Fatalf("expected two topics, got %d, err %v", len(items), err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := group.Preview(ctx, testStore, false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "c.md", "Late arrival")
	if err = plan.Save(ctx, testStore); err != nil {
		t.Fatal(err)
	}
	db, err := testStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	notes, err := db.ListAll(ctx)
	if err != nil || len(notes) != 1 || notes[0].ID != items[0].ID || notes[0].Scope.Project != "demo" {
		t.Fatal("import included a sibling or lost scope", err)
	}
	if _, err = os.Stat(filepath.Join(w.Root, "cairn.json")); !os.IsNotExist(err) {
		t.Fatal("private save touched the library")
	}
}

func TestGroupRejectsNewSensitiveData(t *testing.T) {
	home := privateHome(t)
	write(t, home, ".claude/rules/check.md", "Use go test")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "claude"}
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, ".claude/rules/check.md", "password=synthetic-private")
	if _, err = group.Preview(t.Context(), nil, false); err == nil {
		t.Fatal("updated sensitive source reached review")
	}
	items[0].Files[0].Data = []byte("password=synthetic-private")
	if _, err = w.GroupImport(prefs, items, []string{items[0].ID}, "", false); err == nil {
		t.Fatal("sensitive selection was accepted")
	}
}

func TestGroupRejectsReplacedLibrary(t *testing.T) {
	home := privateHome(t)
	const settings = "version=1\nproviders=['claude']\n"
	write(t, home, ".cairn/settings.toml", settings)
	write(t, home, ".claude/rules/check.md", "Use go test")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "claude"}
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) != 1 {
		t.Fatal("expected one rule", err)
	}
	group, err := w.GroupImport(prefs, items, []string{items[0].ID}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := group.Preview(t.Context(), nil, false)
	if err != nil || plan.New != 1 {
		t.Fatal("expected one new rule", err)
	}
	t.Cleanup(plan.Portable.Release)
	if err := os.Rename(w.Root, filepath.Join(home, "old")); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".cairn/settings.toml", settings)
	if err := plan.Save(t.Context(), nil); err == nil {
		t.Fatal("a new checkout with identical settings inherited the approval")
	}
	for _, root := range []string{w.Root, filepath.Join(home, "old")} {
		files, err := os.ReadDir(root)
		if err != nil || len(files) != 1 || files[0].Name() != "settings.toml" {
			t.Fatal("wrote to checkout after replacement", err)
		}
	}
}

func TestGroupReviewedFileOutcomes(t *testing.T) {
	home := privateHome(t)
	ctx := t.Context()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "codex"}
	review := func(path string) cli.ImportGroup {
		t.Helper()
		items, e := w.ReviewedFile(path)
		if e != nil {
			t.Fatal(e)
		}
		group, e := w.GroupImport(prefs, items, []string{items[0].ID}, path, false)
		if e != nil {
			t.Fatal(e)
		}
		return group
	}
	group := review(noteFile(t, home, "decision.md", "Original choice"))
	plan, err := group.Preview(ctx, testStore, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Save(ctx, testStore); err != nil {
		t.Fatal(err)
	}
	id := group.Items()[0].ID
	db, err := testStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if _, err = service.NewMemories(db).Update(ctx, id, 1, "Private change"); err != nil {
		t.Fatal(err)
	}
	if r, e := group.Preview(
		ctx,
		testStore,
		false,
	); !errors.Is(e, cli.ErrPrivateEditKept) || r.Unchanged != 1 ||
		r.Action(id) != "keep private edit" {
		t.Fatal("kept edit counted as a write or failure", e)
	}
	other := review(noteFile(t, home, "other/decision.md", "New choice"))
	if r, e := other.Preview(ctx, testStore, false); e == nil || r.Conflicts != 1 {
		t.Fatal("different file with same ID did not count as conflict")
	}
	if err = db.Delete(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
	if r, e := group.Preview(ctx, testStore, false); e == nil || r.Conflicts != 1 {
		t.Fatal("deleted note did not count as conflict")
	}
}

func TestGroupPrivateReportAgreement(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "topics")
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		write(t, dir, name, "First choice")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if err = prefs.Change(config.ProjectKey, "demo="+t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err = prefs.Save(config.ProjectKey); err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Project: "demo", Repo: prefs.Machine.Repository, Tool: "claude"}
	ctx := t.Context()
	items, err := w.Topics(ctx, dir, io.Discard)
	if err != nil || len(items) != 3 {
		t.Fatal("expected three topics", err)
	}
	args := []string{"--from", "claude", "--memory-dir", dir, "--project", "demo"}
	ids := []string{items[2].ID, items[0].ID, items[1].ID}
	group, err := w.GroupImport(prefs, items, ids, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	before, err := group.Preview(ctx, testStore, false)
	if err != nil || before.New != 1 || before.Skipped != 2 || before.Action(ids[0]) != "new" ||
		before.Action(ids[1]) != "skip duplicate" {
		t.Fatal("unexpected terminal review", err)
	}
	privateReport(t, append(args, ids...), ids, "new", "duplicate", "duplicate")
	save(t, append(args, ids[2])...)
	execute(t, testStore, 0, "memory", "update", "--revision", "1", ids[2], "Private edit")
	after, err := group.Preview(ctx, testStore, false)
	if err == nil || after.Conflicts != 1 || after.New != 0 || after.Skipped != 0 ||
		after.Action(ids[2]) != "conflict" || after.Action(ids[0]) != "pending" || after.Action(ids[1]) != "pending" {
		t.Fatal("expected two pending notes and a conflict", err)
	}
	rows := privateReport(t, append(args, ids...), ids, "new", "duplicate", "conflict")
	for _, row := range rows {
		if row["reason"] != after.Reason(row["id"]) {
			t.Fatal("private report and group review disagree")
		}
	}
	if !strings.Contains(rows[0]["reason"], "pending") || !strings.Contains(rows[1]["reason"], "pending") ||
		after.Save(ctx, testStore) == nil {
		t.Fatal("the whole selection must remain blocked")
	}
}

func TestGroupPortableReportAgreement(t *testing.T) {
	home := privateHome(t)
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		write(t, home, ".claude/rules/"+name, "Use the same checks")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root, Tool: "claude"}
	ctx := t.Context()
	items, err := w.Discover(ctx, io.Discard)
	if err != nil || len(items) != 3 {
		t.Fatal("expected three rules", err)
	}
	ids := []string{items[0].ID, items[1].ID, items[2].ID}
	group, err := w.GroupImport(prefs, items, ids, "", false)
	if err != nil {
		t.Fatal(err)
	}
	transfer(t, 0, "import", "--from", "claude", ids[2])
	write(t, w.Root, items[2].Path, "Local change")
	raw := transfer(t, 0, append([]string{"import", "--report", "--json", "--from", "claude"}, ids...)...)
	var rows []service.ImportDecision
	if json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != 3 ||
		rows[0].Action != "new" || rows[1].Action != "duplicate" || rows[2].Action != "conflict" ||
		rows[0].Reason != "pending conflict review" || rows[1].Reason != rows[0].Reason {
		t.Fatal("unexpected portable report")
	}
	for _, keep := range []bool{false, true} {
		plan, e := group.Preview(ctx, nil, keep)
		if e == nil || plan.Conflicts != 1 || plan.Duplicates != 1 || plan.New != 0 || plan.Skipped != 0 ||
			plan.Action(ids[0]) != "pending" || plan.Action(ids[1]) != "pending" || plan.Action(ids[2]) != "conflict" {
			t.Fatal("expected two pending rules and a conflict", e)
		}
		if plan.Reason(ids[0]) != rows[0].Reason || plan.Reason(ids[1]) != rows[1].Reason ||
			plan.Reason(ids[2]) != rows[2].Reason {
			t.Fatal("portable report and group review disagree")
		}
		if plan.Save(ctx, nil) == nil {
			t.Fatal("saved a blocked selection")
		}
	}
	var diagnostics bytes.Buffer
	if _, err = w.Prepare(ctx, items, ids, "", &diagnostics); err == nil || diagnostics.Len() > 0 {
		t.Fatal("blocked selection should not report a skipped duplicate")
	}
	if _, err = os.Stat(filepath.Join(w.Root, items[0].Path)); !os.IsNotExist(err) {
		t.Fatal("blocked selection wrote a rule")
	}
}
