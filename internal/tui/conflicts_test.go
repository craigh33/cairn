package tui_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestConflictDiffNarrow(t *testing.T) {
	s, home := fresh(t)
	const topic = ".claude/projects/-Users-example-hill/memory/plan.md"
	fixture(t, home, topic, "same heading\nagreed")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " local"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "same heading\nincoming")
	s.complete(s.press('r'))
	s.complete(s.press('x'))
	const width = 36
	s.model.Update(tea.WindowSizeMsg{Width: width, Height: 16})
	s.show("Claude Code · hill-")
	s.show("Enter Diff  f Full  Esc Defer")
	s.show("m Mine  i Incoming  e Merge")
	s.press(tea.KeyEnter)
	s.show("Line 2")
	s.show("Mine     │ agreed local")
	s.show("Incoming │ incoming")
	for line := range strings.SplitSeq(s.model.View().Content, "\n") {
		if ansi.StringWidth(line) > width {
			t.Fatal("comparison overflowed narrow terminal")
		}
	}
	s.press(tea.KeyEsc)
	s.press('f')
	s.show("same heading")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.press('i')
	s.show("Use incoming version")
	fixture(t, home, topic, "same heading\nlater edit")
	s.complete(s.press('y'))
	s.show("memory or source changed")
	s.complete(s.press('x'))
	s.press(tea.KeyEnter)
	s.show("Mine     │ agreed local")
	s.show("Incoming │ later edit")
	s.press(tea.KeyEsc)
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "\nmerged line"})
	s.press('\x13')
	s.show("Save private merge")
	s.press(tea.KeyEsc)
	s.show("merged line")
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory reviewed")
	if b, err := os.ReadFile(filepath.Join(home, topic)); err != nil || string(b) != "same heading\nlater edit" {
		t.Fatal("resolution modified the source")
	}
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyPgDown)
	s.show("agreed local")
	s.show("merged line")
}

func TestConflictInspectionAndRestore(t *testing.T) {
	s, home := fresh(t)
	const topic = ".claude/projects/-Users-example-hill/memory/plan.md"
	fixture(t, home, topic, "original")
	s.complete(s.model.Init())
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('x'))
	s.show("Enter Inspect  f Full")
	s.press('?')
	s.show("f Full")
	if strings.Contains(s.model.View().Content, "e Merge") {
		t.Fatal("offered a merge for an unavailable source")
	}
	s.press(tea.KeyEsc)
	s.press('i')
	s.show("Enter Inspect")
	s.press(tea.KeyEnter)
	s.show("Unavailable")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "original")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "later")
	s.complete(s.press('x'))
	s.show("Claude Code · hill-")
	s.show("i Restore")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("f Full  Esc Defer  ?")
	s.press('?')
	s.show("f Full")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press('m')
	s.show("Keep private deletion")
	s.press(tea.KeyEsc)
	s.press('i')
	s.show("Restore from incoming")
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("later")
}

func TestConflictContinuesWithFreshSibling(t *testing.T) {
	s, home := fresh(t)
	const dir = ".claude/projects/hill/memory/"
	fixture(t, home, dir+"a.md", "base a")
	fixture(t, home, dir+"b.md", "base b")
	s.complete(s.model.Init())
	db := importStore(t)
	ctx := t.Context()
	notes, err := db.ListAll(ctx)
	if err != nil || len(notes) != 2 {
		t.Fatal("expected two private topics", err)
	}
	for _, note := range notes {
		if _, err = service.NewMemories(db).Update(ctx, note.ID, note.Revision, "edited "+note.Content); err != nil {
			t.Fatal(err)
		}
	}
	fixture(t, home, dir+"a.md", "incoming a")
	fixture(t, home, dir+"b.md", "incoming b")
	s.complete(s.press('x'))
	s.press('m')
	first, second := "a", "b"
	if strings.Contains(s.model.View().Content, "incoming b") {
		first, second = second, first
	}
	s.show("incoming " + first)
	fixture(t, home, dir+second+".md", "newer sibling")
	fixture(t, home, dir+"new.md", "unrelated new memory")
	s.complete(s.press('y'))
	s.show("Needs review")
	s.show("both changed")
	for _, text := range []string{"newer sibling", "edited base", "incoming ", "unrelated new memory"} {
		if strings.Contains(s.model.View().Content, text) {
			t.Fatal("automatic selection exposed note text")
		}
	}
	s.press(tea.KeyEnter)
	s.show("newer sibling")
	s.press(tea.KeyEsc)
	s.press('i')
	s.press(tea.KeyEsc)
	s.show("Needs review")
	s.press('i')
	s.complete(s.press('y'))
	s.show("Overview")
	s.show("Memory reviewed")
	saved, err := db.ListAll(ctx)
	if err != nil || len(saved) != 2 {
		t.Fatal("queue refresh imported another note", err)
	}
	if !slices.ContainsFunc(saved, func(n models.Memory) bool { return n.Content == "edited base "+first }) ||
		!slices.ContainsFunc(saved, func(n models.Memory) bool { return n.Content == "newer sibling" }) {
		t.Fatal("wrong decisions applied")
	}
}

func TestConflictReloadFailureAfterSave(t *testing.T) {
	s, home := fresh(t)
	saving, saved := false, false
	s.model = tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if saved {
			if !cfg.ReadOnly {
				t.Fatal("opened another writable store after the decision")
			}
			return nil, errors.New("storage offline")
		}
		if cfg.ReadOnly {
			return sqlite.Preview(ctx, cfg.Database)
		}
		saved = saving
		return sqlite.Open(ctx, cfg.Database)
	})
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "original")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "incoming")
	s.complete(s.press('x'))
	s.press('i')
	s.show("Restore from incoming")
	saving = true
	s.complete(s.press('y'))
	s.show("Overview")
	s.show("Saved · reload failed · x Retry")
	if s.press('y') != nil {
		t.Fatal("stale confirmation remained active")
	}
	saving, saved = false, false
	s.complete(s.press('x'))
	s.show("No pending memory conflicts")
}
