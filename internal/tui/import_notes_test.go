package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func (s session) reviewFile(path string) {
	s.t.Helper()
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: path})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.complete(s.press('r'))
}

func TestReviewedFileRequiresUnchangedSource(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	if err := os.WriteFile(path, []byte("Reviewed excerpt"), 0600); err != nil {
		t.Fatal(err)
	}
	s.startDiscovery()
	s.reviewFile(path)
	s.show("Save private memories?")
	s.show("Reviewed excerpt")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.reviewFile(path)
	s.show("1 new")
	if err := os.WriteFile(path, []byte("Changed during review"), 0600); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("source changed")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestClaudeProjectTopicsPrivateImport(t *testing.T) {
	s, home := fresh(t)
	profile := filepath.Join(home, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", profile)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "sample")
	dir := filepath.Join(profile, "projects", "sample", "memory")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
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
	s.startDiscovery()
	if err := os.WriteFile(filepath.Join(dir, "topic.md"), []byte("A private project note"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(prefs.Config.Root, "cairn.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	review := func() {
		s.complete(s.press('m'))
		s.show("Confirm Claude memory directory")
		s.complete(s.press(tea.KeyEnter))
		s.show("topic.md")
		s.press(' ')
		s.complete(s.press('r'))
	}
	review()
	s.show("A private project note")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	review()
	s.show("Already up to date")
	s.show("1 unchanged")
	after, err := os.ReadFile(manifest)
	if err != nil || string(before) != string(after) {
		t.Fatalf("unexpected portable manifest change %v", err)
	}
}

func TestReviewedFileRestore(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.startDiscovery()
	s.reviewFile(path)
	s.complete(s.press('y'))
	s.show("1 imported")
	s.press('d')
	s.complete(s.press('y'))
	s.show("Memory deleted")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(path)
	s.show("deleted locally")
	s.press('i')
	s.show("Resolve private memory?")
	s.complete(s.press('y'))
	s.show("Memory reviewed")
	s.complete(s.press(tea.KeyEnter))
	s.show("Reviewed excerpt")
}

func TestReviewedFilePrivateEdit(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.startDiscovery()
	s.reviewFile(path)
	s.complete(s.press('y'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " private edit"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(path)
	s.show("source unchanged, kept your private edit")
}
