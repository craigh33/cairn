package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/config"
)

func privateReport(t *testing.T, args, ids []string, actions ...string) []map[string]string {
	t.Helper()
	cmd := append([]string{"import", "--private", "--report", "--json"}, args...)
	raw := execute(t, testStore, 0, cmd...)
	var rows []map[string]string
	if json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != len(ids) || len(actions) != len(ids) {
		t.Fatal("expected one decision per selected note")
	}
	for i, row := range rows {
		if len(row) != 4 || row["id"] != ids[i] || row["kind"] != "note" ||
			row["action"] != actions[i] || strings.TrimSpace(row["reason"]) == "" {
			t.Fatalf("expected only id, kind, action %q and reason at position %d", actions[i], i)
		}
	}
	return rows
}

func TestPrivateReportSelection(t *testing.T) {
	home := privateHome(t)
	storeDir := filepath.Join(home, "store")
	t.Setenv("CAIRN_DATABASE", filepath.Join(storeDir, "private.sqlite"))
	dir := filepath.Join(home, "topics")
	noteFile(t, dir, "a.md", "SYNTHETIC_PRIVATE repeated")
	noteFile(t, dir, "b.md", "SYNTHETIC_PRIVATE repeated")
	noteFile(t, dir, "c.md", "SYNTHETIC_PRIVATE excluded")
	args := []string{"--from", "claude", "--memory-dir", dir, "--project", "demo"}
	items := scan(t, args)
	if len(items) != 3 {
		t.Fatal("expected three available notes")
	}
	ids := []string{items[1].ID, items[0].ID}
	selected := slices.Concat(args, ids)
	privateReport(t, selected, ids, "new", "duplicate")
	privateReport(t, append([]string{"--keep-duplicates"}, selected...), ids, "new", "duplicate")
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Fatal("report created private storage")
	}
	save(t, append(args, items[2].ID)...)
	noteFile(t, dir, "c.md", "SYNTHETIC_PRIVATE changed")
	mixed := slices.Concat([]string{items[2].ID}, ids)
	privateReport(t, slices.Concat(args, mixed), mixed, "conflict", "new", "duplicate")
	execute(t, testStore, 1, slices.Concat([]string{"import", "--private"}, args, mixed)...)
	if saved := save(t, selected...); saved.Saved != 1 || saved.Skipped != 1 {
		t.Fatal("import disagrees with the report")
	}
	privateReport(t, selected, ids, "unchanged", "duplicate")
	if saved := save(t, append([]string{"--keep-duplicates"}, selected...)...); saved.Saved != 1 {
		t.Fatal("expected explicit approval to save the second copy")
	}
	privateReport(t, selected, ids, "unchanged", "unchanged")
}

func TestPrivateReportRejectsSensitiveInput(t *testing.T) {
	home := privateHome(t)
	for _, text := range []string{"token=SYNTHETIC_PRIVATE", "password: SYNTHETIC_PRIVATE"} {
		file := noteFile(t, home, "review.md", text)
		if execute(t, testStore, 1, "import", "--private", "--report", "--file", file, "--json") != "" {
			t.Fatal("expected rejection before reporting")
		}
	}
}

func TestPrivateReportReviewedFile(t *testing.T) {
	home := privateHome(t)
	file := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE original")
	args := []string{"--from", "kiro", "--file", file}
	ids := save(t, args...).IDs
	same := privateReport(t, args, ids, "unchanged")
	execute(t, testStore, 0, "memory", "update", "--revision", "1", ids[0], "SYNTHETIC_PRIVATE local")
	edited := privateReport(t, args, ids, "unchanged")
	if edited[0]["reason"] == same[0]["reason"] {
		t.Fatal("a preserved private edit should have its own explanation")
	}
	noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE incoming")
	privateReport(t, args, ids, "conflict")
	plain := execute(t, testStore, 0, append([]string{"import", "--private", "--report"}, args...)...)
	if !strings.Contains(plain, ids[0]) || !strings.Contains(plain, "conflict") {
		t.Fatal("expected a conflict for the same note in the text report")
	}
	if !strings.Contains(execute(t, testStore, 0, "memory", "show", ids[0]), "SYNTHETIC_PRIVATE local") {
		t.Fatal("report overwrote a private edit")
	}
}

func TestPrivateReportProtectsSourceHistory(t *testing.T) {
	home := privateHome(t)
	file := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE original")
	args := []string{"--file", file, "--from", "codex"}
	ids := save(t, args...).IDs
	other := noteFile(t, home, "other/review.md", "SYNTHETIC_PRIVATE original")
	privateReport(t, []string{"--file", other, "--from", "codex"}, ids, "conflict")
	execute(t, testStore, 0, "memory", "delete", "--revision", "1", ids[0])
	privateReport(t, args, ids, "conflict")
	if execute(t, testStore, 0, "memory", "list") != "" {
		t.Fatal("report restored a deleted note")
	}
}

func TestPrivateReportDoesNotHideStoreErrors(t *testing.T) {
	home := privateHome(t)
	args := []string{"--file", noteFile(t, home, "review.md", "Reviewed note")}
	save(t, args...)
	sibling := save(t, "--file", noteFile(t, home, "sibling.md", "Second note"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := testStore(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if _, err = db.DB.ExecContext(
		t.Context(),
		"UPDATE cairn_notes SET payload='{}' WHERE id=$1",
		sibling.IDs[0],
	); err != nil {
		t.Fatal(err)
	}
	if out := execute(t, testStore, 1, "import", "--private", "--report", "--json", "--file", args[1]); out != "" {
		t.Fatal("incomplete comparison returned a decision")
	}
}

func TestPrivateReportDistinguishesVaultRestrictions(t *testing.T) {
	home, _ := switchHome(t)
	const text = "Migration via cedar"
	dir := filepath.Join(home, "Vault")
	write(t, dir, "decision.md", text)
	runRefresh(t)
	runProject(t, 0, "vault", "connect", dir, "--here", "--note", "decision.md", "--apply")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	project := projectStatus(t).Project
	search := func() string {
		return runProject(t, 0, "agent", "search", "cedar")
	}
	if strings.Contains(search(), text) {
		t.Fatal("vault recall was not approved")
	}
	args := []string{"--project", project, "--file", noteFile(t, home, "excerpt.md", text)}
	preview := save(t, append(args, "--dry-run")...)
	if preview.New != 1 || preview.Skipped != 0 {
		t.Fatal("a restricted vault note suppressed an unrestricted excerpt")
	}
	privateReport(t, args, preview.IDs, "new")
	if strings.Contains(search(), text) {
		t.Fatal("preview changed agent access")
	}
	if got := save(t, args...); got.Saved != 1 {
		t.Fatal("expected to save the separate excerpt")
	}
	if got := search(); !strings.Contains(got, preview.IDs[0]) || strings.Contains(got, "obsidian") {
		t.Fatal("only the separately imported excerpt should be searchable")
	}
	other := noteFile(t, home, "another.md", text)
	again := save(t, "--project", project, "--file", other, "--dry-run")
	if again.Skipped != 1 || again.New != 0 {
		t.Fatal("unrestricted copy should now count as a duplicate")
	}
}
