package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (s session) startDiscovery() {
	s.t.Helper()
	s.complete(s.model.Init())
	s.complete(s.press('i'))
	s.show("Import files")
}

func TestConfigurationActions(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex','cursor']\nclaude_topics=false\n")
	fixture(t, home, "note.md", "Garden plan")
	s.startDiscovery()
	s.press(tea.KeyDown)
	s.show("› [ ] Cursor")
	s.show("Enter Project")
	s.press(' ')
	s.show("Press p to choose a project or deselect Cursor")
	s.press(' ')
	s.press(tea.KeyUp)
	s.addFile("note.md")
	s.press(tea.KeyDown)
	s.show("› [ ] Cursor")
	s.press('?')
	s.show("b Review imports")
	if strings.Contains(s.model.View().Content, "Enter Project") {
		t.Fatal("offered to change project with a queued import")
	}
	s.press(tea.KeyEsc)
	s.press(' ')
	s.press('?')
	if strings.Contains(s.model.View().Content, "Enter Scan") {
		t.Fatal("offered a scan without the required project")
	}
}

func TestDiscoveryScanConsent(t *testing.T) {
	s, home := fresh(t)
	s.startDiscovery()
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Scan configuration files?")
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
	s.press(tea.KeyEnter)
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
	s.show("Configuration files (0)")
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

func TestScanFilesRetry(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/CLAUDE.md", "Keep the working copy clean.")
	fixture(t, home, ".claude/rules/review.md", "---\npaths: []\n---\nFix this heading.")
	s.startDiscovery()
	s.press(tea.KeyEnter)
	s.show("Scan configuration files?")
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("CLAUDE.md")
	s.show("Skipped Claude rules (1)")
	s.show("Retry scan")
	s.press(' ')
	s.show("Review selected (1)")
	s.press(tea.KeyPgDown)
	s.press(tea.KeyEnter)
	s.show("Check links, permissions and rule headers")
	s.show(".claude/rules/review.md · empty rule selectors")
	s.press(tea.KeyEsc)
	s.press(tea.KeyUp)
	s.press(' ')
	s.show("Review selected (1)")
	fixture(t, home, ".claude/rules/review.md", "---\npaths: ['**/*.go']\n---\nWrite tests.")
	s.complete(s.press(tea.KeyEnter))
	s.show("review.md")
	s.show("1 selected · 0 hidden")
	s.show("Scan again")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Selected for review · 1")
	s.press(tea.KeyEsc)
	fixture(t, home, ".claude/CLAUDE.md", "Changed after selection.")
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("0 selected · 0 hidden")
	s.press(tea.KeyEsc)
	s.show("1 instruction · 1 rule · 0 skills")
}

func TestScanProvider(t *testing.T) {
	s, home := fresh(t)
	dir := filepath.Join(home, ".claude")
	fixture(t, home, "external/CLAUDE.md", "Private")
	if err := os.Symlink("external", dir); err != nil {
		t.Skip("symlinks unavailable")
	}
	s.startDiscovery()
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Scan failed")
	s.show("› Retry scan")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Claude Code · File scan")
	s.press(tea.KeyPgUp)
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyDown)
	s.show("› Claude Code · File scan")
	s.press(tea.KeyEnter)
	s.show("Scan configuration files?")
	s.complete(s.press('y'))
	s.show("› Retry scan")
	s.press(' ')
	if err := os.Rename(dir, filepath.Join(home, "old-link")); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, ".claude/CLAUDE.md", "Reviewed")
	s.complete(s.press(tea.KeyEnter))
	s.show("CLAUDE.md")
	s.show("0 selected · 0 hidden")
	s.press(tea.KeyEsc)
	s.show("Search all sources")
	if strings.Contains(s.model.View().Content, "Claude Code · File scan") {
		t.Fatal("successful retry did not clear attention")
	}
}
