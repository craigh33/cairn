package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinRefresh(t *testing.T) {
	repo, before := pinnedCatalogue(t, "First decision")
	author := filepath.Dir(repo)
	write(t, author, "one.md", "Second decision")
	approvedSource(t, "source", "init", repo, "--module", "rules", "--file", "shared="+filepath.Join(author, "one.md"))
	sourceGit(t, repo, "commit", "-am", "update")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	home := privateHome(t)
	checkout := filepath.Join(home, "checkout")
	dir := filepath.Join(checkout, ".cairn")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	approvedSource(t, append(add, before)...)
	execute(t, testStore, 0, "config", "export", dir, "--module", "team/rules", "--pin-for-sharing", "--apply")
	sourceGit(t, checkout, "init", "--template=", "-b", "main")
	sourceGit(t, checkout, "add", ".")
	sourceGit(t, checkout, "commit", "-m", "share")
	path := filepath.Join(dir, "cairn.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"config", "refresh-pins", dir}
	if got := execute(t, testStore, 0, args...); !strings.Contains(got, "All pins match") {
		t.Fatal(got)
	}
	approvedSource(t, append(add, after)...)
	execute(t, testStore, 0, "sync")
	checkFile(t, path, string(raw))
	approval := reviewedSource(t, args...)
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "new accepted revision")
	after = sourceGit(t, repo, "rev-parse", "HEAD")
	approvedSource(t, append(add, after)...)
	execute(t, testStore, 1, approval...)
	checkFile(t, path, string(raw))
	approval = reviewedSource(t, args...)
	if err = os.Rename(dir, dir+".original"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "cairn.json", string(raw))
	execute(t, testStore, 1, approval...)
	checkFile(t, path, string(raw))
	approval = reviewedSource(t, args...)
	write(t, dir, "cairn.json", strings.Replace(string(raw), before, strings.Repeat("a", 40), 1))
	execute(t, testStore, 1, approval...)
	write(t, dir, "cairn.json", strings.Replace(string(raw), `"enabled": true`, `"enabled": false`, 1))
	execute(t, testStore, 1, args...)
	write(t, dir, "cairn.json", string(raw))
	execute(t, testStore, 0, approval...)
	checkFile(t, path, strings.Replace(string(raw), before, after, 1))
	if diff := sourceGit(t, checkout, "diff", "--name-only"); diff != ".cairn/cairn.json" {
		t.Fatal(diff)
	}
	execute(t, testStore, 1, "config", "refresh-pins", filepath.Join(home, ".cairn"))
}
