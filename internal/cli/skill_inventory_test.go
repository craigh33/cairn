package cli_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestModuleSkills(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	projectSkill(t, home, "exports", "check", "")
	dir := filepath.Join(home, "team")
	approvedSource(t, "source", "init", dir, "--module", "review", "--bundle", filepath.Join(home, "exports/check"))
	approvedSource(
		t,
		"source",
		"add",
		dir,
		"--as",
		"team",
		"--module",
		"review",
		"--skills",
		"--to",
		"claude,cursor",
	)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	modules, err := cli.Modules(t.Context(), prefs, testStore)
	if err != nil || len(modules) != 2 || modules[1].SkillCount != 1 {
		t.Fatal(modules, err)
	}
	items, err := cli.ModuleSkills(t.Context(), prefs, testStore)
	if err != nil || len(items) != 1 || items[0].Key != "team/review" ||
		!slices.Equal(items[0].Installed, []string{"claude", "cursor"}) {
		t.Fatal(items, err)
	}
	write(t, home, ".claude/skills/check/notes.md", "Local edit")
	items, err = cli.ModuleSkills(t.Context(), prefs, testStore)
	if err != nil || len(items) != 1 || len(items[0].Installed) != 0 ||
		!slices.Equal(items[0].Blocked, []string{"claude", "cursor"}) {
		t.Fatal(items, err)
	}
	checkFile(t, filepath.Join(home, ".claude/skills/check/notes.md"), "Local edit")
}

func TestModuleSkillsLocal(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	projectSkill(t, home, ".claude/skills", "check", "")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	a := findAdoption(t, w, 1)
	ids := []string{a.Items[0].ID}
	review, err := a.Prepare(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	modules, err := cli.Modules(t.Context(), prefs, testStore)
	if err != nil || len(modules) != 1 || modules[0].SkillCount != 1 {
		t.Fatal(modules, err)
	}
	items, err := cli.ModuleSkills(t.Context(), prefs, testStore)
	if err != nil || len(items) != 1 || items[0].Key != cli.LocalModule || len(items[0].Installed) != 0 {
		t.Fatal(items, err)
	}
	if err = a.RecordMatches(t.Context(), ids); err != nil {
		t.Fatal(err)
	}
	items, err = cli.ModuleSkills(t.Context(), prefs, testStore)
	if err != nil || len(items) != 1 || !slices.Equal(items[0].Installed, []string{"claude"}) {
		t.Fatal(items, err)
	}
}
