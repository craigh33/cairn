package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModuleSyncConflicts(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Old guidance")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	if !strings.Contains(portableStart(t, "codex", startEvent), "Old guidance") {
		t.Fatal("missing initial topic")
	}
	if err := os.Remove(filepath.Join(home, topicFixture)); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); len(report.Conflicts) != 1 || startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("missing topic still available", report)
	}
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "Build guidance")
	approvedSource(t, "source", "init", folder, "--module", "tools", "--file", "build="+file)
	approvedSource(t, "source", "add", folder, "--module", "tools", "--to", "codex")
	for _, got := range []string{startWithStore(t, "codex", unavailable), portableStart(t, "codex", startEvent)} {
		if strings.Contains(got, "Old guidance") || !strings.Contains(got, "Build guidance") {
			t.Fatal("unexpected startup memories after connecting a module", got)
		}
	}
}

func TestRefreshModules(t *testing.T) {
	home := privateHome(t)
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "First version")
	publish := []string{"source", "init", folder, "--module", "tools", "--file", "build=" + file}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", folder, "--module", "tools")
	const key = "team/tools"
	write(t, folder, "modules/tools/memories/build.md", "Unpublished change")
	if r := runRefresh(t); r.ModuleReview == 0 || r.ModuleErrors != 0 {
		t.Fatal("stale module revision needs review", r)
	}
	write(t, folder, "modules/tools/memories/build.md", "First version")
	approvedSource(t, "module", "pause", key)
	write(t, home, "build.md", "Second version")
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "First version") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "resume", key)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "Second version") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "rollback", key)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "First version") {
		t.Fatal(got)
	}
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "paused") {
		t.Fatal(got)
	}
}
