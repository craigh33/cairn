package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestModuleCommand(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "author")
	file := noteFile(t, home, "recipe.md", "Initial recipe")
	publish := []string{"source", "init", dir, "--module", "team", "--file", "recipe=" + file}
	approvedSource(t, publish...)
	add := []string{"source", "add", dir, "--module", "team"}
	approvedSource(t, add...)
	const module = "author/team"
	const entry = "author/team/recipe"
	approvedSource(t, "module", "correct", entry, "--text", "Personal recipe")
	approvedSource(t, add...)
	if got := execute(
		t,
		testStore,
		0,
		"memory",
		"search",
		"recipe",
	); !strings.Contains(got, entry) ||
		!strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "disable", module)
	if got := execute(t, testStore, 0, "memory", "list"); strings.Contains(got, entry) {
		t.Fatal("disabled module visible")
	}
	approvedSource(t, "module", "enable", module)
	write(t, home, "recipe.md", "New recipe")
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync")
	review := execute(t, testStore, 0, "module", "keep", entry)
	for _, version := range []string{"Initial recipe", "Personal recipe", "New recipe"} {
		if !strings.Contains(review, version) {
			t.Fatal(review)
		}
	}
	approvedSource(t, "module", "keep", entry)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", entry); !strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "copy", entry)
	approvedSource(t, "module", "remove", module)
	got := execute(t, testStore, 0, "memory", "list")
	if strings.Contains(got, entry) || !strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, add...)
	if got = execute(t, testStore, 0, "memory", "show", entry); !strings.Contains(got, "New recipe") {
		t.Fatal(got)
	}
}
