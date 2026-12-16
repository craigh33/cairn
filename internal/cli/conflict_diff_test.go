package cli_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestConflictDiff(t *testing.T) {
	home, _ := switchHome(t)
	const (
		name     = "private-decision.md"
		base     = "heading\nalpha\nbridge\nbeta\nstill\nomega\nfooter"
		mine     = "local intro\nheading\nbridge\nlocal one\nlocal two\nstill\nomega\nfooter"
		incoming = "other intro\nheading\nalpha\nbridge\nbeta remote\nstill\nfooter\ntrailer"
	)
	path := noteFile(t, home, name, base)
	for _, project := range []string{"private-west", "private-east"} {
		id := save(t, "--from", "kiro", "--file", path, "--project", project).IDs[0]
		runProject(t, 0, "memory", "update", "--revision", "1", id, mine)
	}
	write(t, home, name, incoming)
	var previous string
	for _, project := range []string{"private-west", "private-east"} {
		source := cli.ReviewedInput{Path: path, Tool: "kiro", Project: project}
		list, err := cli.Conflicts(t.Context(), switchStore, source)
		if err != nil || len(list) != 1 {
			t.Fatalf("expected one project conflict, got %d, %v", len(list), err)
		}
		c := list[0]
		if c.Scope().Project != project || c.Key == previous {
			t.Fatal("identical text lost its project")
		}
		previous = c.Key
		diff := c.Diff()
		for _, want := range []string{
			"projects/" + project,
			"Insert at line 1\nBase     · absent\nMine     │ local intro\nIncoming │ other intro",
			"Line 2\nBase     │ alpha\nMine     · absent\nIncoming │ alpha",
			"Line 4\nBase     │ beta\nMine     │ local one\n         │ local two\nIncoming │ beta remote",
			"Line 6\nBase     │ omega\nMine     │ omega\nIncoming · absent",
			"Insert at line 8\nBase     · absent\nMine     · absent\nIncoming │ trailer",
		} {
			if !strings.Contains(diff, want) {
				t.Fatalf("missing %q in %s", want, diff)
			}
		}
		if strings.Contains(diff, "bridge") || !strings.Contains(c.Details(), "bridge") {
			t.Fatal("common lines should appear only in the full comparison")
		}
		checkConflictPrivacy(t, home, path, name, project)
	}
}

func checkConflictPrivacy(t *testing.T, home, path, name, project string) {
	t.Helper()
	args := []string{"conflicts", "--file", path, "--from", "kiro", "--project", project}
	for _, output := range []string{runProject(t, 0, args...), runProject(t, 0, append(args, "--json")...)} {
		for _, private := range []string{project, home, name, "alpha", "local one", "other intro"} {
			if strings.Contains(output, private) {
				t.Fatal("conflict summary disclosed a private value")
			}
		}
	}
}

func TestConflictReviewText(t *testing.T) {
	home, _ := switchHome(t)
	const name = "decision.md"
	path := noteFile(t, home, name, "original")
	flags := []string{"--file", path, "--from", "kiro"}
	id := save(t, flags...).IDs[0]
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private")
	const raw = "incoming\x1b[2J\u202e text"
	write(t, home, name, raw)
	list, err := cli.Conflicts(t.Context(), switchStore, cli.ReviewedInput{Tool: "kiro", Path: path})
	if err != nil || len(list) != 1 {
		t.Fatal("missing review", err)
	}
	c := list[0]
	args := append([]string{c.Key, "--keep", "incoming"}, flags...)
	for _, out := range []string{c.Diff(), c.Details(), runProject(t, 0, append([]string{"conflicts"}, args...)...)} {
		if strings.ContainsAny(out, "\x1b\u202e") || !strings.Contains(out, "incoming") {
			t.Fatal("unsafe terminal text")
		}
	}
	runProject(t, 0, approvalArgs(t, args...)...)
	if privateVersion(t, id).Content != raw {
		t.Fatal("display formatting changed the saved source")
	}
}
