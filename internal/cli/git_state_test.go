package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestGitSyncStatus(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	tip := sourceGit(t, remote, "rev-parse", "cairn")
	state := filepath.Join(prefs.PrivateDir, "git-sync.json")
	manifest := filepath.Join(prefs.Config.Root, "cairn.json")
	before, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.Stat(manifest)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "run")
	after, err := os.Stat(state)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("clean sync rewrote private agreement", err)
	}
	current, err := os.Stat(manifest)
	if err != nil || !os.SameFile(files, current) || sourceGit(t, remote, "rev-parse", "cairn") != tip {
		t.Fatal("clean sync wrote files or created a commit", err)
	}
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "replacement.sqlite"))
	runProject(t, 1, "repo", "sync", "run")
	t.Setenv("CAIRN_DATABASE", "")
	if err = os.Rename(remote, remote+".offline"); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 1, "repo", "sync", "run")
	if refs := sourceGit(t, remote, "branch", "--list"); refs != "" {
		t.Fatal("published to a replacement repository")
	}
	if err = os.Rename(remote, remote+".replacement"); err != nil {
		t.Fatal(err)
	}
	execute(t, unavailable, 0, "repo", "sync", "pause")
	if s, issue := cli.GitSyncStatus(prefs); issue != nil || !s.Paused || !s.Enabled {
		t.Fatal("pause required a connection", issue)
	}
	execute(t, unavailable, 0, "repo", "sync", "disconnect")
	if s, issue := cli.GitSyncStatus(prefs); issue != nil || s.Enabled || s.Binding.Remote != "" {
		t.Fatal("disconnect required a connection", issue)
	}
}

func TestGitStateReconcile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	for _, name := range []string{"existing branch", "changed branch"} {
		t.Run(name, func(t *testing.T) {
			home := privateHome(t)
			t.Chdir(home)
			repo := t.TempDir()
			remote := filepath.Join(t.TempDir(), "dotfiles.git")
			sourceGit(t, repo, "init", "--template=", "-b", "cairn")
			write(t, repo, ".tmux.conf", "keep")
			sourceGit(t, repo, "add", ".tmux.conf")
			sourceGit(t, repo, "commit", "-m", "dotfiles")
			sourceGit(t, repo, "clone", "--bare", repo, remote)
			runProject(t, 0, "sync")
			args := reviewedSource(t, "repo", "sync", "enable", remote)
			lock := noteFile(t, remote, "refs/heads/cairn.lock", "busy")
			runProject(t, 1, args...)
			if err := os.Remove(lock); err != nil {
				t.Fatal(err)
			}
			if name == "changed branch" {
				sourceGit(t, repo, "commit", "--allow-empty", "-m", "other changes")
				sourceGit(t, repo, "push", remote, "cairn")
				runProject(t, 1, "repo", "sync", "run")
				approvedSource(t, "repo", "sync", "review")
			} else {
				runProject(t, 0, "repo", "sync", "run")
			}
			tip := sourceGit(t, remote, "rev-parse", "cairn")
			before := sourceGit(t, repo, "rev-parse", "HEAD")
			if sourceGit(t, remote, "rev-parse", "cairn^") != before ||
				sourceGit(t, remote, "show", "cairn:.tmux.conf") != "keep" {
				t.Fatal("retry changed unrelated history")
			}
			sourceGit(t, remote, "show", "cairn:.cairn/cairn.json")
			sourceGit(t, remote, "update-ref", "refs/heads/cairn", before, tip)
			runProject(t, 1, "repo", "sync", "run")
		})
	}
}

func TestRunGitSync(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "memory", "add", "Synthetic notes")
	runProject(t, 0, "sync", "--to", "local", "--apply")
	args := reviewedSource(t, "repo", "sync", "enable", remote)
	lock := noteFile(t, remote, "refs/heads/cairn.lock", "busy")
	runProject(t, 1, args...)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if state, issue := cli.GitSyncStatus(prefs); issue != nil || !state.Retry {
		t.Fatal("rejected push not resumable", issue)
	}
	file := filepath.Join(prefs.PrivateDir, "git-sync.json")
	pending, err := os.ReadFile(file)
	if err != nil || bytes.Contains(pending, []byte("Synthetic notes")) {
		t.Fatal("invalid retry state", err)
	}
	if err = os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "pause")
	runProject(t, 0, "sync")
	runProject(t, 0, "repo", "sync", "run")
	if s, issue := cli.GitSyncStatus(
		prefs,
	); issue != nil || !s.Paused || !s.Retry ||
		sourceGit(t, remote, "branch", "--list") != "" {
		t.Fatal("a retry resumed a paused connection", issue)
	}
	approvedSource(t, "repo", "sync", "review")
	tip := sourceGit(t, remote, "rev-parse", "cairn")
	if got := sourceGit(
		t,
		remote,
		"ls-tree",
		"-r",
		"--name-only",
		tip,
	); !strings.Contains(got, "settings.toml") ||
		!strings.Contains(got, ".md") {
		t.Fatal("reviewed files missing after retry", got)
	}
	var record struct {
		Journal struct {
			Commit string `json:"commit"`
		} `json:"journal"`
	}
	if json.Unmarshal(pending, &record) != nil || record.Journal.Commit == "" {
		t.Fatal("missing expected commit")
	}
	// Restart after a successful publication but before its local acknowledgement.
	pending = bytes.Replace(pending, []byte(record.Journal.Commit), []byte(tip), 1)
	if err = os.WriteFile(file, pending, 0o600); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "run")
	state, err := cli.GitSyncStatus(prefs)
	if err != nil || state.Retry || len(state.Pending) > 0 || sourceGit(t, remote, "rev-parse", "cairn") != tip {
		t.Fatal("duplicated unacknowledged commit", err)
	}
	sourceGit(t, remote, "update-ref", "-d", "refs/heads/cairn", tip)
	runProject(t, 1, "repo", "sync", "run")
	if refs := sourceGit(t, remote, "branch", "--list"); refs != "" {
		t.Fatal("silently recreated a deleted branch")
	}
}
