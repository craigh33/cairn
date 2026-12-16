package tui_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
)

func (s session) noPending() {
	s.t.Helper()
	s.show("Overview")
	if strings.Contains(s.model.View().Content, "suggestion") {
		s.t.Fatal("unexpected suggestion count on Overview")
	}
}

func TestOverviewPendingReview(t *testing.T) {
	s, home := recipientSession(t)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.show("Overview · v 1 suggestion")
	s.show("0 new")
	load, _ := pendingWork(t, s.press('v'))
	s.press(tea.KeyEsc)
	s.complete(load)
	s.show("Cancelled")
	s.show("Overview · v 1 suggestion")
	capturePreference(t, home, "For this repo always write tests")
	s.complete(s.press('r'))
	s.show("Overview · v 2 suggestions")
	s.model.Update(tea.WindowSizeMsg{Width: 112, Height: 40})
	s.show("Overview · v 2 suggestions")
	if strings.Contains(s.model.View().Content, "always") {
		t.Fatal("private wording on Overview")
	}
	s.complete(s.press('v'))
	s.press('2')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("Overview · v 1 suggestion")
	s.complete(s.press('v'))
	s.press('j')
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.noPending()
	s.complete(s.press('r'))
	s.noPending()
}

func TestOverviewPendingScope(t *testing.T) {
	s, home := recipientSession(t)
	s.complete(s.press('r'))
	s.show("Overview · v 1 suggestion")
	s.press('s')
	s.press(tea.KeyEsc)
	s.show("Overview · v 1 suggestion")
	s.complete(s.press('v'))
	fixture(t, home, "other/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "other"))
	s.press(tea.KeyEsc)
	s.noPending()
	s.complete(s.press('r'))
	s.noPending()
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.press('r'))
	s.show("Overview · v 1 suggestion")
	s.press('s')
	cmd := cli.Command("test", io.Discard, io.Discard, nil, nil)
	cmd.SetArgs([]string{"agent", "disconnect"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.press(tea.KeyEsc)
	s.noPending()
	s.complete(s.press('r'))
	s.noPending()
}

func TestOverviewPendingStorage(t *testing.T) {
	_, home := recipientSession(t)
	opens := 0
	s := session{
		t,
		tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			opens++
			return sqlite.Open(ctx, cfg.Database)
		}),
	}
	s.complete(s.model.Init())
	s.show("Overview · v 1 suggestion")
	s.press('s')
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
	s.press(tea.KeyEsc)
	s.noPending()
	if opens != 1 {
		t.Fatalf("expected one database open, got %d", opens)
	}
}

func TestOverviewFailedReloadAfterReview(t *testing.T) {
	recipientSession(t)
	failReload := false
	s := session{
		t,
		tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			if failReload && cfg.ReadOnly {
				return nil, errors.New("private storage unavailable")
			}
			return sqlite.Open(ctx, cfg.Database)
		}),
	}
	s.complete(s.model.Init())
	s.show("Overview · v 1 suggestion")
	s.complete(s.press('v'))
	s.press('d')
	failReload = true
	s.complete(s.press('y'))
	s.show("private storage unavailable")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.noPending()
}

func TestOverviewUnreadablePreferences(t *testing.T) {
	s, _ := recipientSession(t)
	s.complete(s.model.Init())
	s.show("Overview · v 1 suggestion")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.DB.ExecContext(t.Context(), "UPDATE cairn_preferences SET payload = 'bad'"); err != nil {
		t.Fatal(err)
	}
	if err = store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.show("0 new")
	s.noPending()
}
