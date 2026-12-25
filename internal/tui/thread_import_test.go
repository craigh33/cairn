package tui_test

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/service"
)

func TestPasteThread(t *testing.T) {
	s, db, original := threadSession(t)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.model.Update(
		tea.PasteMsg{
			Content: "Title: Rollout\r1 user: When?\r\n2 agent: OMITTED\n3 agent: After private tests.\r| \tBEGIN;",
		},
	)
	s.show("› Source agent")
	for _, value := range []string{"claude", "rollout", "1,3", "3:7-13"} {
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: value})
		s.press(tea.KeyEnter)
	}
	s.show("› Review and save")
	s.complete(s.press(tea.KeyEnter))
	s.show("Save private discussion?")
	s.show("After [redacted] tests.")
	s.show("› Cancel")
	for _, hidden := range []string{"OMITTED", "private tests", "--approve"} {
		if strings.Contains(s.model.View().Content, hidden) {
			t.Fatal("unexpected preview content", hidden)
		}
	}
	s.press(tea.KeyEsc)
	if items, err := db.Threads(t.Context(), original.Project, "Rollout"); err != nil || len(items) != 0 {
		t.Fatal("saved before confirmation", err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Discussion saved")
	s.show("› Rollout")
	items, err := db.Threads(t.Context(), original.Project, "Rollout")
	if err != nil || len(items) != 1 {
		t.Fatal("missing discussion", err)
	}
	got, err := db.Thread(t.Context(), original.Project, items[0].ID)
	if err != nil || len(got.Turns) != 2 || got.Turns[1].Text != "After [redacted] tests.\n\tBEGIN;" {
		t.Fatal("selection or formatting changed", err)
	}
}

func TestReviewThreadImport(t *testing.T) {
	s, db, original := threadSession(t)
	original.Title = "From file"
	original.ID = uuid.NewString()
	raw, err := service.ExportThread(original)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fixture(t, dir, "export.json", string(raw))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: filepath.Join(dir, "export.json")})
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Review and save")
	s.complete(s.press(tea.KeyEnter))
	s.show("From file")
	fixture(t, dir, "export.json", string(raw)+"\n")
	s.complete(s.press('y'))
	s.show("review the import again")
	if items, e := db.Threads(t.Context(), original.Project, "From file"); e != nil || len(items) != 0 {
		t.Fatal("imported a changed file", e)
	}
	s.show("› Review and save")
	s.complete(s.press(tea.KeyEnter))
	s.show("From file")
	s.complete(s.press('y'))
	s.show("Discussion saved")
}
