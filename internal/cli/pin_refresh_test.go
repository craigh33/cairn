package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestPreparePinRefreshRemoval(t *testing.T) {
	for _, tc := range []struct{ name, path, data string }{
		{"module", "cairn.modules.json", `{"version":1,"modules":[{"id":"onboarding","name":"Start","path":"modules/onboarding"}]}`},
		{"entry", "modules/go-standards/cairn.json", `{"version":1,"entries":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := privateHome(t)
			dir := filepath.Join(home, "team")
			if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
				t.Fatal(err)
			}
			sourceGit(t, dir, "init", "--template=", "-b", "main")
			sourceGit(t, dir, "add", ".")
			sourceGit(t, dir, "commit", "-m", "initial")
			const key = "team/go-standards"
			approvedSource(t, "source", "add", dir, "--module", "go-standards")
			target := filepath.Join(home, "share")
			execute(t, testStore, 0, "config", "export", target, "--module", key, "--pin-for-sharing", "--apply")
			path := filepath.Join(target, "cairn.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			write(t, dir, tc.path, tc.data)
			sourceGit(t, dir, "commit", "-am", "remove")
			runRefresh(t)
			execute(t, testStore, 1, "config", "refresh-pins", target)
			approvedSource(t, "module", "accept", key+"/decision")
			execute(t, testStore, 1, "config", "refresh-pins", target)
			checkFile(t, path, string(raw))
			fresh := filepath.Join(home, "fresh")
			execute(t, testStore, 1, "config", "export", fresh, "--module", key, "--pin-for-sharing", "--apply")
			requireNoSetupFiles(t, fresh, "cairn.json")
		})
	}
}

func TestPreparePinRefreshSelection(t *testing.T) {
	for _, tc := range []struct {
		name, entries string
		disable       bool
	}{
		{"withdrawn", "decision,check-migrations", true},
		{"unselected", "decision", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := privateHome(t)
			dir := filepath.Join(home, "team")
			if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
				t.Fatal(err)
			}
			sourceGit(t, dir, "init", "--template=", "-b", "main")
			if !tc.disable {
				write(t, dir, "modules/go-standards/skills/check-migrations/SKILL.md", "invalid")
			}
			sourceGit(t, dir, "add", ".")
			sourceGit(t, dir, "commit", "-m", "initial")
			const key = "team/go-standards"
			approvedSource(t, "source", "add", dir, "--module", "go-standards", "--skills", "--entry", tc.entries)
			if tc.disable {
				approvedSource(t, "module", "disable-skills", key)
			}
			target := filepath.Join(home, "share")
			execute(t, testStore, 0, "config", "export", target, "--module", key, "--pin-for-sharing", "--apply")
			const manifest = "modules/go-standards/cairn.json"
			data, err := os.ReadFile(filepath.Join(dir, manifest))
			if err != nil {
				t.Fatal(err)
			}
			write(t, dir, manifest, strings.Replace(string(data), `"revision": 1`, `"revision": 2`, 1))
			write(t, dir, "modules/go-standards/memories/decision.md", "New decision")
			sourceGit(t, dir, "commit", "-am", "update note")
			runRefresh(t)
			approvedSource(t, "config", "refresh-pins", target)
			privateHome(t)
			execute(t, testStore, 0, "sync")
			reviews, err := cli.InspectSources(t.Context(), target)
			if err != nil || len(reviews) != 1 || reviews[0].Code == "" {
				t.Fatal(reviews, err)
			}
			approvedSource(t, "source", "review", key, "--from", target, "--fetch", reviews[0].Code, "--folder", dir)
			got := execute(t, testStore, 0, "memory", "show", key+"/decision")
			if !strings.Contains(got, "New decision") {
				t.Fatal(got)
			}
		})
	}
}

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
