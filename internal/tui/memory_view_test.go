package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestMemoryHeading(t *testing.T) {
	for _, tc := range []struct{ project, scope string }{
		{"orchard", "Project · orchard"},
		{"", "Personal"},
	} {
		t.Run(tc.scope, func(t *testing.T) {
			s, home := fresh(t)
			fixture(
				t,
				home,
				".local/state/cairn/profile.toml",
				fmt.Sprintf("version=1\nproject='unrelated'\nrepository=%q\n", home),
			)
			db := service.NewMemories(importStore(t))
			note, err := db.Add(t.Context(), models.Scope{Project: tc.project}, "Fruit trees")
			if err != nil {
				t.Fatal(err)
			}
			s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
			s.complete(s.model.Init())
			s.press('/')
			s.model.Update(tea.PasteMsg{Content: "trees"})
			s.complete(s.press(tea.KeyEnter))
			check := func(title string) {
				t.Helper()
				s.show(title)
				s.show(tc.scope + "\n  Private · only on this machine")
				if strings.Contains(s.model.View().Content, "unrelated") {
					t.Fatal("used default project instead of selected memory")
				}
			}
			s.complete(s.press(tea.KeyEnter))
			check("Memory details")
			s.show("\n  Fruit trees\n")
			s.show("Home Sources")
			s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			s.show("Stored locally · No copy in .cairn")
			s.model.Update(tea.WindowSizeMsg{Width: 12, Height: 8})
			s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
			s.show("\n  Fruit trees\n")
			s.press(tea.KeyHome)
			s.show("Source cairn · revision 1")
			s.show("Stored locally · No copy in\n  .cairn")
			s.press(tea.KeyEnd)
			s.show("\n  Fruit trees\n")
			s.press(tea.KeyEnter)
			check("Memory actions")
			s.press(tea.KeyEnter)
			check("Edit memory")
			s.model.Update(tea.PasteMsg{Content: " in spring"})
			s.press('\x13')
			check("Save private memory?")
			s.complete(s.press('y'))
			got, err := db.Get(t.Context(), note.ID)
			if err != nil || got.Scope != note.Scope || got.Content != "Fruit trees in spring" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestMemoryProgress(t *testing.T) {
	s, _ := fresh(t)
	lines := make([]string, 42)
	for i := range lines {
		lines[i] = fmt.Sprintf("Line %02d · %s", i+1, strings.Repeat("x", 40))
	}
	if _, err := service.NewMemories(importStore(t)).
		Add(t.Context(), models.Scope{Project: "orchard"}, strings.Join(lines, "\n")+"\n"); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.press(tea.KeyEnter))
	s.show("Lines 1–2 of 42")
	s.show("Line 01 · " + strings.Repeat("x", 22) + "\n  " + strings.Repeat("x", 18))
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 22})
	s.press(tea.KeyEnd)
	s.show("Lines 30–42 of 42")
	s.show("Line 42")
	s.show("Memory details · Line 01")
	s.show("Project · orchard")
	s.show("Private · only on this machine")
	s.press(tea.KeyPgUp)
	s.show("Lines 18–30 of 42")
	s.model.Update(tea.WindowSizeMsg{Width: 12, Height: 8})
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Lines 18–19 of 42")
	s.show("Line 18")
	s.show("Memory details · Line 01")
	s.press(tea.KeyHome)
	s.show("Sources · 42 note lines")
	s.press(tea.KeyEnd)
	s.show("Line 42")
}

func TestMemoryLayout(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 20)
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "orchard"})
	s.complete(s.press(tea.KeyEnter))
	for range 7 {
		s.press(tea.KeyDown)
	}
	for _, tc := range []struct {
		width, count int
		toggle       bool
	}{{119, 7, false}, {120, 7, false}, {120, 15, true}, {119, 15, false}} {
		if tc.toggle {
			s.press('t')
		}
		s.model.Update(tea.WindowSizeMsg{Width: tc.width, Height: 24})
		s.show("8 of 20")
		s.show("› Orchard note 00007")
		s.show("orchard · Private")
		view := ansi.Strip(s.model.View().Content)
		if strings.Count(view, "Orchard note") != tc.count || strings.Count(view, "revision 1") != 1 {
			t.Fatal(view)
		}
	}
	s.press(tea.KeyEnd)
	s.show("20 of 20")
	s.press(tea.KeyHome)
	s.show("1 of 20")
	s.press(tea.KeyPgDown)
	s.show("15 of 20")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " updated"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("› Orchard note 00014 updated")
	s.show("15 of 20")
	s.show("revision 2")
}

func TestMemoryRowTemporary(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "codex", "--apply")
	id := strings.Fields(memoryCommand(t, home, "memory", "add", "Seasonal advice"))[0]
	approveMemoryCommand(t, home, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Personal · Ready")
	s.show("Active until 2100")
	s.press(tea.KeyEsc)
	memoryCommand(t, home, "agent", "portable", "codex")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Personal · Sent")
	s.show("Active until 2100")
	s.press('t')
	s.show("Personal · Sent")
}
