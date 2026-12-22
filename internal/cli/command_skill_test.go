package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestCommandSkill(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			home := privateHome(t)
			t.Chdir(home)
			if driver == "postgres" {
				if os.Getenv("CAIRN_TEST_POSTGRES") == "" {
					t.Skip("requires disposable PostgreSQL")
				}
				modulePostgres(t)
			}
			exerciseCommand(t, home)
		})
	}
}

func exerciseCommand(t *testing.T, home string) {
	t.Helper()
	use := func(code int, args ...string) string { return execute(t, testStore, code, args...) }
	use(0, "sync", "--to", "claude,codex", "--apply")
	use(1, "skill", "remember", "codex", "Private decision")
	if preview := use(0, "skill", "enable", "codex"); strings.Contains(preview, "Cursor") {
		t.Fatal(preview)
	}
	if preview := use(0, "skill", "enable", "claude"); !strings.Contains(preview, "Cursor") {
		t.Fatal(preview)
	}
	target := filepath.Join(home, ".codex/skills/cairn")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview installed command")
	}
	use(0, "skill", "enable", "codex", "--apply")
	checkFile(t, filepath.Join(target, "agents/openai.yaml"), "policy:\n  allow_implicit_invocation: false\n")
	use(1, "skill", "remember", "codex", "Private decision")
	use(0, "skill", "enable", "codex", "--write", "--apply")
	use(0, "skill", "enable", "claude", "--write", "--apply")
	use(1, "skill", "remember", "codex", "--project", "garden", "Wrong scope")
	use(1, "skill", "remember", "codex", "token=SYNTHETIC_PRIVATE")
	const decision = "Keep additive migrations"
	var saved struct {
		Notes []struct {
			ID     string `json:"id"`
			Source string `json:"source"`
		} `json:"notes"`
	}
	if err := json.Unmarshal(
		[]byte(use(0, "skill", "remember", "codex", "--", decision)),
		&saved,
	); err != nil || len(saved.Notes) != 1 ||
		saved.Notes[0].Source != "codex" {
		t.Fatal("missing originating agent", err)
	}
	if got := use(0, "skill", "recall", "claude", "migrations"); strings.Count(got, decision) != 1 {
		t.Fatal("did not retrieve the decision", got)
	}
	use(0, "skill", "remember", "claude", "KEEP additive   migrations")
	if got := use(0, "memory", "list"); strings.Count(got, decision) != 1 {
		t.Fatal("duplicate request", got)
	}
	id := saved.Notes[0].ID
	use(0, "memory", "update", "--revision", "1", id, "Revised decision")
	use(0, "skill", "remember", "codex", decision)
	if got := use(
		0,
		"memory",
		"list",
	); strings.Contains(got, decision) ||
		!strings.Contains(got, "Revised decision") {
		t.Fatal("restored a stale revision", got)
	}
	use(0, "memory", "delete", "--revision", "2", id)
	use(0, "skill", "remember", "claude", decision)
	use(0, "skill", "refresh", "codex")
	if got := use(
		0,
		"memory",
		"list",
	); strings.Contains(got, decision) ||
		strings.Contains(got, "Revised decision") {
		t.Fatal("resurrected a deleted decision", got)
	}
	use(0, "skill", "disable", "claude", "--apply")
	use(1, "skill", "recall", "claude", "migrations")
	use(0, "sync", "--to", "claude", "--apply")
	use(1, "skill", "remember", "codex", "Not authorized")
}

func TestCommandSkillCollision(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Garden")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	plan, err := cli.PrepareCommandSkill(t.Context(), prefs, switchStore, "claude", true)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".claude/skills/cairn/SKILL.md"
	write(t, home, name, "Existing skill")
	if err = plan.Apply(t.Context(), switchStore); err == nil {
		t.Fatal("overwrote a local skill")
	}
	checkFile(t, filepath.Join(home, name), "Existing skill")
	runProject(t, 1, "skill", "enable", "antigravity", "--apply")
	runProject(t, 1, "skill", "enable", "claude", "--apply")
	if !strings.Contains(portableStart(t, "claude", startEvent), "Garden") {
		t.Fatal("collision blocked approved memories")
	}
	runProject(t, 0, "skill", "enable", "codex", "--apply")
	write(t, home, ".codex/skills/cairn/agents/openai.yaml", "policy: {}\n")
	runProject(t, 1, "skill", "recall", "codex", "Garden")
}

func TestCommandSkillProject(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	runProject(t, 0, "skill", "enable", "claude", "--apply")
	project := checkSyncProviders(t, "claude").Machine.Project
	runProject(t, 0, "skill", "remember", "claude", "--project", project, "Garden planting")
	if got := runProject(
		t,
		0,
		"skill",
		"recall",
		"claude",
		"--project",
		project,
		"planting",
	); !strings.Contains(
		got,
		"Garden planting",
	) {
		t.Fatal("project save missed the approved checkout", got)
	}
	t.Chdir(home)
	runProject(t, 1, "skill", "remember", "claude", "--project", project, "Unbound")
}
