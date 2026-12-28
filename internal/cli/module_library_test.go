package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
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

func TestVerifyExcludedSkills(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "one.md", "A decision")
	approvedSource(t, "source", "init", dir, "--module", "build", "--file", "one="+file)
	approvedSource(t, "source", "add", dir, "--module", "build", "--skills")
	projectSkill(t, home, "examples", "check", "")
	approvedSource(t, "source", "init", dir, "--module", "build", "--bundle", filepath.Join(home, "examples/check"))
	runRefresh(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	list, err := cli.Modules(t.Context(), prefs, testStore)
	if err != nil || len(list) != 2 || len(list[1].Pending) != 1 {
		t.Fatal(list, err)
	}
	id := "team/build/" + list[1].Pending[0]
	approvedSource(t, "module", "keep", id)
	approvedSource(t, "module", "include", id)
	execute(t, testStore, 0, "module", "accept", id)
	approvedSource(t, "module", "keep", id)
	approvedSource(t, "module", "disable-skills", "team/build")
	approvedSource(t, "module", "include", id)
	execute(t, testStore, 1, "module", "accept", id)
}

func TestDetachedMemory(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	const declaration = "modules/onboarding/cairn.json"
	raw, err := os.ReadFile(filepath.Join(dir, declaration))
	if err != nil {
		t.Fatal(err)
	}
	write(
		t,
		dir,
		declaration,
		strings.Replace(string(raw), `"scope": {}`, `"scope": {}, "extensions": {"author.team": "garden"}`, 1),
	)
	approvedSource(t, "source", "add", dir, "--module", "onboarding")
	const key = "team/onboarding/decision"
	approvedSource(t, "module", "correct", key, "--text", "Local decision")
	target := t.TempDir()
	execute(t, testStore, 0, "config", "export", target, "--correction", key, "--apply")
	data, err := os.ReadFile(filepath.Join(target, "cairn.json"))
	var manifest models.Manifest
	if err != nil || json.Unmarshal(data, &manifest) != nil || len(manifest.Entries) != 1 {
		t.Fatal(err, string(data))
	}
	ext := manifest.Entries[0].Extensions
	if ext["cairn.module"] != key || ext["author.team"] != "garden" {
		t.Fatal("lost source metadata on detach", ext)
	}
}
