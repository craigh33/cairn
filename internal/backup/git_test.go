package backup_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/pkg/models"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=fixture",
		"GIT_COMMITTER_NAME=fixture",
		"GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_EMAIL=test@example.org",
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %s, %v", args, stderr.String(), err)
	}
	return strings.TrimSpace(string(out))
}

func remote(t *testing.T, existing bool) backup.Binding {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	dir := t.TempDir()
	repo := filepath.Join(dir, "bare repo")
	git(t, dir, "init", "--bare", "--template=", "-b", "main", repo)
	if existing {
		git(t, dir, "init", "--template=", "-b", "main", ".")
		if err := os.WriteFile(filepath.Join(dir, ".tmux.conf"), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", ".tmux.conf")
		git(t, dir, "commit", "-m", "base")
		git(t, dir, "push", repo, "main")
	}
	return backup.Binding{Remote: repo, Base: "main", Branch: "working", Folder: ".cairn"}
}

func TestBinding(t *testing.T) {
	t.Parallel()
	b := backup.Binding{Base: "main", Branch: "backup", Folder: ".cairn"}
	for _, address := range []string{"https://example.org/a/b", "ssh://git@example.org/a/b", "git@example.org:a/b"} {
		b.Remote = address
		if err := b.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	b.Branch = b.Base
	if b.Validate() == nil {
		t.Fatal("allowed base branch writes")
	}
	b.Branch = "backup"
	for _, address := range []string{"https://user:SECRET@example.org/a/b", "ext::bad", "http://example.org/x/y", "--upload-pack=bad"} {
		b.Remote = address
		if err := b.Validate(); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("unsafe repository")
		}
	}
}

const backupSSH = `#!/bin/sh
case "$*" in
  *git-upload-pack*)
    if test -n "$FIXTURE_REWRITE"; then printf '%s' "$FIXTURE_REWRITE" > "$HOME/.gitconfig"; fi
    echo read >> "$HOME/calls"
    exec git-upload-pack "$FIXTURE_REMOTE" ;;
  *git-receive-pack*) echo write >> "$HOME/calls"; exit 1 ;;
  *" -G "*) exit 0 ;;
  *) exit 1 ;;
esac
`

func TestReviewAddress(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stand-in SSH client")
	}
	b := remote(t, true)
	git(t, b.Remote, "branch", b.Branch, b.Base)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_REMOTE", b.Remote)
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(backupSSH), 0o700); err != nil {
		t.Fatal(err)
	}
	b.Review = true
	b.Remote = "git@example.invalid:fixture/dotfiles.git"
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	config := filepath.Join(home, ".gitconfig")
	const prefix = `[url "git@example.invalid:private/"]
`
	const rewrite = prefix + "pushInsteadOf = git@example.invalid:fixture/\n"
	const fetchRewrite = prefix + "insteadOf = git@example.invalid:fixture/\n"
	for _, tc := range []struct {
		name, rule, afterLookup string
		restore                 string
	}{
		{"insteadOf", fetchRewrite, "", ""},
		{"pushInsteadOf", rewrite, "", ""},
		{"literal push URL", "[remote \"" + b.Remote + "\"]\npushurl = git@example.invalid:private/repo.git\n", "", ""},
		{"before fetch", "", rewrite, ""},
		{"restore", fetchRewrite, "", b.Branch},
		{"literal fetch URL", "[remote \"" + b.Remote + "\"]\nurl = git@example.invalid:private/repo.git\n", "", b.Branch},
		{"restore before fetch", "", fetchRewrite, b.Branch},
		{"base before lookup", fetchRewrite, "", b.Base},
		{"base before fetch", "", fetchRewrite, b.Base},
	} {
		t.Setenv("FIXTURE_REWRITE", tc.afterLookup)
		if err := os.WriteFile(config, []byte(tc.rule), 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		if tc.restore != "" {
			_, _, err = backup.Restore(t.Context(), b, tc.restore)
		} else {
			_, err = backup.Preview(t.Context(), b, files)
		}
		if err == nil || !strings.Contains(err.Error(), "Git URL") || strings.Contains(err.Error(), "private") {
			t.Fatal(tc.name, "expected a redacted error", err)
		}
	}
	calls, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil || string(calls) != "read\nread\nread\n" {
		t.Fatal("expected only the lookups before the rewrites", err)
	}
}

