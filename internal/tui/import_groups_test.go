package tui_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const skillText = "---\nname: demo\ndescription: Check docs\n---\nUse the library."
const skillFile = ".claude/skills/demo/SKILL.md"

func (s session) addFile(name string) {
	s.t.Helper()
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: "~/" + name})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('b')
	s.show("1 added")
}

func mixedImport(t *testing.T) (session, string) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "note.md", "Private garden decision")
	fixture(t, home, skillFile, skillText)
	fixture(t, home, ".claude/skills/demo/assets/input.txt", "Expected companion")
	s.startDiscovery()
	s.addFile("note.md")
	s.press('s')
	s.complete(s.press('y'))
	s.show("demo")
	s.press(' ')
	s.press('r')
	s.show("Review imports")
	s.show("Private Memories")
	s.show("Portable Library")
	return s, home
}

func (s session) assertLibrary(want int) {
	s.t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		s.t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root}
	items, err := w.Inventory(s.t.Context())
	if err != nil || len(items) != want {
		s.t.Fatalf("got %d portable entries, expected %d, err %v", len(items), want, err)
	}
	for _, item := range items {
		if string(item.Kind) != "skill" || len(item.Files) != 2 {
			s.t.Fatal("only the complete reviewed skill should be portable")
		}
	}
}

func TestIndependentImportApprovals(t *testing.T) {
	s, home := mixedImport(t)
	s.assertLibrary(0)
	s.show("Portable Library")
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("Private garden decision")
	s.show("No portable copies")
	s.press(tea.KeyEsc)
	s.show("Review imports")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("1 saved")
	s.show("↑↓ Next")
	s.press(tea.KeyEnter)
	s.show("remaining imports")
	s.assertLibrary(0)
	s.press('k')
	s.complete(s.press(tea.KeyEnter))
	s.show("Portable Library")
	s.show("Use the library.")
	if strings.Contains(s.model.View().Content, "Private garden decision") {
		t.Fatal("note leaked into portable review")
	}
	fixture(t, home, skillFile, skillText+" Changed")
	s.complete(s.press('y'))
	s.show("source changed")
	s.show("1 failed")
	s.show("1 saved")
	s.assertLibrary(0)
	fixture(t, home, skillFile, skillText)
	s.complete(s.press(tea.KeyEnter))
	s.show("1 new")
	s.complete(s.press('y'))
	s.assertLibrary(1)
	s.show("Enter Library")
	s.press('j')
	s.show("Enter Memories")
	s.complete(s.press(tea.KeyEnter))
	s.show("Private garden decision")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.addFile("note.md")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.show("0 new · 1 unchanged")
	s.press('y')
	s.show("0 saved · 1 unchanged")
	data, err := os.ReadFile(filepath.Join(home, skillFile))
	if err != nil || !bytes.Equal(data, []byte(skillText)) {
		t.Fatal("modified provider skill", err)
	}
}

func TestMixedImportCancellation(t *testing.T) {
	s, _ := mixedImport(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEsc)
	s.press('x')
	s.show("Private Memories")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Providers")
	s.press('p')
	s.show("before changing scope")
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.assertLibrary(0)
}

func TestGroupReviewStaleNote(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden.md", "Unchanged source")
	s.startDiscovery()
	s.addFile("garden.md")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.show("Unchanged source")
	fixture(t, home, "garden.md", "Replaced source")
	s.complete(s.press('y'))
	s.show("source changed")
	s.show("1 failed")
	s.press('y')
	s.press('x')
	s.show("Providers")
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestGroupedDuplicateChoices(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "one.md", "Common private decision")
	fixture(t, home, "two.md", "Common private decision")
	s.startDiscovery()
	s.addFile("one.md")
	s.addFile("two.md")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("0 new · 0 unchanged · 1 skipped")
	s.show("skip duplicate")
	s.complete(s.press('d'))
	s.show("1 new · 0 unchanged · 0 skipped")
	s.show("keep duplicate")
	s.complete(s.press('d'))
	s.press('y')
	s.show("0 saved · 0 unchanged · 1 skipped")
	s.complete(s.press(tea.KeyEnter))
	s.show("Common private decision")
}

func TestGroupedPortableConflict(t *testing.T) {
	s, home := mixedImport(t)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.assertLibrary(1)
	s.press(tea.KeyEsc)
	fixture(t, home, skillFile, skillText+" Changed")
	s.press('s')
	s.complete(s.press('y'))
	s.press(' ')
	s.press('r')
	s.complete(s.press(tea.KeyEnter))
	s.show("1 conflict")
	s.press('x')
	s.show("Private Memories")
	s.assertLibrary(1)
}

func TestGroupedCompactFilter(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/a.md", "First rule")
	fixture(t, home, ".claude/rules/b.md", "Unselected detail")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 21})
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("b Add")
	s.press(' ')
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "b.md"})
	s.press(tea.KeyEnter)
	s.press('b')
	s.press('b')
	s.show("Portable Library")
	s.complete(s.press(tea.KeyEnter))
	s.show("1 new")
	s.press(tea.KeyPgDown)
	screen := s.model.View().Content
	if strings.Contains(screen, "Unselected detail") || strings.Contains(screen, "b.md") {
		t.Fatal("unselected file in diff")
	}
	s.press(tea.KeyEsc)
	s.show("1 item")
}
