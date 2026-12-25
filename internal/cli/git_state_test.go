package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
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

func TestGitReceipt(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "First"))[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Second")
	lock := noteFile(t, remote, "refs/heads/cairn.lock", "busy")
	runProject(t, 0, "sync")
	state := filepath.Join(prefs.PrivateDir, "git-sync.json")
	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var pending map[string]any
	if err = json.Unmarshal(raw, &pending); err != nil || pending["journal"] == nil {
		t.Fatal("missing publication journal", err)
	}
	if err = os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "run")
	journal, ok := pending["journal"].(map[string]any)
	if !ok {
		t.Fatal("invalid publication journal")
	}
	journal["commit"] = sourceGit(t, remote, "rev-parse", "cairn")
	other := privateHome(t)
	t.Chdir(other)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "sync", "--to", "local", "--apply")
	runProject(t, 0, "memory", "update", "--revision", "2", id, "Third")
	runProject(t, 0, "sync")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(home)
	raw, err = json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	write(t, prefs.PrivateDir, "git-sync.json", string(raw))
	runProject(t, 0, "repo", "sync", "run")
	if n := privateVersion(t, id); n.Content != "Third" {
		t.Fatal("held a later remote edit after successful publication", n.Content)
	}
}

func TestGitReceiptRemovals(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync", "--to", "local", "--apply")
	const manifest = `{"version":1,"entries":[{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":2,"updated":"2026-12-12T00:00:00Z"}]}`
	const skill = "---\nname: cedar\ndescription: Cedar guide\n---\nUpdated guide"
	write(t, home, ".cairn/cairn.json", manifest)
	write(t, home, ".cairn/personal/skills/cedar/SKILL.md", skill)
	approvedSource(t, "repo", "sync", "enable", remote)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	installed, err := backup.Build(t.Context(), prefs, backup.Selection{All: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(prefs.PrivateDir, "git-sync.json")
	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	const name = "personal/retired.md"
	const asset = "personal/skills/cedar/assets/example.txt"
	hash := sha256.Sum256([]byte("retired"))
	var pending map[string]json.RawMessage
	if err = json.Unmarshal(raw, &pending); err != nil {
		t.Fatal(err)
	}
	pending["journal"] = fmt.Appendf(nil, `{"local":%q,"agreement":%s,"removals":{"%s":"%x","%s":"%x"}}`,
		installed.Digest(), pending["agreement"], name, hash, asset, sha256.Sum256([]byte("old example")))
	raw, err = json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	write(t, prefs.PrivateDir, "git-sync.json", string(raw))
	path := noteFile(t, prefs.Config.Root, name, "edited")
	leftover := noteFile(t, prefs.Config.Root, asset, "old example")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Unrelated note"))[0]
	if _, err = cli.RunGitSync(t.Context(), prefs, testStore); err == nil ||
		!strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "move") {
		t.Fatal("missing cleanup instructions", err)
	}
	checkFile(t, path, "edited")
	write(t, prefs.Config.Root, name, "retired")
	runProject(t, 0, "repo", "sync", "run")
	for _, file := range []string{path, leftover} {
		if _, err = os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("file survived cleanup", file, err)
		}
	}
	checkFile(t, filepath.Join(prefs.Config.Root, "personal/skills/cedar/SKILL.md"), skill)
	if got := sourceGit(t, remote, "show", "cairn:.cairn/personal/notes/"+id+".md"); got != "Unrelated note" {
		t.Fatal("lost independent edit", got)
	}
	if status, issue := cli.GitSyncStatus(prefs); issue != nil || status.Retry || len(status.Pending) != 0 {
		t.Fatal("cleanup still pending", status, issue)
	}
}

func TestGitReceiptSettings(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync")
	const settings = "version = 1\ntheme = 'ocean'\n"
	write(t, home, ".cairn/settings.toml", settings)
	approvedSource(t, "repo", "sync", "enable", remote)
	clone := t.TempDir()
	sourceGit(t, home, "clone", "--branch", "cairn", remote, clone)
	sourceGit(t, clone, "rm", ".cairn/settings.toml")
	sourceGit(t, clone, "commit", "-m", "remove preferences")
	sourceGit(t, clone, "push", "origin", "cairn")

	file := filepath.Join(home, ".cairn", "settings.toml")
	review := []string{"repo", "sync", "review", "--remote", "settings"}
	stale := reviewedSource(t, review...)
	write(t, home, ".cairn/settings.toml", settings+"# changed after preview\n")
	runProject(t, 1, stale...)
	checkFile(t, file, settings+"# changed after preview\n")

	for _, edit := range []string{settings + "# local comment\n", "version=1\ntheme='heather'\n", ""} {
		args := reviewedSource(t, review...)
		lock := noteFile(t, home, ".cairn/.cairn-preferences.lock", "busy")
		runProject(t, 1, args...)
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		if edit == "" {
			got := runProject(t, 0, "repo", "sync", "run", "--json")
			if _, err := os.Stat(file); !os.IsNotExist(err) || strings.Contains(got, "settings") {
				t.Fatal("did not finish reviewed preference deletion", err, got)
			}
			continue
		}
		write(t, home, ".cairn/settings.toml", edit)
		for range 2 {
			got := runProject(t, 0, "repo", "sync", "run", "--json")
			checkFile(t, file, edit)
			if !strings.Contains(got, "settings") {
				t.Fatal("lost local preference change", got)
			}
		}
	}
}
