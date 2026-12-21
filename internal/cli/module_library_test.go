package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestLibraryModules(t *testing.T) {
	origin, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(origin)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", "codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db, err := testStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	items, err := cli.LibraryModules(ctx, prefs, db)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	if items[0].Note.ID != items[1].Note.ID || items[0].Qualified().ID == items[1].Qualified().ID {
		t.Fatal("lost module identity")
	}
	if records, listErr := db.ListAll(ctx); listErr != nil || len(records) > 0 {
		t.Fatal("subscription copied to writable memory store", listErr)
	}
	before := startWithStore(t, "codex", unavailable)
	if !strings.Contains(before, items[0].Qualified().ID) {
		t.Fatal("missing approved offline memory", before)
	}
	path := filepath.Join(home, ".cairn/cairn.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(strings.ReplaceAll(string(raw), `"codex"`, `"claude"`)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := startWithStore(t, "codex", unavailable); strings.Contains(got, items[0].Qualified().ID) {
		t.Fatal("delivered a changed module policy")
	}
	if records, readErr := cli.LibraryModules(ctx, prefs, db); readErr != nil || len(records) != 0 {
		t.Fatal("hand-edited policy granted access", readErr)
	}
}
