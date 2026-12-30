package cli_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitSyncCommand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Private decision"))[0]
	stale := reviewedSource(t, "repo", "sync", "enable", remote, "--branch", "library", "--path", "notes/.cairn")
	runProject(t, 0, "memory", "push", id)
	runProject(t, 1, stale...)
	preview := runProject(t, 0, "repo", "sync", "enable", remote, "--branch", "library", "--path", "notes/.cairn")
	if !strings.Contains(preview, "entry/"+id) || strings.Contains(preview, "Private decision") ||
		strings.Contains(preview, remote) {
		t.Fatal(preview)
	}
	if refs := sourceGit(t, remote, "branch", "--list"); refs != "" {
		t.Fatal("preview wrote to the remote")
	}
	runProject(t, 0, "memory", "add", "Must stay private")
	approvedSource(t, "repo", "sync", "enable", remote, "--branch", "library", "--path", "notes/.cairn")
	files := sourceGit(t, remote, "ls-tree", "-r", "--name-only", "library")
	if strings.Count(files, ".md") != 1 || !strings.Contains(files, "notes/.cairn/personal/notes/"+id+".md") ||
		strings.Contains(files, ".sqlite") ||
		strings.Contains(files, "git-sync") {
		t.Fatal(files)
	}
	runProject(t, 1, "repo", "sync", "enable", remote)
	runProject(t, 1, "repo", "sync", "review", "--diff", "entry/absent")
	runProject(t, 0, "repo", "set", remote, "--branch", "archive", "--base", "library")
	runProject(t, 0, "repo", "push", "--dry-run")
	stale = reviewedSource(t, "repo", "sync", "review")
	runProject(t, 0, "repo", "sync", "pause")
	runProject(t, 1, stale...)
	approvedSource(t, "repo", "sync", "review")
	if status := runProject(t, 0, "repo", "sync", "status"); !strings.Contains(status, "enabled") {
		t.Fatal(status)
	}
	runProject(t, 0, "repo", "sync", "disconnect")
	runProject(t, 0, "repo", "push", "--dry-run")
}

func TestManageGitSync(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "memory", "add", "Portable")
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	t.Setenv("PATH", "")
	write(t, home, ".cairn/settings.toml", "[invalid")
	runProject(t, 1, "repo", "sync", "run")
	for _, action := range []string{"status", "pause", "disconnect"} {
		out := execute(t, unavailable, 0, "repo", "sync", action)
		if !strings.Contains(
			out,
			map[string]string{"status": "enabled", "pause": "paused", "disconnect": "disconnected"}[action],
		) {
			t.Fatal(out)
		}
	}
	write(t, home, ".cairn/settings.toml", "version=1\n")
	if !strings.Contains(runProject(t, 0, "repo", "sync", "status"), "disconnected") {
		t.Fatal("connection revived")
	}
}
