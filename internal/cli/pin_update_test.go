package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPinUpdate(t *testing.T) {
	repo, _ := pinnedCatalogue(t, "Initial guidance")
	author := filepath.Dir(repo)
	extra := noteFile(t, author, "extra.md", "Private choice")
	skip := noteFile(t, author, "skip.md", "Excluded")
	first := filepath.Join(author, "one.md")
	publish := []string{
		"source",
		"init",
		repo,
		"--module",
		"rules",
		"--file",
		"shared=" + first,
		"--file",
		"extra=" + extra,
		"--file",
		"skip=" + skip,
	}
	approvedSource(t, publish...)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "choices")
	before := sourceGit(t, repo, "rev-parse", "HEAD")
	write(t, author, "one.md", "Updated guidance")
	approvedSource(t, publish...)
	sourceGit(t, repo, "commit", "-am", "revise")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	home := privateHome(t)
	add := []string{"source", "add", repo, "--as", "handbook", "--module", "rules", "--ref"}
	approvedSource(t, append(add, before, "--to", "claude")...)
	args := slices.Concat(add, []string{after})
	text := execute(t, testStore, 0, args...)
	if !strings.Contains(text, before+" → "+after) {
		t.Fatal(text)
	}
	stale := reviewedSource(t, args...)
	approvedSource(t, "module", "correct", "handbook/rules/extra", "--text", "My correction")
	approvedSource(t, "module", "exclude", "handbook/rules/skip")
	execute(t, testStore, 1, stale...)
	execute(t, testStore, 1, append(args, "--to", "codex")...)
	execute(t, testStore, 1, append(args, "--project", "other")...)
	execute(t, testStore, 1, append(args, "--entry", "shared")...)
	execute(t, testStore, 1, append(args, "--path", "moved")...)
	moved := filepath.Join(home, "moved")
	if err := os.CopyFS(moved, os.DirFS(repo)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, "source", "add", moved, "--as", "handbook", "--module", "rules", "--ref", after)
	execute(t, testStore, 0, "sync")
	if got := execute(
		t,
		testStore,
		0,
		"memory",
		"show",
		"handbook/rules/shared",
	); !strings.Contains(
		got,
		"Initial guidance",
	) {
		t.Fatal(got)
	}
	approvedSource(t, args...)
	for id, want := range map[string]string{"shared": "Updated guidance", "extra": "My correction"} {
		got := execute(t, testStore, 0, "memory", "show", "handbook/rules/"+id)
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	execute(t, testStore, 1, "memory", "show", "handbook/rules/skip")
	data, err := os.ReadFile(filepath.Join(home, ".cairn/cairn.json"))
	if err != nil || !strings.Contains(string(data), after) || !strings.Contains(string(data), "claude") ||
		strings.Contains(string(data), "My correction") {
		t.Fatal(string(data), err)
	}
	execute(t, testStore, 1, append(add, before)...)
}

func TestPinSiblings(t *testing.T) {
	repo, _ := pinnedCatalogue(t, "Rules")
	file := noteFile(t, filepath.Dir(repo), "setup.md", "Install instructions")
	approvedSource(t, "source", "init", repo, "--module", "setup", "--file", "install="+file)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "setup")
	before := sourceGit(t, repo, "rev-parse", "HEAD")
	write(t, repo, "README.md", "Update")
	sourceGit(t, repo, "add", "README.md")
	sourceGit(t, repo, "commit", "-m", "readme")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	home := privateHome(t)
	all := []string{"source", "add", repo, "--as", "team", "--module", "rules,setup", "--ref"}
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	approvedSource(t, append(all, before, "--to", "claude")...)
	execute(t, testStore, 1, "source", "add", repo, "--as", "team", "--module", "rules", "--ref", after)
	t.Run("host", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		execute(
			t,
			testStore,
			1,
			"source",
			"add",
			"acme/other",
			"--as",
			"team",
			"--module",
			"rules,setup",
			"--ref",
			after,
		)
	})
	approvedSource(t, append(all, after)...)
	approvedSource(t, "module", "disable", "team/setup")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "next pin")
	after = sourceGit(t, repo, "rev-parse", "HEAD")
	review := execute(t, testStore, 0, append(all, after)...)
	if !strings.Contains(review, "team/setup · disabled") || !strings.Contains(review, "r1 · disabled") {
		t.Fatal(review)
	}
	approvedSource(t, append(all, after)...)
	for _, got := range []string{sourceSession(t), startWithStore(t, "claude", unavailable)} {
		if !strings.Contains(got, "Rules") || strings.Contains(got, "Install instructions") {
			t.Fatal(got)
		}
	}
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "team/setup · disabled") {
		t.Fatal(got)
	}
	data, err := os.ReadFile(filepath.Join(home, ".cairn/cairn.json"))
	if err != nil || !strings.Contains(string(data), after) || !strings.Contains(string(data), "rules") ||
		!strings.Contains(string(data), "setup") {
		t.Fatal(string(data), err)
	}
}
