package cli_test

import (
	"strings"
	"testing"
)

func TestProjectHandoff(t *testing.T) {
	switchHome(t)
	runRefresh(t)
	runProject(t, 1, "agent", "handoff")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	for _, invalid := range []string{"", "password=unsafe", "a\nb", strings.Repeat("a", 2049)} {
		runProject(t, 1, "agent", "wrap-up", "0", invalid)
	}
	const first = "Finish migration tests"
	if out := runProject(
		t,
		0,
		"agent",
		"wrap-up",
		"0",
		first,
	); strings.Contains(out, first) ||
		!strings.Contains(out, `"revision":1`) {
		t.Fatal(out)
	}
	if out := runProject(t, 0, "agent", "wrap-up", "1", first); !strings.Contains(out, "unchanged") {
		t.Fatal(out)
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if out := runProject(t, 0, "agent", "handoff"); !strings.Contains(out, first) {
		t.Fatal(out)
	}
	if out := runProject(t, 0, "agent", "search", "migration"); strings.Contains(out, first) {
		t.Fatal("temporary progress became a note")
	}
	runProject(t, 1, "agent", "wrap-up", "0", "stale")
	runProject(t, 0, "agent", "wrap-up", "1", "Start integration tests")
	runProject(t, 1, "agent", "clear-handoff", "1")
	if out := runProject(
		t,
		0,
		"agent",
		"handoff",
	); strings.Contains(out, first) ||
		!strings.Contains(out, "integration") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "clear-handoff", "2")
	if out := runProject(
		t,
		0,
		"agent",
		"handoff",
	); !strings.Contains(out, `"revision":3`) ||
		!strings.Contains(out, "empty") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, "agent", "handoff")
}
