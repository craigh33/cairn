package tui_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/service"
)

// Branch checks use a one-second deadline. Keep real Git process latency out
// of handoff and discussion assertions without changing command execution.
func (s session) completeGit(cmd tea.Cmd) {
	s.t.Helper()
	synctest.Test(s.t, func(t *testing.T) {
		session{t, s.model}.complete(cmd)
	})
}

func TestReviewHandoff(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	repo := filepath.Join(home, "garden")
	if err = os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	for _, args := range [][]string{
		{"init", "--template=", "--initial-branch=feature/docs", "--quiet"},
		{"-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "--quiet", "-m", "Initial"},
	} {
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Env = []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
	}
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 98, Height: 30})
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.show("› Settings")
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Branch handoff")
	s.complete(s.press(tea.KeyEnter))
	s.show("feature/docs")
	s.show("› Write a handoff")
	s.press('?')
	s.show("Next step")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	for _, field := range []struct{ name, value string }{
		{"Last decision", "Keep the index"},
		{"Remaining work", "Check links"},
		{"Next step", "Review the examples"},
	} {
		s.show("› " + field.name)
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: field.value})
		s.press(tea.KeyEnter)
	}
	s.show("› Review and save")
	s.press(tea.KeyEnter)
	s.show("feature/docs")
	s.show("Keep the index")
	s.show("Check links")
	s.show("Review the examples")
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	s.show("› Review and save")
	s.press(tea.KeyEnter)
	fixture(t, repo, "docs.md", "During the draft")
	s.completeGit(s.press('y'))
	s.show("working tree changed")
	s.press(tea.KeyDown)
	s.show("› Refresh branch")
	fixture(t, repo, "large", "")
	large := filepath.Join(repo, "large")
	if err = os.Truncate(large, (16<<20)+1); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Draft kept")
	s.show("worktree comparison unavailable")
	s.show("› Refresh branch")
	s.show("Review the examples")
	if err = os.Remove(large); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"other", "feature/docs"} {
		args := []string{"checkout", "--quiet", branch}
		if branch == "other" {
			args = []string{"checkout", "--quiet", "-b", branch}
		}
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Env = []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
		s.complete(s.press(tea.KeyEnter))
		if branch == "other" {
			s.show("Return to the original checkout")
			s.show("› Refresh branch")
		}
	}
	s.show("› Review and save")
	s.press(tea.KeyEnter)
	s.show("› Cancel")
	s.show("Keep the index")
	s.show("Check links")
	s.show("Review the examples")
	s.press(tea.KeyRight)
	s.completeGit(s.press(tea.KeyEnter))
	s.show("Branch handoff saved")
	if strings.Contains(s.model.View().Content, "Keep the index") {
		t.Fatal("handoff text on Overview")
	}
	fixture(t, repo, "docs.md", "Local change")
	s.press(tea.KeyEnter)
	s.show("Discussions")
	s.press(tea.KeyPgDown)
	s.show("› Branch handoff")
	s.complete(s.press(tea.KeyEnter))
	s.show("Stale")
	s.show("› View handoff")
	s.complete(s.press(tea.KeyEnter))
	s.show("Saved commit")
	s.show("Review the examples")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("› Replace handoff")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "Discard this change"})
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Discard this change")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Replace handoff")
	s.press(tea.KeyDown)
	s.show("› Clear handoff")
	s.press(tea.KeyEnter)
	s.show("Clear branch handoff?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyUp)
	s.press(tea.KeyUp)
	s.complete(s.press(tea.KeyEnter))
	s.show("Review the examples")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.completeGit(s.press('y'))
	s.show("Branch handoff cleared")
}

func TestInspectHandoff(t *testing.T) {
	s, _, _ := syncedSwitch(t)
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "recall", "*.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("expected one approved checkout", err)
	}
	key, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	h := service.Handoff{Revision: 1, Text: "Check the old draft"}
	if err = importStore(t).SaveHandoff(t.Context(), string(key), h); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("› Review earlier handoff")
	if strings.Contains(s.model.View().Content, h.Text) || strings.Contains(s.model.View().Content, "Write a handoff") {
		t.Fatal("legacy summary was shown or assigned automatically")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("no confirmed branch")
	s.show(h.Text)
	s.press(tea.KeyEsc)
	s.show("› Review earlier handoff")
	s.press(tea.KeyDown)
	s.show("› Clear earlier handoff")
	s.complete(s.press(tea.KeyEnter))
	s.show("Keep all branch handoffs")
	s.show(h.Text)
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.show(h.Text)
	s.complete(s.press('y'))
	s.show("Earlier handoff cleared")
	if current, readErr := importStore(t).Handoff(t.Context(), string(key)); readErr != nil ||
		current.Text != "" || current.Revision != 2 {
		t.Fatal(current, readErr)
	}
}

func TestDismissReminder(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	repo := filepath.Join(home, "garden")
	for _, args := range [][]string{
		{"init", "--template=", "--quiet", repo},
		{"-C", repo, "-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Initial"},
	} {
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Env = []string{"HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
	}
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	event, err := json.Marshal(map[string]string{"cwd": here, "hook_event_name": "SessionEnd"})
	if err != nil {
		t.Fatal(err)
	}
	var output, diag bytes.Buffer
	args := []string{"handoff", "reminders", "codex", "on"}
	cmd := cli.Command("test", &output, &diag, nil, nil)
	cmd.SetArgs(args)
	if err = cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	_, code, ok := strings.Cut(output.String(), "Repeat with --approve ")
	if !ok {
		t.Fatal(output.String())
	}
	cmd = cli.Command("test", &output, &diag, nil, nil)
	cmd.SetArgs(append(args, "--approve", strings.TrimSpace(code)))
	if err = cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	// Slow Git processes must not consume the best-effort hook's deadline during setup.
	synctest.Test(t, func(t *testing.T) {
		hook := cli.Command("test", &output, &diag, nil, nil)
		hook.SetArgs([]string{"agent", "session-end", "codex"})
		hook.SetIn(bytes.NewReader(event))
		if err := hook.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err, diag.String())
		}
	})
	s.complete(s.model.Init())
	s.show("NEEDS ATTENTION")
	s.show("Review wrap-up reminder")
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.show("› Branch handoff")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Write a handoff")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "Check the release"})
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, "handoff-reminder.lock")
	if err != nil {
		t.Fatal(err)
	}
	s.completeGit(s.press('y'))
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	s.show("Branch handoff saved")
	s.show("Dismiss reminder")
	s.show("Review wrap-up reminder")
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("› View handoff")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Dismiss reminder")
	s.press(tea.KeyEnter)
	s.show("Keep the saved handoff")
	s.press(tea.KeyEsc)
	s.show("› Dismiss reminder")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Wrap-up reminder dismissed")
	if strings.Contains(s.model.View().Content, "Review wrap-up reminder") {
		t.Fatal("reminder still visible")
	}
}
