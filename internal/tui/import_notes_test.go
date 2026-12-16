package tui_test

import (
	"os"
	"path/filepath"
	"strings"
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

func topicSession(t *testing.T) (session, string, string) {
	t.Helper()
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
	return s, dir, filepath.Join(prefs.Config.Root, "cairn.json")
}

func (s session) openTopics() {
	s.t.Helper()
	s.complete(s.press('m'))
	s.show("Confirm Claude memory directory")
	s.complete(s.press(tea.KeyEnter))
}

func TestClaudeProjectTopicsPrivateImport(t *testing.T) {
	s, dir, manifest := topicSession(t)
	fixture(t, dir, "topic.md", "A private project note")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	review := func() {
		s.openTopics()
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
	s.show("Unchanged · Personal")

	fixture(t, home, "excerpt.md", "Edited upstream")
	s.complete(s.press('s'))
	s.show("Conflict · Personal")
}

func TestPrivateFilterKeepsOnlyExplicitSelections(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "alpha.md", "Alpha source")
	fixture(t, dir, "beta.md", "Beta source")
	fixture(t, dir, "gamma.md", "Unselected source")
	s.openTopics()
	s.show("New · demo")
	s.press('r')
	s.show("Select items with Space first")
	s.press(' ')
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "beta.md"})
	s.press(tea.KeyEnter)
	s.show("1 selected · 1 hidden")
	s.press(tea.KeyEnter)
	s.show("demo · New · Private Memories")
	s.show("Beta source")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.show("2 selected · 1 hidden")
	s.complete(s.press('r'))
	s.show("1 selected outside the filter")
	s.show("2 new · 0 unchanged")
	s.show("Portable Library stays unchanged")
	s.show("Alpha source")
	s.show("Beta source")
	if strings.Contains(s.model.View().Content, "Unselected source") {
		t.Fatal("preview exposed the unselected note")
	}
	s.press(tea.KeyEsc)
	s.show("2 selected · 1 hidden")
	s.press(' ')
	s.show("1 selected · 1 hidden")
	s.complete(s.press('r'))
	s.show("1 new · 0 unchanged")
	s.show("Alpha source")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("Alpha source")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.openTopics()
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "unchanged"})
	s.press(tea.KeyEnter)
	s.show("alpha.md")
	if strings.Contains(s.model.View().Content, "beta.md") || strings.Contains(s.model.View().Content, "gamma.md") {
		t.Fatal("saved a deselected or unselected note")
	}
}

func TestPrivateBlockedTopicAndRescan(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "unsafe.md", "password: private-value")
	s.openTopics()
	s.show("Blocked")
	s.press(' ')
	s.show("Sensitive or invalid note hidden")
	s.press('r')
	s.show("Select items with Space first")
	s.press(tea.KeyEnter)
	s.show("Redact or fix the source")
	if strings.Contains(s.model.View().Content, "private-value") {
		t.Fatal("sensitive topic shown")
	}
	s.press(tea.KeyEsc)
	fixture(t, dir, "unsafe.md", "Redacted\x1b]52;c;payload\a")
	s.complete(s.press('s'))
	s.show("New · demo")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Redacted")
	if strings.Contains(s.model.View().Content, "\x1b]52") {
		t.Fatal("preview contains a terminal escape sequence")
	}
}

func TestPrivateRetryRequiresFreshSelection(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "retry.md", "Before")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "retry.md"))
	fixture(t, home, "retry.md", "After")
	s.complete(s.press('y'))
	s.show("s Rescan")
	s.press('y')
	s.show("source changed")
	s.complete(s.press('s'))
	s.press('r')
	s.show("Select items with Space first")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("After")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("After")
}

func TestPrivateTopicConflictAndDuplicate(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "original.md", "Existing source")
	s.openTopics()
	s.press(' ')
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	fixture(t, dir, "original.md", "Changed upstream")
	fixture(t, dir, "repeat.md", "Existing source")
	s.openTopics()
	s.show("Conflict")
	s.show("Duplicate")
	s.press(' ')
	s.show("Compare with the private copy")
	s.press('j')
	s.press(' ')
	s.complete(s.press('r'))
	s.show("1 new · 0 unchanged")
	s.show("Possible duplicate")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("Existing source")
}

func TestPrivateImportFocusesNewlySavedNote(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "first.md", "An unrelated decision")
	fixture(t, home, "second.md", "New decision")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "first.md"))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(filepath.Join(home, "second.md"))
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("New decision")
}
