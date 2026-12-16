package tui_test

import (
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestPortableReviewDuplicates(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/a.md", "Write tests first")
	fixture(t, home, ".claude/rules/b.md", "Write tests first")
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Skipped possible duplicate")
	s.complete(s.press('d'))
	s.show("Possible duplicates included")
	s.complete(s.press('d'))
	s.show("Skipped possible duplicate")
	s.complete(s.press('d'))
	s.press('a')
	s.complete(s.press('y'))
	s.show("Saved to")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Root: prefs.Config.Root}
	items, err := w.Inventory(t.Context())
	if err != nil || len(items) != 2 {
		t.Fatalf("expected two library entries, got %d: %v", len(items), err)
	}
}
