package dotfiles_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPortablePreferenceFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plan := filesystem.NewPlan(dir)
	copyFile, raw, err := dotfiles.ReadPreferences(plan, "garden")
	if err != nil || raw != nil || len(copyFile.Rules) != 0 {
		t.Fatal(err)
	}
	rule := service.PortablePreference{Source: "claude", CorrectedBy: "cursor", Text: "Use gofmt"}
	copyFile.Rules = append(copyFile.Rules, rule)
	if err = copyFile.Stage(plan, raw); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	plan = filesystem.NewPlan(dir)
	file, raw, err := dotfiles.ReadPreferences(plan, "garden")
	if err != nil || len(file.Rules) != 1 || file.Rules[0] != rule {
		t.Fatal(err)
	}
	file.Rules = file.Rules[:0]
	if err = file.Stage(plan, raw); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	file, raw, err = dotfiles.ReadPreferences(plan, "garden")
	if err != nil || len(file.Rules) != 0 || strings.Contains(string(raw), rule.Text) {
		t.Fatal(err, string(raw))
	}
}

func TestPortablePreferenceFileRejectsUnreviewedFields(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plan := filesystem.NewPlan(dir)
	path := filepath.Join(dir, "projects", "garden", "preferences.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const head = "version=1\nproject='garden'\n"
	const row = "[[rules]]\nsource='cursor'\ntext='Use tests'\n"
	for _, input := range []string{
		head + row + "TEXT='different'", head + row + "SOURCE='codex'", head + row + "targets=['codex']\n", head + row + "id='private-note'\n", head + row + "[rules.memory]\nid='x'\n",
		head + row + "source='kiro'", head + row + row, head + row + "directory='sub'", head + "checkout='local'\n" + row,
		"version=2\nproject='garden'\n" + row, "version=1\nproject='other'\n" + row, row,
		head + row + "\n[[rules]]\nsource='codex'\ntext='Use token'\n", strings.Repeat(" ", 65537),
	} {
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := dotfiles.ReadPreferences(plan, "garden"); err == nil {
			t.Fatal("accepted invalid document")
		}
	}
	for _, project := range []string{"", "..", "../other", "personal/nested"} {
		if _, _, err := dotfiles.ReadPreferences(plan, project); err == nil {
			t.Fatal("accepted invalid scope")
		}
	}
}

func TestPortablePreferenceProjectLabels(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	add := func(folder, content string) {
		t.Helper()
		p := filepath.Join(dir, "projects", folder, "preferences.toml")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	topic := func(label string) string {
		return "version=1\nproject='" + label + "'\n[[rules]]\nsource='cursor'\ntext='Check tests'"
	}
	add("garden-abc", topic("garden-abc"))
	add("empty", "version=1\nproject='empty'\nrules=[]")
	add("mismatch", topic("another"))
	add("nested/other", topic("other"))
	add("invalid name", topic("invalid name"))
	add("huge", strings.Repeat(" ", 65537))
	add("unsafe", topic("unsafe")+"\ntargets=['codex']")
	plan := filesystem.NewPlan(dir)
	projects := dotfiles.PreferenceProjects(t.Context(), plan)
	if len(projects) != 1 || projects[0] != "garden-abc" {
		t.Fatal("unexpected projects", projects)
	}
}

func TestPortablePreferenceSymlinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	other := t.TempDir()
	topic := "version=1\nproject='garden'\n[[rules]]\nsource='cursor'\ntext='Check tests'"
	file := filepath.Join(other, "preferences.toml")
	if err := os.WriteFile(file, []byte(topic), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "projects", "garden")
	if err := os.Symlink(other, project); err != nil {
		t.Skip("symlinks unavailable")
	}
	check := func() {
		t.Helper()
		plan := filesystem.NewPlan(dir)
		if len(dotfiles.PreferenceProjects(t.Context(), plan)) > 0 {
			t.Fatal("offered linked project")
		}
		if _, _, err := dotfiles.ReadPreferences(plan, "garden"); err == nil {
			t.Fatal("read linked file")
		}
	}
	check()
	if err := os.Remove(project); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(project, "preferences.toml")); err != nil {
		t.Skip("symlinks unavailable")
	}
	check()
}
