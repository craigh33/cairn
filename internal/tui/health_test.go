package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/pkg/service"
)

func TestOpenHealth(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press(tea.KeyPgDown)
	s.show("› Library health")
	cancelled := s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.complete(cancelled)
	s.show("Cancelled")
	s.show("› Library health")
	s.complete(s.press(tea.KeyEnter))
	s.show("Library health · sqlite")
	s.show("No findings")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("› Exact duplicates")
	s.show("Possible conflicts")
	s.show("Stale memories")
	s.press(tea.KeyEnter)
	s.show("No findings in this group")
	s.press(tea.KeyEsc)
	s.show("› Library health")
}

func TestHealthRows(t *testing.T) {
	s, home := fresh(t)
	const dir = ".claude/projects/garden/memory/"
	fixture(t, home, dir+"one.md", "Always use fixtures")
	fixture(t, home, dir+"two.md", "Never use fixtures")
	s.complete(s.model.Init())
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("2 memories")
	s.press(tea.KeyEnter)
	s.show("Different values for the same preference")
	s.show("› View comparison")
	s.press(tea.KeyEnter)
	s.show("Private comparison")
	s.show("Source Claude Code · Agents None")
	s.show("Always use fixtures")
	s.show("Never use fixtures")
	s.press(tea.KeyEsc)
	s.press(tea.KeyPgDown)
	s.show("› Dismiss")
	s.press(tea.KeyEnter)
	s.show("Memories and sharing stay unchanged")
	s.press(tea.KeyEsc)
	s.show("› Dismiss")
	s.press(tea.KeyUp)
	s.show("› Keep both")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Decision saved on this machine")
	s.show("Reviewed")
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("Kept")
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Reopen")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Reopened for review")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("2 memories")
}

func TestOpenHealthMemory(t *testing.T) {
	s, home := fresh(t)
	const dir = ".claude/projects/garden/memory/"
	fixture(t, home, dir+"one.md", "Use fixtures")
	fixture(t, home, dir+"two.md", "Use fixtures")
	s.complete(s.model.Init())
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Identical text, scope and restrictions")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Open 2")
	s.complete(s.press(tea.KeyEnter))
	s.show("Memory details")
	s.show("Source Claude Code · revision 1")
	s.press(tea.KeyEnter)
	s.show("Edit memory")
	s.show("History")
	s.show("Retire from my library")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEsc))
	s.show("› Exact duplicates")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	db := importStore(t)
	records, err := db.ListAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range records {
		if _, err = service.NewMemories(db).Update(t.Context(), n.ID, n.Revision, "Later choice"); err != nil {
			t.Fatal(err)
		}
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Memory changed")
	s.show("› Open 1")
}

func TestOpenHealthMemoryModule(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	fixture(t, dir, "modules/onboarding/memories/decision.md", "Policy\nReview by: 2000-01-01")
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Review selection")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Review due 2000-01-01")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("team/onboarding/decision")
	s.press(tea.KeyEnter)
	s.show("Correct privately")
	s.show("Exclude")
}
