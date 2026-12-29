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

func TestCommandRemoval(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Garden")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	for _, tool := range []string{"codex", "claude"} {
		dir := "." + tool + "/skills/cairn"
		install := runProject(t, 0, "skill", "enable", tool)
		runProject(t, 0, "skill", "enable", tool, "--apply")
		runProject(t, 0, "skill", "enable", tool, "--write", "--apply")
		preview := execute(t, unavailable, 0, "skill", "remove", tool)
		for _, text := range []string{install, preview} {
			if !strings.Contains(text, "~/"+dir+"/SKILL.md") ||
				strings.Contains(text, "~/"+dir+"/agents/openai.yaml") != (tool == "codex") ||
				strings.Contains(text, home) {
				t.Fatal(text)
			}
		}
		runProject(t, 0, "skill", "recall", tool, "Garden")
		execute(t, unavailable, 0, "skill", "disable", tool, "--apply")
		if _, err := os.Stat(filepath.Join(home, dir, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		execute(t, unavailable, 0, "skill", "remove", tool, "--apply")
		if _, err := os.Stat(filepath.Join(home, dir)); !os.IsNotExist(err) {
			t.Fatal("command files remain", err)
		}
		runProject(t, 1, "skill", "recall", tool, "Garden")
		if !strings.Contains(startWithStore(t, tool, unavailable), "Garden") {
			t.Fatal("removal affected startup")
		}
		runProject(t, 0, "skill", "enable", tool, "--apply")
		if enabled, write := cli.CommandSkillStatus(prefs, tool); !enabled || write {
			t.Fatal("reinstall inherited write permission")
		}
		execute(t, unavailable, 0, "skill", "remove", tool, "--apply")
		if !strings.Contains(startWithStore(t, tool, switchStore), "Garden") {
			t.Fatal("online startup lost the approved note")
		}
	}
}

func TestCommandRemovalDrift(t *testing.T) {
	for _, change := range []string{"edit", "hidden", "directory", "mode", "link", "replacement"} {
		home, _ := switchHome(t)
		runProject(t, 0, "sync", "--to", "codex", "--apply")
		runProject(t, 0, "skill", "enable", "codex", "--write", "--apply")
		prefs := checkSyncProviders(t, "codex")
		p, err := cli.PrepareCommandRemoval(prefs, "codex")
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(home, ".codex/skills/cairn")
		name := filepath.Join(dir, "SKILL.md")
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		switch change {
		case "edit":
			err = os.Rename(prefs.Config.Database, prefs.Config.Database+".away")
			data = []byte("User changes")
			write(t, dir, "SKILL.md", string(data))
		case "hidden":
			write(t, dir, ".keep", "User file")
			t.Cleanup(func() { checkFile(t, filepath.Join(dir, ".keep"), "User file") })
		case "directory":
			err = os.Mkdir(filepath.Join(dir, "agents/extra"), 0o700)
		case "mode":
			err = os.Chmod(name, 0o700)
		case "link", "replacement":
			if err = os.Rename(name, filepath.Join(home, "original")); err != nil {
				t.Fatal(err)
			}
			if change == "link" {
				err = os.Symlink(filepath.Join(home, "original"), name)
			} else {
				write(t, dir, "SKILL.md", string(data))
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = p.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "manually") {
			t.Fatal(change, "expected manual cleanup", err)
		}
		checkFile(t, name, string(data))
		checkFile(t, filepath.Join(dir, "agents/openai.yaml"), "policy:\n  allow_implicit_invocation: false\n")
		runProject(t, 1, "skill", "disable", "codex", "--apply")
	}
}

func TestCommandRemovalOwnership(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "skill", "enable", "claude", "--apply")
	state := filepath.Join(home, ".local/state/cairn/memory-sync.json")
	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]json.RawMessage
	if err = json.Unmarshal(raw, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "command_bundles")
	raw, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(state, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude/skills/cairn/SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bundle := range []string{"legacy", "identical"} {
		if bundle == "identical" {
			runProject(t, 0, "skill", "enable", "claude", "--apply")
		}
		if text := runProject(t, 0, "skill", "remove", "claude"); !strings.Contains(text, "Keep these files") {
			t.Fatal(bundle, text)
		}
		execute(t, unavailable, 1, "skill", "remove", "claude", "--apply")
		checkFile(t, path, string(data))
		runProject(t, 1, "skill", "recall", "claude", "garden")
	}
}

func TestCommandRemovalReview(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "skill", "enable", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	plan, err := cli.PrepareCommandRemoval(prefs, "codex")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", t.TempDir())
	if err = plan.Apply(t.Context()); err == nil {
		t.Fatal("stale review removed files for another profile")
	}
	t.Setenv("CODEX_HOME", "")
	runProject(t, 0, "skill", "enable", "codex", "--write", "--apply")
	if err = plan.Apply(t.Context()); err == nil {
		t.Fatal("stale review removed a changed grant")
	}
	if enabled, write := cli.CommandSkillStatus(prefs, "codex"); !enabled || !write {
		t.Fatal("lost updated permission")
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "skill", "enable", "claude", "--apply")
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	execute(t, unavailable, 0, "skill", "remove", "codex", "--apply")
	if _, err = os.Stat(filepath.Join(home, ".codex/skills/cairn")); !os.IsNotExist(err) {
		t.Fatal("disconnected command files remain", err)
	}
	runProject(t, 0, "skill", "recall", "claude", "Garden")
}

func TestCommandRemovalOffline(t *testing.T) {
	t.Run("disable", func(t *testing.T) { checkOfflineCommand(t, "disable", "codex", "claude") })
	t.Run("remove", func(t *testing.T) { checkOfflineCommand(t, "remove", "claude", "codex") })
}

func checkOfflineCommand(t *testing.T, action, provider, other string) {
	t.Helper()
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Maple")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	for _, tool := range []string{"claude", "codex"} {
		runProject(t, 0, "skill", "enable", tool, "--write", "--apply")
	}
	runProject(t, 0, "filters", other, "--only-project", "garden", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	db := prefs.Config.Database
	if err := os.Rename(db, db+".away"); err != nil {
		t.Fatal(err)
	}
	var status struct {
		Enabled       bool `json:"enabled"`
		PersonalWrite bool `json:"personal_write"`
		SavedGrant    bool `json:"saved_grant"`
		SavedWrite    bool `json:"saved_personal_write"`
	}
	got := runProject(t, 0, "skill", "status", provider)
	if json.Unmarshal([]byte(got), &status) != nil || status.Enabled || status.PersonalWrite ||
		!status.SavedGrant || !status.SavedWrite {
		t.Fatal("lost the inactive grant", got)
	}
	runProject(t, 1, "skill", "remember", provider, "Offline decision")
	dir := filepath.Join(home, "."+provider, "skills", "cairn")
	runProject(t, 0, "skill", action, provider, "--apply")
	if action == "disable" {
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	} else if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("verified files remain", err)
	}
	if err := os.Rename(db+".away", db); err != nil {
		t.Fatal(err)
	}
	checkSyncProviders(t, "claude", "codex")
	got = runProject(t, 0, "skill", "status", provider)
	if json.Unmarshal([]byte(got), &status) != nil || status.SavedGrant || status.SavedWrite {
		t.Fatal("retained a revoked grant", got)
	}
	runProject(t, 1, "skill", "remember", provider, "Use branch larch")
	if enabled, write := cli.CommandSkillStatus(prefs, other); !enabled || !write {
		t.Fatal("lost unrelated grant")
	}
	if f, err := cli.ProviderFilters(prefs, other); err != nil || f.Allows("cairn", "", "maple") {
		t.Fatal("lost unrelated filter", err)
	}
	if !strings.Contains(startWithStore(t, provider, switchStore), "Maple") {
		t.Fatal("lost startup approval")
	}
}
