package backup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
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
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s, %v", args, out, err)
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
