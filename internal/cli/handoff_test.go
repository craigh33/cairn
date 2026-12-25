package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/service"
)

func TestReadLegacyHandoff(t *testing.T) {
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "setup", "codex:startup", "--project", "garden", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "recall", "*.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing approval", err)
	}
	ctx := t.Context()
	db, err := switchStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	key := "recall/" + filepath.Base(files[0])
	older := service.Handoff{Revision: 1, Text: "Earlier progress"}
	if err = db.SaveHandoff(ctx, key, older); err != nil {
		t.Fatal(err)
	}
	setup, err := cli.InspectProject(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if text, issue := setup.ReadLegacyHandoff(ctx, switchStore); issue != nil || text != older.Text {
		t.Fatal("missing earlier handoff", issue)
	}
	if strings.Contains(runProject(t, 0, "agent", "session-start", "codex"), "handoff") ||
		strings.Contains(runProject(t, 0, "agent", "handoff"), older.Text) {
		t.Fatal("exposed the earlier handoff to an agent")
	}
	runProject(t, 0, "agent", "disconnect")
	if text, issue := setup.ReadLegacyHandoff(ctx, switchStore); issue == nil || text != "" {
		t.Fatal("opened the earlier handoff after disconnect")
	}
}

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
