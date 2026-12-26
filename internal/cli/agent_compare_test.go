package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
)

func TestCompareAgents(t *testing.T) {
	switchHome(t)
	for _, project := range []string{"garden", "orchard"} {
		runProject(t, 0, "memory", "add", "--project", project, "Use fixtures")
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	diff, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || diff.Memories.Shared != 1 || diff.Memories.Excluded != 1 || len(diff.Memories.Items) != 2 {
		t.Fatal(diff, err)
	}
	for _, item := range diff.Memories.Items {
		if item.Project == "orchard" &&
			(item.Status != "excluded" || item.Action != cli.ActionFilters || item.Reason != "Project excluded") {
			t.Fatal(item)
		}
	}
	reverse, err := cli.CompareAgents(t.Context(), prefs, testStore, "codex", "claude")
	if err != nil || reverse.Memories.Shared != 1 || len(reverse.Memories.Items) != 1 ||
		reverse.Memories.Items[0].Project != "garden" {
		t.Fatal(reverse, err)
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	startWithStore(t, "codex", testStore)
	after, err := cli.CompareAgents(t.Context(), prefs, unavailable, "claude", "codex")
	if err != nil || !after.Offline || after.Memories.Shared != 2 || after.Memories.Excluded != 0 {
		t.Fatal(after, err)
	}
	for _, item := range after.Memories.Items {
		if item.ToRevision != 1 || item.FromRevision != 0 {
			t.Fatal(item)
		}
	}
	runProject(t, 0, "filters", "codex", "--pause", "--apply")
	paused, err := cli.CompareAgents(t.Context(), prefs, unavailable, "claude", "codex")
	if err != nil || paused.ToStatus != cli.AgentPaused || paused.Memories.Excluded != 2 ||
		paused.Memories.Items[0].Action != cli.ActionFilters {
		t.Fatal(paused, err)
	}
}

func TestCompareAgentsRevisions(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "First draft"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	startWithStore(t, "codex", testStore)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Second draft")
	startWithStore(t, "claude", testStore)
	before, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || before.Memories.Shared != 1 {
		t.Fatal(before, err)
	}
	item := before.Memories.Items[0]
	if item.ID != id || item.Revision != 2 || item.FromRevision != 2 || item.ToRevision != 1 ||
		!strings.Contains(item.ToStatus, "Ready · start a new session") {
		t.Fatal(item)
	}
	startWithStore(t, "codex", testStore)
	after, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || after.Memories.Shared != 1 || after.Memories.Items[0].ToRevision != 2 {
		t.Fatal(after, err)
	}
	if err = os.Remove(filepath.Join(home, ".codex/hooks.json")); err != nil {
		t.Fatal(err)
	}
	missing, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || missing.Memories.Missing != 1 || missing.Memories.Items[0].Action != cli.ActionAccess {
		t.Fatal(missing, err)
	}
}

func TestCompareAgentsExpiry(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary guidance"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")...)
	prefs := checkSyncProviders(t, "claude", "codex")
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)))
		diff, err := cli.CompareAgents(t.Context(), prefs, unavailable, "claude", "codex")
		if err != nil || len(diff.Memories.Items) != 0 {
			t.Fatal("expired memory available", err)
		}
		markers, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "expiry", "*.ended"))
		if err != nil || len(markers) != 0 {
			t.Fatal("comparison changed expiry state", err)
		}
		if startWithStore(t, "codex", unavailable) != "{}" {
			t.Fatal("startup sent expired note")
		}
	})
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("startup did not preserve expiry")
	}
}

