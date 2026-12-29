package gittransport_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/gittransport"
)

func TestCurrentHead(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	ctx := t.Context()
	commit := git(t, dir, "rev-parse", "HEAD")
	git(t, dir, "tag", "main")
	got, err := gittransport.CurrentHead(ctx, dir)
	if err != nil || got.Ref != "refs/heads/main" || got.Commit != commit {
		t.Fatal(got, err)
	}
	git(t, dir, "checkout", "--detach", commit)
	if _, err = gittransport.CurrentHead(ctx, dir); !errors.Is(err, gittransport.ErrNoBranch) {
		t.Fatal("accepted detached HEAD")
	}
	git(t, dir, "symbolic-ref", "refs/heads/alias", "refs/heads/main")
	git(t, dir, "symbolic-ref", "HEAD", "refs/heads/alias")
	if _, err = gittransport.CurrentHead(ctx, dir); !errors.Is(err, gittransport.ErrNoBranch) {
		t.Fatal("followed a branch alias")
	}
	git(t, dir, "symbolic-ref", "HEAD", "refs/heads/missing")
	if _, err = gittransport.CurrentHead(ctx, dir); !errors.Is(err, gittransport.ErrNoBranch) {
		t.Fatal("accepted missing branch")
	}
}

func TestCurrentHeadSwitch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX Git stub")
	}
	dir := checkout(t)
	git(t, dir, "branch", "other")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", realGit)
	bin := t.TempDir()
	const script = `#!/bin/sh
case "$*" in
  *for-each-ref*) "$REAL_GIT" symbolic-ref HEAD refs/heads/other || exit 1 ;;
esac
exec "$REAL_GIT" "$@"
`
	if err = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if _, err = gittransport.CurrentHead(t.Context(), dir); !errors.Is(err, gittransport.ErrNoBranch) {
		t.Fatal("accepted a branch that is no longer checked out", err)
	}
}

