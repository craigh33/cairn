package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRefreshModules(t *testing.T) {
	home := privateHome(t)
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "First version")
	publish := []string{"source", "init", folder, "--module", "tools", "--file", "build=" + file}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", folder, "--module", "tools")
	const key = "team/tools"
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
