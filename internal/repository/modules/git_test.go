package modules_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/repository/modules"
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
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %s %v", args, out, err)
	}
	return strings.TrimSpace(string(out))
}

func gitFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	dir := fixture(t)
	git(t, dir, "init", "--template=", "-b", "main", ".")
	git(t, dir, "add", "--", ".")
	git(t, dir, "commit", "-m", "initial")
	return dir
}

func TestFetchGit(t *testing.T) {
	t.Parallel()
	dir := gitFixture(t)
	git(t, dir, "tag", "v1")
	initial := git(t, dir, "rev-parse", "HEAD")
	bare := filepath.Join(t.TempDir(), "bare repo")
	git(t, dir, "clone", "--bare", "--no-local", dir, bare)
	for _, source := range []string{dir, bare} {
		got, err := modules.Fetch(t.Context(), source, "", "", []string{"go-standards", "onboarding"})
		if err != nil || got.Commit != initial || got.Ref != "refs/heads/main" || len(got.Modules) != 3 ||
			len(got.Modules[1].Entries) != 2 || len(got.Modules[2].Entries) != 0 {
			t.Fatal("expected", initial, "got", got.Commit, got.Ref, err)
		}
	}
	replace(t, filepath.Join(dir, "modules/onboarding/memories/decision.md"), "local", "temporary")
	git(t, dir, "commit", "-am", "edit")
	next, err := modules.Fetch(t.Context(), dir, "refs/heads/main", "", []string{"onboarding"})
	if err != nil || next.Commit == initial || !next.IsAncestor(initial) {
		t.Fatal("missing ancestor", err)
	}
	for _, ref := range []string{"v1", "refs/tags/v1", initial} {
		got, fetchErr := modules.Fetch(t.Context(), dir, ref, "", nil)
		if fetchErr != nil || got.Commit != initial || got.IsAncestor(next.Commit) {
			t.Fatal(got, fetchErr)
		}
	}
	if _, err = modules.Fetch(t.Context(), dir, "not-found", "", nil); err == nil {
		t.Fatal("missing ref")
	}
}

func TestFetchGitSafety(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"file:///private/dir", "https://user:abc@example.org/owner/repo",
		"ext::false", "ssh://-option/example.git", "http://localhost/repo", "local:alias"} {
		if _, err := modules.Fetch(t.Context(), s, "", "", nil); err == nil || strings.Contains(err.Error(), s) {
			t.Fatal("accepted or exposed unsafe address")
		}
	}
	dir := gitFixture(t)
	if _, err := modules.Fetch(t.Context(), dir, "--no-checkout", "", nil); err == nil {
		t.Fatal("accepted unsafe ref")
	}
	name := filepath.Join(dir, "modules/go-standards/skills/check-migrations/other")
	if err := os.Symlink("../outside", name); err != nil {
		t.Skip(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "linked skill")
	got, err := modules.Fetch(t.Context(), dir, "main", "", []string{"go-standards"})
	if err != nil || len(got.Modules[1].Entries) != 1 || len(got.Modules[1].Warnings) != 1 {
		t.Fatal(got.Commit, got.Ref, err)
	}
}