func TestReviewHistory(t *testing.T) {
	t.Parallel()
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	t.Run("missing base", func(t *testing.T) {
		t.Parallel()
		b := remote(t, false)
		b.Review = true
		_, err := backup.Preview(t.Context(), b, files)
		if err == nil || !strings.Contains(err.Error(), "base branch") {
			t.Fatal(err)
		}
	})
	t.Run("base moved", func(t *testing.T) {
		t.Parallel()
		b := remote(t, true)
		b.Review = true
		ctx := t.Context()
		p, err := backup.Preview(ctx, b, files)
		if err != nil {
			t.Fatal(err)
		}
		b.Published, err = backup.Publish(ctx, b, files, p.Approval, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		stale := b
		stale.Published = p.Tips.Base
		if _, err = backup.Preview(ctx, stale, files); err == nil {
			t.Fatal("accepted a competing update on the published branch")
		}
		p, err = backup.Preview(ctx, b, files)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(b.Remote)
		git(t, dir, "commit", "--allow-empty", "-m", "concurrent base edit")
		git(t, dir, "push", b.Remote, "main")
		if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err == nil {
			t.Fatal("accepted stale base")
		}
		if _, err = backup.Preview(ctx, b, files); err == nil {
			t.Fatal("accepted divergent branch")
		}
		restored, tip, err := backup.Restore(ctx, b, b.Branch)
		if err != nil || tip != b.Published || len(restored.Files) != len(files.Files) {
			t.Fatal("could not restore the working branch after a base update", tip, err)
		}
	})
	t.Run("unrelated root", func(t *testing.T) {
		t.Parallel()
		b := remote(t, true)
		b.Review = true
		head := git(t, b.Remote, "commit-tree", "main^{tree}", "-m", "unrelated")
		git(t, b.Remote, "update-ref", "refs/heads/working", head)
		if _, err := backup.Preview(t.Context(), b, files); err == nil {
			t.Fatal("accepted unrelated history with identical files")
		}
	})
}

func TestReadTree(t *testing.T) {
	t.Parallel()
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	for _, tc := range []struct {
		name, path, mode string
		revert           bool
	}{
		{"outside folder", "other/.cairn/cairn.json", "100644", false},
		{"deleted outside folder", ".tmux.conf", "", false},
		{"unowned file", ".cairn/other.md", "100644", false},
		{"deleted unowned file", ".cairn/draft.md", "", false},
		{"linked manifest", ".cairn/cairn.json", "120000", false},
		{"reverted edit", ".tmux.conf", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := remote(t, true)
			b.Review = true
			dir := filepath.Dir(b.Remote)
			id := git(t, dir, "rev-parse", "main:.tmux.conf")
			git(t, dir, "update-index", "--add", "--cacheinfo", "100644,"+id+",.cairn/draft.md")
			git(t, dir, "commit", "-m", "existing draft")
			git(t, dir, "push", b.Remote, "main")
			if tc.mode == "" {
				git(t, dir, "rm", "--cached", tc.path)
			} else {
				git(t, dir, "update-index", "--add", "--cacheinfo", tc.mode+","+id+","+tc.path)
			}
			git(t, dir, "commit", "-m", "other changes")
			if tc.revert {
				git(t, dir, "read-tree", "main^")
				git(t, dir, "commit", "-m", "revert other changes")
			}
			git(t, dir, "push", b.Remote, "HEAD:refs/heads/working")
			if _, err := backup.Preview(t.Context(), b, files); err == nil {
				t.Fatal("accepted an unsafe review branch")
			}
		})
	}
}

func TestOwnedFiles(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	dir := filepath.Dir(b.Remote)
	manifest := models.File{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}
	name := filepath.Join(dir, b.Folder, "projects", "garden", "preferences.toml")
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, b.Folder, manifest.Path), manifest.Data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("unrelated = true"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", b.Folder)
	git(t, dir, "commit", "-m", "unrelated project file")
	git(t, dir, "push", b.Remote, "HEAD:refs/heads/working")
	if _, err := backup.Preview(t.Context(), b, backup.Inventory{Files: []models.File{manifest}}); err == nil {
		t.Fatal("offered to delete an unrelated project file")
	}
}

func TestReviewFiles(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"added", "removed"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			b := remote(t, true)
			b.Review = true
			dir := filepath.Dir(b.Remote)
			if err := os.Mkdir(filepath.Join(dir, b.Folder), 0o700); err != nil {
				t.Fatal(err)
			}
			manifest := models.File{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}
			settings := models.File{Path: "settings.toml", Data: []byte("source = '/home/fixture/private'\n")}
			for _, file := range []models.File{manifest, settings} {
				if err := os.WriteFile(filepath.Join(dir, b.Folder, file.Path), file.Data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			git(t, dir, "add", b.Folder)
			git(t, dir, "commit", "-m", "private settings")
			if change == "removed" {
				git(t, dir, "push", b.Remote, "main")
				git(t, dir, "rm", ".cairn/settings.toml")
				git(t, dir, "commit", "-m", "remove settings")
			}
			git(t, dir, "push", b.Remote, "HEAD:refs/heads/working")
			files := backup.Inventory{Files: []models.File{manifest}}
			_, err := backup.Preview(t.Context(), b, files)
			if err == nil || !strings.Contains(err.Error(), "sensitive") {
				t.Fatal("included private settings", err)
			}
		})
	}
}
