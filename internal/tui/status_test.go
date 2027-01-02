package tui_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/tui"
)

func TestRefreshIssues(t *testing.T) {
	s, home := fresh(t)
	t.Setenv("NO_COLOR", "1")
	fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
	fixture(t, home, ".claude/projects/example/memory/skip.md", "password=excluded")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.show("› 2 issues · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Failed · Git sync unavailable")
	s.show("Check the Git destination")
	s.press(tea.KeyPgDown)
	s.show("Pending · 1 skipped")
	s.show("remove any secrets")
	scrolled := s.model.View().Content
	s.press('?')
	s.show("Keyboard shortcuts")
	s.show("PgUp/PgDn Page")
	s.press(tea.KeyHome)
	s.press(tea.KeyF2)
	s.press(tea.KeyEsc)
	if s.model.View().Content != scrolled {
		t.Fatal("help lost the selected issue or its scroll position")
	}
	s.press(tea.KeyHome)
	s.show("Lines 1–")
	s.press(tea.KeyEsc)
	s.press('/')
	s.press(tea.KeyEsc)
	s.show("› 2 issues · Enter to review")
}

func TestReviewStatusKey(t *testing.T) {
	s, _ := fresh(t)
	const problem = "Failed to open the test fixture. "
	s.model = tui.New(t.Context(), "test", func(context.Context, config.Config) (*repository.Notes, error) {
		return nil, errors.New(strings.Repeat(problem, 10) + "Check the folder.")
	})
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.show("Failed ·")
	s.show("· F2")
	before := ansi.Strip(s.model.View().Content)
	s.press(tea.KeyF2)
	s.show("Status details")
	s.press(tea.KeyEnd)
	s.show("Check the folder.")
	for line := range strings.SplitSeq(s.model.View().Content, "\n") {
		if ansi.StringWidth(line) > 36 {
			t.Fatalf("status overflow %q", line)
		}
	}
	s.press(tea.KeyEsc)
	if ansi.Strip(s.model.View().Content) != before {
		t.Fatal("closing the review changed the underlying screen")
	}
}

func TestReviewStatusKeepsDraft(t *testing.T) {
	s, home := fresh(t)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Unfinished changes"})
	s.press('\x13')
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	s.complete(s.press('y'))
	s.show("Sharing changed")
	s.press(tea.KeyF1)
	s.show("F2 Status details")
	s.press(tea.KeyEsc)
	s.press(tea.KeyF2)
	s.show("Status details")
	s.show("to review the draft again")
	s.press('?')
	s.show("Keyboard shortcuts")
	s.model.Update(tea.PasteMsg{Content: "unwanted"})
	s.press(tea.KeyF1)
	s.show("Status details")
	s.model.Update(tea.PasteMsg{Content: "unwanted"})
	if s.press(tea.KeyEsc) == nil {
		t.Fatal("closing the review did not restart the editor cursor")
	}
	s.show("Unfinished changes")
	s.press('\x13')
	s.show("Save memory for sync?")
	if strings.Contains(s.model.View().Content, "unwanted") {
		t.Fatal("review forwarded paste into the draft")
	}
}

func TestRefreshIssuesWithheld(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "memory", "add", "Garden map")
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	s.complete(s.model.Init())
	list, err := importStore(t).ListAll(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatal("expected one note", err)
	}
	path := filepath.Join(home, ".cairn", list[0].Path)
	if err := os.Rename(path, filepath.Join(home, "kept.md")); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.press('r'))
	s.show("2 issues · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · 1 withheld from .cairn")
	s.show("Check Memory details")
	s.show("Restore missing files")
}
