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
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/service"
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

func TestQueueSelectionManualAfterCompleted(t *testing.T) {
	for _, key := range []rune{'r', tea.KeyEnter} {
		t.Run(tea.KeyPressMsg{Code: key}.String(), func(t *testing.T) {
			s, home := fresh(t)
			fixture(t, home, "note.md", "Provider note")
			fixture(t, home, "manual.md", "Second note")
			s.startDiscovery()
			s.addFile("note.md")
			s.press('b')
			s.complete(s.press(tea.KeyEnter))
			s.complete(s.press('y'))
			s.show("1 saved")
			s.press(tea.KeyEsc)
			s.press(tea.KeyPgUp)
			s.press(tea.KeyEnter)
			s.show("Markdown file")
			s.model.Update(tea.PasteMsg{Content: "~/manual.md"})
			s.complete(s.press(tea.KeyEnter))
			s.press(' ')
			if key == tea.KeyEnter {
				s.press(tea.KeyDown)
			}
			s.complete(s.press(key))
			s.show("Save private memories?")
			s.show("Second note")
		})
	}
}

func TestImportGroupLocalSync(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "note.md", "Garden decision")
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	s.complete(s.press('l'))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.addFile("note.md")
	s.press('b')
	s.show("Review imports")
	s.complete(s.press(tea.KeyEnter))
	s.show("Eligible notes will also go to .cairn.")
	s.complete(s.press('y'))
	s.show("1 saved")
	entries, err := (cli.Workspace{Root: filepath.Join(home, ".cairn")}).Inventory(t.Context())
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestIndependentImportApprovals(t *testing.T) {
	s, home := mixedImport(t)
	// Keep the full skill preview visible when the temporary home path wraps.
	s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	s.assertLibrary(0)
	s.show("Portable Library")
	s.press('j')
	s.press('?')
	s.show("  r Review")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
	s.show("Private garden decision")
	s.show("No portable copies")
	s.press(tea.KeyEsc)
	s.show("Review imports")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("1 saved")
	s.show("↑↓ Next")
	s.press('?')
	if strings.Contains(s.model.View().Content, "  r Memories") {
		t.Fatal("offered to leave with imports pending")
	}
	s.press(tea.KeyEsc)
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
	s.press('?')
	s.show("  r Retry")
	s.press(tea.KeyEsc)
	s.assertLibrary(0)
	fixture(t, home, skillFile, skillText)
	s.complete(s.press(tea.KeyEnter))
	s.show("1 new")
	s.complete(s.press('y'))
	s.assertLibrary(1)
	s.show("Enter Library")
	s.press('?')
	s.show("  r Library")
	s.press(tea.KeyEsc)
	s.press('j')
	s.show("Enter Memories")
	s.press('?')
	s.show("  r Memories")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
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
	s.show("Import files")
	s.press('p')
	s.show("before changing scope")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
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
	s.show("Import files")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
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
	s.show("same text and restrictions")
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
	s.show("Space Pick")
	s.press(' ')
	s.press('?')
	s.show("b Add")
	s.press(tea.KeyEsc)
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

func (s session) totals(want ...string) {
	s.t.Helper()
	s.show("t Totals")
	s.press('t')
	s.show("Import totals")
	for _, text := range want {
		s.show(text)
	}
	s.press(tea.KeyEsc)
	s.show("Review imports")
}

func TestImportTotalsAcrossGroups(t *testing.T) {
	s, home := mixedImport(t)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 21})
	s.press(tea.KeyEsc)
	fixture(t, home, "copy.md", "Private garden decision")
	s.addFile("copy.md")
	s.addFile("note.md")
	s.press('b')
	s.totals(
		"Portable Library · 1 item",
		"0 skipped · 1 pending",
		"Private Memories · 3 items",
		"0 skipped · 3 pending",
	)
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.press('y')
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.press('y')
	s.totals("1 saved · 1 unchanged", "1 skipped · 0 pending", "0 skipped · 1 pending")
	s.press('x')
	s.totals("Private Memories · 3 items", "1 saved · 1 unchanged")
	s.press('k')
	s.press('k')
	s.complete(s.press(tea.KeyEnter))
	fixture(t, home, skillFile, skillText+" Revised")
	s.complete(s.press('y'))
	s.show("Enter Retry")
	s.totals("0 saved · 0 unchanged", "0 conflicts · 1 failed", "1 saved · 1 unchanged")
	s.complete(s.press(tea.KeyEnter))
	s.totals("Portable Library · 1 item", "0 conflicts · 1 failed")
	fixture(t, home, skillFile, skillText)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEsc)
	s.totals("0 skipped · 1 pending", "1 skipped · 0 pending")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('t')
	s.show("1 saved · 0 unchanged")
	s.show("1 saved · 1 unchanged")
	for _, forbidden := range []string{"1 failed", "1 pending", "Private garden decision", "demo/SKILL.md"} {
		if strings.Contains(s.model.View().Content, forbidden) {
			t.Fatalf("unexpected %q in totals", forbidden)
		}
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Portable Library · 1 item")
	s.press(tea.KeyPgDown)
	s.show("Private Memories · 3 items")
	s.press(tea.KeyEsc)
	s.show("Enter Library")
	s.assertLibrary(1)
}