func TestBranchBirth(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := checkout(t)
	git(t, dir, "checkout", "-b", "feature/docs")
	head, err := gittransport.CurrentHead(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	birth := head.Birth
	if birth == "" {
		t.Skip("no branch log creation time available")
	}
	git(t, dir, "checkout", "main")
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, dir, "worktree", "add", linked, "feature/docs")
	if other, err := gittransport.CurrentHead(ctx, linked); err != nil || other != head {
		t.Fatal("linked worktree lost the common branch log")
	}
	git(t, dir, "worktree", "remove", linked)
	git(t, dir, "checkout", "feature/docs")
	git(t, dir, "commit", "--allow-empty", "-m", "next")
	git(t, dir, "pack-refs", "--all")
	if next, err := gittransport.CurrentHead(ctx, dir); err != nil || next.Birth != birth {
		t.Fatal("lost the original branch during regular updates")
	}
	git(t, dir, "checkout", "main")
	git(t, dir, "branch", "-D", "feature/docs")
	git(t, dir, "checkout", "-b", "feature/docs")
	recreated, err := gittransport.CurrentHead(ctx, dir)
	if err != nil || recreated.Ref != head.Ref || recreated.Commit != head.Commit || recreated.Birth == birth {
		t.Fatal("missed recreation at the original commit", err)
	}
	log := filepath.Join(dir, ".git", "logs", "refs", "heads", "feature", "docs")
	if err = os.WriteFile(log, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if partial, err := gittransport.CurrentHead(ctx, dir); err != nil || partial.Birth != "" {
		t.Fatal("accepted incomplete branch evidence")
	}
}

func TestWorktree(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	ctx := t.Context()
	original, err := gittransport.Worktree(ctx, dir)
	if err != nil || original == "" {
		t.Fatal("empty checkout unavailable", err)
	}
	path := filepath.Join(dir, "name with spaces")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	untracked, err := gittransport.Worktree(ctx, dir)
	if err != nil || untracked == original {
		t.Fatal("missed untracked file", err)
	}
	git(t, dir, "add", "--", "name with spaces")
	staged, err := gittransport.Worktree(ctx, dir)
	if err != nil || staged == untracked {
		t.Fatal("missed index changes", err)
	}
	if err := os.WriteFile(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := gittransport.Worktree(ctx, dir)
	if err != nil || first == staged {
		t.Fatal("missed unstaged edit", err)
	}
	if err := os.WriteFile(path, []byte("six"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := gittransport.Worktree(ctx, dir)
	if err != nil || first == second {
		t.Fatal("missed changed contents", err)
	}
	if again, err := gittransport.Worktree(ctx, dir); err != nil || second != again {
		t.Fatal("unchanged contents produced different digests", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if deleted, err := gittransport.Worktree(ctx, dir); err != nil || deleted == original || deleted == second {
		t.Fatal("missed deletion", err)
	}
}

func trackedLink(t *testing.T) (string, string) {
	t.Helper()
	dir := checkout(t)
	for _, file := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("same text"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "docs", "guide")
	if err := os.Symlink("../one", name); err != nil {
		t.Skip("requires symlinks")
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err == nil || hash != "" {
		t.Fatal("accepted an untracked link")
	}
	if err := os.Symlink("./one", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "guide")
	return dir, name
}

func TestWorktreeSymlink(t *testing.T) {
	t.Parallel()
	dir, name := trackedLink(t)
	ctx := t.Context()
	before, err := gittransport.Worktree(ctx, dir)
	if err != nil || before == "" {
		t.Fatal("clean symlink unavailable", err)
	}
	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if hash, e := gittransport.Worktree(ctx, dir); e != nil || hash == before {
		t.Fatal("missed link deletion", e)
	}
	if err = os.Symlink("../two", name); err != nil {
		t.Fatal(err)
	}
	if hash, e := gittransport.Worktree(ctx, dir); e != nil || hash == before {
		t.Fatal("missed link change between identical files", e)
	}
}

func TestWorktreeSymlinkTarget(t *testing.T) {
	t.Parallel()
	dir, name := trackedLink(t)
	if err := os.WriteFile(filepath.Join(dir, "other"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"../../one", "../.git/HEAD", "../missing", "../docs",
		"../alias", "../other", "../alias/../one", filepath.Join(dir, "one"),
	} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
		hash, err := gittransport.Worktree(t.Context(), dir)
		if err == nil || hash != "" || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("expected a link warning for %q, got %v", target, err)
		}
	}
}

func TestWorktreeSubmodule(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := checkout(t)
	lib := checkout(t)
	git(t, dir, "submodule", "add", lib, "vendor/lib")
	git(t, dir, "commit", "-m", "dependency")
	sub := filepath.Join(dir, "vendor", "lib")
	clean, err := gittransport.Worktree(ctx, dir)
	if err != nil || clean == "" {
		t.Fatal("clean submodule unavailable", err)
	}
	path := filepath.Join(sub, "note.txt")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	untracked, err := gittransport.Worktree(ctx, dir)
	if err != nil || untracked == clean {
		t.Fatal("missed untracked submodule file", err)
	}
	git(t, sub, "add", "note.txt")
	staged, err := gittransport.Worktree(ctx, dir)
	if err != nil || staged == untracked {
		t.Fatal("missed submodule index changes", err)
	}
	if err := os.WriteFile(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := gittransport.Worktree(ctx, dir)
	if err != nil || first == staged {
		t.Fatal("missed unstaged submodule edit", err)
	}
	if err := os.WriteFile(path, []byte("six"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := gittransport.Worktree(ctx, dir)
	if err != nil || second == first {
		t.Fatal("missed changes within a dirty submodule", err)
	}
	git(t, sub, "restore", "--staged", "note.txt")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	git(t, sub, "-c", "user.name=fixture", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "next")
	if next, err := gittransport.Worktree(ctx, dir); err != nil || next == clean {
		t.Fatal("missed submodule HEAD change", err)
	}
}

func TestWorktreeSubmodulePath(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := checkout(t)
	git(t, dir, "update-index", "--add", "--cacheinfo", "160000", git(t, dir, "rev-parse", "HEAD"), "deps")
	if missing, err := gittransport.Worktree(ctx, dir); err != nil || missing == "" {
		t.Fatal("absent submodule unavailable", err)
	}
	if err := os.Symlink(checkout(t), filepath.Join(dir, "deps")); err != nil {
		t.Skip("requires symlinks")
	}
	if hash, err := gittransport.Worktree(ctx, dir); err == nil || hash != "" {
		t.Fatal("followed a submodule symlink")
	}
}

func TestWorktreeByteLimit(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	for _, name := range []string{"data", "deleted", "empty"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "data", "deleted")
	git(t, dir, "update-index", "--add", "--cacheinfo", "160000", git(t, dir, "rev-parse", "HEAD"), "deps")
	if err := os.Remove(filepath.Join(dir, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(dir, "data"), 16<<20); err != nil {
		t.Fatal(err)
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err != nil || hash == "" {
		t.Fatal("unavailable at the exact byte limit", err)
	}
	if err := os.Truncate(filepath.Join(dir, "empty"), 1); err != nil {
		t.Fatal(err)
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err == nil || hash != "" {
		t.Fatal("accepted a byte over the limit")
	}
}

func TestWorktreeSymlinkLimit(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	if err := os.WriteFile(filepath.Join(dir, "data"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", filepath.Join(dir, "guide")); err != nil {
		t.Skip("requires symlinks")
	}
	git(t, dir, "add", "data", "guide")
	if err := os.Truncate(filepath.Join(dir, "data"), 16<<20); err != nil {
		t.Fatal(err)
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err == nil || hash != "" {
		t.Fatal("did not count link text against the limit")
	}
	if err := os.Truncate(filepath.Join(dir, "data"), 16<<20-int64(len("data"))); err != nil {
		t.Fatal(err)
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err != nil || hash == "" {
		t.Fatal("counted a link target twice", err)
	}
}

func TestWorktreeSubmoduleLimits(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	git(t, dir, "submodule", "add", checkout(t), "deps")
	sub := filepath.Join(dir, "deps")
	git(t, sub, "config", "core.fsmonitor", "touch executed")
	git(t, sub, "config", "filter.synthetic.clean", "touch executed")
	if err := os.WriteFile(
		filepath.Join(sub, ".gitattributes"),
		[]byte("*.txt filter=synthetic\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{dir, sub} {
		path := filepath.Join(root, "file.txt")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, 8<<20); err != nil {
			t.Fatal(err)
		}
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err == nil || hash != "" {
		t.Fatal("reset the worktree byte limit inside a submodule")
	}
	if err := os.Remove(filepath.Join(dir, "file.txt")); err != nil {
		t.Fatal(err)
	}
	if hash, err := gittransport.Worktree(t.Context(), dir); err != nil || hash == "" {
		t.Fatal("submodule within the shared byte limit unavailable", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "executed")); !os.IsNotExist(err) {
		t.Fatal("ran a submodule command")
	}
}

func TestWorktreeSafety(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	ctx := t.Context()
	git(t, dir, "config", "filter.synthetic.clean", "touch executed")
	git(t, dir, "config", "core.fsmonitor", "touch executed")
	for name, body := range map[string]string{".gitattributes": "*.txt filter=synthetic\n", "fixture.txt": "private input"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if hash, err := gittransport.Worktree(ctx, dir); err != nil || len(hash) != 64 {
		t.Fatal("unavailable worktree", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "executed")); !os.IsNotExist(err) {
		t.Fatal("ran external command")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if hash, err := gittransport.Worktree(canceled, dir); !errors.Is(err, context.Canceled) || hash != "" {
		t.Fatal("compared after cancellation")
	}
	expired, stop := context.WithTimeout(ctx, 0)
	defer stop()
	if hash, err := gittransport.Worktree(expired, dir); !errors.Is(err, context.DeadlineExceeded) || hash != "" {
		t.Fatal("compared after deadline")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "outside")); err != nil {
		t.Skip("requires symlinks")
	}
	if hash, err := gittransport.Worktree(ctx, dir); err == nil || hash != "" {
		t.Fatal("accepted an escaping symlink")
	}
}

func TestWorktreeSymlinkDirectory(t *testing.T) {
	t.Parallel()
	for _, link := range []string{"alias", "shortcut"} {
		t.Run(link, func(t *testing.T) {
			t.Parallel()
			dir := checkout(t)
			name := filepath.Join(dir, "guide")
			if err := os.WriteFile(name, []byte("guide"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("guide", filepath.Join(dir, link)); err != nil {
				t.Skip("requires symlinks")
			}
			git(t, dir, "add", ".")
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(name, 0o700); err != nil {
				t.Fatal(err)
			}
			hash, err := gittransport.Worktree(t.Context(), dir)
			if err == nil || hash != "" || !strings.Contains(err.Error(), "symlink") {
				t.Fatal("missing link guidance", err)
			}
		})
	}
}
