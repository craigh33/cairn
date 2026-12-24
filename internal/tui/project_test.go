package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

func TestOpenProjectBinding(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	if strings.Contains(s.model.View().Content, "Project recognition") {
		t.Fatal("offered project recognition outside a checkout")
	}
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 16})
	s.press(tea.KeyPgDown)
	s.show("› Library health")
	s.press(tea.KeyDown)
	s.show("› Project recognition")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.press(tea.KeyEnter))
	s.show("Git remotes unavailable")
	s.show("› Enter project name")
	s.model.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "garden"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Project · garden")
	s.show("No new agent access")
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	s.show("› Enter project name")
	if state, err := cli.PrepareProjectBinding(t.Context(), "status", ""); err != nil || state.Bound {
		t.Fatal("cancelled choice was saved", err)
	}
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Skip suggestions")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("suggestions skipped")
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("› Undo project choice")
	s.complete(s.press(tea.KeyEnter))
	s.show("Forget this choice")
	s.complete(s.press('y'))
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.show("› Keep separate")
	s.complete(s.press(tea.KeyEnter))
	s.show("Use a separate project")
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("Project saved")
	if setup, err := cli.InspectProject(t.Context()); err != nil || setup.Access {
		t.Fatal("separate project inherited access", err)
	}
}

func TestReviewProject(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	repo := filepath.Join(home, "garden")
	if err = exec.CommandContext(t.Context(), git, "init", "--template=", "--quiet", repo).Run(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No Git remote configured")
	s.press(tea.KeyEsc)
	fixture(t, repo, ".git/config", "[remote \"origin\"]\nurl = https://example.invalid/team/garden.git\n")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "garden"})
	s.complete(s.press(tea.KeyEnter))
	s.show("remote fingerprint")
	s.complete(s.press('y'))
	s.show("Project saved")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes yet · garden")
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Plant native flowers"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory saved")
	s.show("garden")
	s.press(tea.KeyEsc)
	moved := filepath.Join(home, "moved")
	t.Chdir(home)
	if err = os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	t.Chdir(moved)
	const origin = "[remote \"origin\"]\nurl = git@example.invalid:team/garden\n"
	fixture(t, moved, ".git/config", origin)
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("› Use garden")
	s.show("Suggested by Git remote")
	s.complete(s.press(tea.KeyEnter))
	s.show("full repository path match")
	fixture(t, moved, ".git/config", origin+"[remote \"other\"]\nurl = https://example.invalid/fork/garden\n")
	s.complete(s.press('y'))
	s.show("project or checkout changed")
	s.press(tea.KeyEsc)
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Multiple Git remotes")
	s.show("› Enter project name")
	s.press(tea.KeyPgDown)
	s.show("› Use garden")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Cancel")
	if strings.Contains(s.model.View().Content, "example.invalid") {
		t.Fatal("disclosed a remote")
	}
	s.complete(s.press('y'))
	if setup, readErr := cli.InspectProject(t.Context()); readErr != nil || setup.Project != "garden" || setup.Access {
		t.Fatal("manual association changed access", readErr)
	}
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Confirmed on this checkout")
	s.show("› Switch agent")
	s.complete(s.press(tea.KeyEnter))
	s.show("Project · garden")
	s.press(tea.KeyEsc)
	s.show("› Switch agent")
}
