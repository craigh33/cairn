package tui_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func TestOpenProjectRepair(t *testing.T) {
	s, home, repo := syncedSwitch(t)
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("› Local")
	hook := filepath.Join(repo, ".codex/hooks.json")
	before, err := os.ReadFile(hook)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, "other/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "other"))
	s.complete(s.model.Init())
	s.show("› Local")
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.show("NEEDS ATTENTION")
	s.show("› Project connections")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("› Project connections")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Review Codex repair")
	s.show("Esc Later")
	s.complete(s.press(tea.KeyEnter))
	s.show("Repair Codex?")
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.show("Overview")
	if _, err = os.Stat(hook); !os.IsNotExist(err) {
		t.Fatal("preview or cancellation restored the hook")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 94, Height: 38})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show(".codex/hooks.json")
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("Files repaired")
	s.show("/hooks")
	after, err := os.ReadFile(hook)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("repair did not restore the approved hook", err)
	}
	s.complete(s.model.Init())
	s.show("› Local")
	if strings.Contains(s.model.View().Content, "Project connections") {
		t.Fatal("a clean return still prompted for repair")
	}
}

func TestPreviewRepair(t *testing.T) {
	s, _, repo := syncedSwitch(t)
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	const file = ".agents/skills/cairn/SKILL.md"
	if err := os.Remove(filepath.Join(repo, file)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.complete(s.press(tea.KeyEnter))
	s.show("Review Codex repair")
	if strings.Contains(s.model.View().Content, "Review Antigravity") {
		t.Fatal("shared skill path prompted for an unconfigured agent")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Repair Codex?")
	s.show(file)
	const custom = "Keep this custom skill"
	fixture(t, repo, file, custom)
	s.complete(s.press('y'))
	s.show("Check project connections")
	if s.press('y') != nil {
		t.Fatal("an outdated review was still active")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("› Check again")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Check project files")
	if strings.Contains(s.model.View().Content, custom) {
		t.Fatal("preview exposed custom content")
	}
	if got, err := os.ReadFile(filepath.Join(repo, file)); err != nil || string(got) != custom {
		t.Fatal("custom skill changed", err)
	}
	if err := os.Remove(filepath.Join(repo, file)); err != nil {
		t.Fatal(err)
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Skill repaired")
	if strings.Contains(s.model.View().Content, "/hooks") {
		t.Fatal("asked to trust a disabled hook")
	}
	if _, err := os.Stat(filepath.Join(repo, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("memory-only repair installed a hook")
	}
}

func TestReviewConnection(t *testing.T) {
	s, home, repo := syncedSwitch(t)
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	const file = ".codex/hooks.json"
	fixture(t, repo, file, "custom")
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude']\n")
	s.complete(s.model.Init())
	s.show("› Local")
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyPgDown)
	s.show("› Disconnect checkout")
	s.press(tea.KeyEnter)
	s.show("Disconnect checkout?")
	s.show("all agents in garden")
	s.press(tea.KeyEsc)
	s.show("› Disconnect checkout")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Checkout disconnected")
	s.complete(s.model.Init())
	s.show("› Local")
	if got, err := os.ReadFile(filepath.Join(repo, file)); err != nil || string(got) != "custom" {
		t.Fatal("disconnect changed the hook", err)
	}
	s.complete(s.press('w'))
	s.show("memory access off")
}

func TestRepairRows(t *testing.T) {
	s, home, _ := syncedSwitch(t)
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "replacement.sqlite"))
	s.complete(s.model.Init())
	s.show("› Project connections")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Switch agent")
	if strings.Contains(s.model.View().Content, "Review Codex repair") {
		t.Fatal("offered to repair an invalid approval")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("memory access off")
	s.press(tea.KeyEsc)
	s.show("› Switch agent")
	s.press(tea.KeyEsc)
	s.show("Overview")
}

func TestProjectConnections(t *testing.T) {
	s, home, repo := syncedSwitch(t)
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, "second/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "second"))
	s.complete(s.model.Init())
	s.show("› Local")
	s.complete(s.press('w'))
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	before, err := config.ReadSettings("")
	if err != nil || before.Machine.Project == "garden" {
		t.Fatal("missing second project", err)
	}

	t.Chdir(repo)
	s.complete(s.model.Init())
	s.show("› Project connections")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Switch agent")
	s.show("Review access before returning to garden")
	s.complete(s.press(tea.KeyEnter))
	s.show("Project · garden")
	s.show("memory access off")
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Use with Codex?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Switch agent")
	after, err := config.ReadSettings("")
	if err != nil || after.Machine.Project != before.Machine.Project ||
		after.Machine.Repository != before.Machine.Repository {
		t.Fatal("returning to the first checkout silently transferred approval", err)
	}
}