func TestCompareAgentsReceipts(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Keep this decision")
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	startWithStore(t, "claude", testStore)
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	startWithStore(t, "codex", testStore)
	prefs := checkSyncProviders(t, "claude", "codex")
	for _, pair := range [][2]string{{"claude", "codex"}, {"codex", "claude"}} {
		diff, err := cli.CompareAgents(t.Context(), prefs, testStore, pair[0], pair[1])
		if err != nil || diff.Memories.Shared != 1 || diff.Memories.Items[0].FromRevision != 1 ||
			diff.Memories.Items[0].ToRevision != 1 {
			t.Fatal("lost delivery evidence", diff.Memories, err)
		}
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs = checkSyncProviders(t, "claude", "codex")
	diff, err := cli.CompareAgents(t.Context(), prefs, testStore, "codex", "claude")
	if err != nil || diff.Memories.Shared != 1 || diff.Memories.Items[0].FromRevision != 1 ||
		diff.Memories.Items[0].ToRevision != 0 {
		t.Fatal("receipt crossed a disconnect", diff.Memories, err)
	}
}

func TestCompareAgentsModules(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "claude,codex,cursor", "--apply")
	approvedSource(
		t,
		"source",
		"add",
		dir,
		"--as",
		"team",
		"--module",
		"go-standards,onboarding",
		"--skills",
		"--to",
		"claude,cursor",
	)
	prefs := checkSyncProviders(t, "claude", "codex", "cursor")
	diff, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || diff.Memories.Excluded != 2 || diff.Skills.Excluded != 1 ||
		diff.Skills.Items[0].Action != cli.ActionModule {
		t.Fatal(diff, err)
	}
	a, b := diff.Memories.Items[0], diff.Memories.Items[1]
	if a.ID != "team/go-standards/decision" || b.ID != "team/onboarding/decision" || a.Action != cli.ActionModule ||
		b.Action != cli.ActionModule {
		t.Fatal(a, b)
	}
	shared, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "cursor")
	if err != nil || shared.Skills.Shared != 1 || shared.Memories.Shared != 2 {
		t.Fatal(shared, err)
	}
	write(t, home, ".claude/skills/check-migrations/notes.md", "User edit")
	if r := runRefresh(t); r.SkillSkipped != 1 ||
		!strings.Contains(startWithStore(t, "claude", switchStore), "team/go-standards/decision") {
		t.Fatal("skill conflict disrupted startup memories", r)
	}
	edited, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "cursor")
	if err != nil || len(edited.Skills.Items) != 0 || !edited.SkillsUnavailable || edited.Memories.Shared != 2 {
		t.Fatal(edited, err)
	}
}

func TestCompareAgentsIncompatible(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	projectSkill(t, home, ".claude/skills", "check", "")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	a := findAdoption(t, w, 1)
	ids := []string{a.Items[0].ID}
	review, err := a.Prepare(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	if err = a.RecordMatches(t.Context(), ids); err != nil {
		t.Fatal(err)
	}
	prefs := checkSyncProviders(t)
	diff, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "cursor")
	if err != nil || diff.Skills.Incompatible != 1 || diff.Skills.Items[0].Action != "" {
		t.Fatal(diff, err)
	}
}

func TestAgentCompareCommand(t *testing.T) {
	home, _ := switchHome(t)
	const marker = "Private garden decision"
	runProject(t, 0, "memory", "add", "--project", "garden", marker)
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	raw := runProject(t, 0, "agent", "compare", "claude", "codex", "--json")
	var report cli.AgentComparison
	if err := json.Unmarshal(
		[]byte(raw),
		&report,
	); err != nil || report.ToStatus != "Disconnected" ||
		report.Memories.Missing != 1 {
		t.Fatal(raw, err)
	}
	plain := runProject(t, 0, "agent", "compare", "claude", "codex")
	if !strings.Contains(plain, "1 missing") || strings.Contains(raw+plain, marker) ||
		strings.Contains(raw+plain, home) {
		t.Fatal(raw, plain)
	}
	if repeated := runProject(t, 0, "agent", "compare", "claude", "codex", "--json"); repeated != raw {
		t.Fatal("comparison changed the report")
	}
	checkSyncProviders(t, "claude")
	runProject(t, 1, "agent", "compare", "claude", "claude")
	runProject(t, 1, "agent", "compare", "claude", "other")
	runProject(t, 2, "agent", "compare", "codex")
}
