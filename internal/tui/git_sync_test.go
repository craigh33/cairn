package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func TestOpenGitSync(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	cmd := exec.CommandContext(t.Context(), "git", "init", "--bare", "--template=", "-b", "main", remote)
	cmd.Dir = home
	cmd.Env = []string{
		"PATH=" + filepath.Dir(git),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.model.Init())
	s.press('b')
	s.show("d   Two-way Git sync")
	s.press('d')
	s.show("Two-way Git sync · Off")
	for _, approve := range []bool{false, true} {
		s.press(tea.KeyEnter)
		s.show("Git repository")
		for _, r := range remote {
			s.press(r)
		}
		s.press(tea.KeyEnter)
		s.show("Base branch")
		s.press(tea.KeyEnter)
		s.show("Sync branch")
		s.press(tea.KeyEnter)
		s.show("Library folder")
		s.complete(s.press(tea.KeyEnter))
		s.show("Enable two-way Git sync?")
		s.show("Repository readers")
		if !approve {
			s.press(tea.KeyEsc)
			if _, err := os.Stat(filepath.Join(remote, "refs/heads/cairn")); !os.IsNotExist(err) {
				t.Fatal("cancel published changes", err)
			}
			s.show("Two-way Git sync · Off")
			continue
		}
		s.complete(s.press('y'))
	}
	s.show("Two-way Git sync · On")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No conflicting edits")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Sync now?")
	s.complete(s.press('y'))
	s.show("Two-way Git sync · On")
	if err := os.Rename(remote, remote+".offline"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("Pause Git sync?")
	s.complete(s.press('y'))
	s.show("Two-way Git sync · Paused")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Disconnect Git sync?")
	s.complete(s.press('y'))
	s.show("Two-way Git sync · Off")
	s.press(tea.KeyEsc)
	s.show("Preview Git backup")
	s.press(tea.KeyEsc)
	s.show("Overview")
}

func TestOpenGitSyncInvalidSettings(t *testing.T) {
	s, home := fresh(t)
	const file = ".local/state/cairn/git-sync.json"
	fixture(t, home, file, "{")
	s.complete(s.model.Init())
	s.press('b')
	s.press('d')
	s.show("invalid Git sync settings")
	s.show("› Disconnect Git sync")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Disconnect Git sync?")
	s.press(tea.KeyEsc)
	if raw, err := os.ReadFile(filepath.Join(home, file)); err != nil || string(raw) != "{" {
		t.Fatal("cancel changed settings", err)
	}
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Two-way Git sync · Off")
	s.show("Connect a repository")
}

func TestGitConflicts(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	author := t.TempDir()
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	const manifest = `{"version":1,"entries":[{"id":"local","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/choice.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	fixture(t, home, ".cairn/cairn.json", manifest)
	fixture(t, home, ".cairn/personal/notes/choice.md", "Local choice")
	fixture(t, author, ".cairn/cairn.json", strings.Replace(manifest, "local", "remote", 1))
	fixture(t, author, ".cairn/personal/notes/choice.md", "Remote choice")
	fixture(t, author, ".cairn/settings.toml", "version=1\nproviders=['claude']\n")
	for _, args := range [][]string{
		{"init", "--template=", "-b", "cairn"},
		{"add", ".cairn"},
		{"-c", "user.name=Example", "-c", "user.email=fixture@example.org", "commit", "-m", "First library"},
		{"clone", "--bare", "--template=", ".", remote},
	} {
		cmd := exec.CommandContext(
			t.Context(),
			"git",
			append([]string{"-c", "core.hooksPath=" + os.DevNull}, args...)...)
		cmd.Dir = author
		cmd.Env = []string{
			"PATH=" + filepath.Dir(git),
			"HOME=" + home,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=" + os.DevNull,
		}
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	s.complete(s.model.Init())
	s.press('b')
	s.press('d')
	s.press(tea.KeyEnter)
	for _, r := range remote {
		s.press(r)
	}
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.show("Keep both pending")
	s.complete(s.press('y'))
	s.show("3 pending")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Select a conflict")
	s.press(tea.KeyEnter)
	s.show("Path conflict")
	s.show("View differences")
	if strings.Contains(s.model.View().Content, "Keep local version") {
		t.Fatal("offered to overwrite a different entry")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Local and remote · settings")
	s.show("codex")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyPgDown)
	s.show("keep remote")
	s.press(tea.KeyEsc)
	s.show("Keep remote version")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("2 pending")
	settings, err := config.ReadSettings("")
	if err != nil || !slices.Equal(settings.Portable.Providers, []string{"claude"}) {
		t.Fatal(settings.Portable.Providers, err)
	}
}
