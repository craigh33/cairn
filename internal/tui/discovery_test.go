package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (s session) startDiscovery() {
	s.t.Helper()
	s.complete(s.model.Init())
	s.complete(s.press('i'))
	s.show("Providers")
}

func TestDiscoveryScanConsent(t *testing.T) {
	s, home := fresh(t)
	s.startDiscovery()
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press('s')
	s.show("Scan selected sources?")
	s.press(tea.KeyEsc)
	s.show("Not scanned")
	dir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "AGENTS.md"),
		[]byte("Build in a temporary directory."),
		0600,
	); err != nil {
		t.Fatal(err)
	}
	s.press('s')
	s.complete(s.press('y'))
	s.show("2 scanned")
	s.show("1 instruction")
	s.press(tea.KeyEnter)
	s.show("AGENTS.md")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
	s.show("Not scanned")
}

func TestAutoIgnoreNonSkillFolders(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/skills/archive/.DS_Store", "ignored")
	fixture(t, home, ".claude/CLAUDE.md", "Keep the working copy clean")
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("CLAUDE.md")
}

func TestClaudeSkillLinks(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".agents/skills/example/SKILL.md", "---\nname: example\ndescription: Review\n---\nCheck")
	dir := filepath.Join(home, ".claude", "skills")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.agents/skills/example", filepath.Join(dir, "example")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	const warning = "Skipped Claude skill links (1)"
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("Portable Library estimates (0)")
	s.show(warning)

	s.press(tea.KeyEsc)
	fixture(t, home, ".claude/CLAUDE.md", "Keep the working copy clean")
	s.press('s')
	s.complete(s.press('y'))
	s.show("CLAUDE.md")
	s.show(warning)

	s.press(tea.KeyEsc)
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press('s')
	s.complete(s.press('y'))
	s.show("2 scanned · 0 failed")
	s.show(warning)
	s.show("1 instruction · 0 rules · 0 skills")
	s.show("0 instructions · 0 rules · 1 skill")
	s.press('k')
	s.press(tea.KeyEnter)
	s.show("CLAUDE.md")
	s.show(warning)
}