func TestImportTotalsPartialConflict(t *testing.T) {
	s, home := mixedImport(t)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, skillFile, skillText+" Updated")
	fixture(t, home, ".claude/rules/new.md", "One more rule")
	s.press('s')
	s.complete(s.press('y'))
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press('r')
	s.complete(s.press(tea.KeyEnter))
	s.show("1 conflict")
	s.totals("Portable Library · 3 items", "1 saved · 0 unchanged", "0 skipped · 1 pending", "1 conflict · 0 failed")
	s.press('x')
	s.totals("Portable Library · 1 item", "1 saved · 0 unchanged", "0 conflicts · 0 failed")
	s.assertLibrary(1)
}

func TestGroupTotalsFailedWrites(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "a.md", "Existing topic")
	fixture(t, dir, "b.md", "Existing topic")
	fixture(t, dir, "c.md", "New topic")
	s.openTopics()
	s.press(' ')
	s.press('b')
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.openTopics()
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press('r')
	s.complete(s.press(tea.KeyEnter))
	s.show("1 new · 1 unchanged · 1 skipped")
	db := importStore(t)
	if _, err := db.DB.ExecContext(t.Context(), `CREATE TRIGGER fail_import BEFORE INSERT ON cairn_notes
 BEGIN SELECT RAISE(ABORT, 'blocked'); END`); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.totals("Private Memories · 4 items", "1 saved · 1 unchanged", "1 skipped · 0 pending", "0 conflicts · 1 failed")
	if saved, err := db.ListAll(t.Context()); err != nil || len(saved) != 1 {
		t.Fatal("failed transaction wrote a note", err)
	}
	if _, err := db.DB.ExecContext(t.Context(), "DROP TRIGGER fail_import"); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.totals("Private Memories · 4 items", "2 saved · 1 unchanged", "1 skipped · 0 pending", "0 conflicts · 0 failed")
}

func TestGroupPrivateConflictTotals(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "a.md", "Initial decision")
	fixture(t, dir, "b.md", "Existing decision")
	fixture(t, dir, "c.md", "New decision")
	for _, count := range []int{2, 3} {
		s.openTopics()
		for range count {
			s.press(' ')
			s.press('j')
		}
		s.press('b')
	}
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	// A separate client changes one of the two saved notes before
	// the user reviews the group containing those notes and a new one.
	db := importStore(t)
	saved, err := db.ListAll(t.Context())
	if err != nil || len(saved) != 2 {
		t.Fatal("expected two saved notes", err)
	}
	if _, err = service.NewMemories(db).Update(t.Context(), saved[0].ID, 1, "Private change"); err != nil {
		t.Fatal(err)
	}
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("1 conflict")
	s.totals("2 saved · 1 unchanged", "0 skipped · 1 pending", "1 conflict · 0 failed")
}

func importStore(t testing.TB) *repository.Notes {
	t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.DB.Close() })
	return db
}

func TestGroupKeepsPrivateEdit(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "decision.md", "Original choice")
	s.startDiscovery()
	s.addFile("decision.md")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	db := importStore(t)
	notes, err := db.ListAll(t.Context())
	if err != nil || len(notes) != 1 {
		t.Fatal("expected one saved note", err)
	}
	if _, err = service.NewMemories(db).Update(t.Context(), notes[0].ID, 1, "My change"); err != nil {
		t.Fatal(err)
	}
	s.addFile("decision.md")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.show("keep private edit")
	s.show("0 new · 1 unchanged")
	if s.press('y') != nil {
		t.Fatal("no change should require a write")
	}
	s.totals("1 saved · 1 unchanged", "0 conflicts · 0 failed")
	s.complete(s.press(tea.KeyEnter))
	s.show("My change")
}
