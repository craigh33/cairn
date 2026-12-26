package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestAgentInventory(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, ".claude/projects/garden/memory/topic.md", "Use fixtures")
	runProject(t, 0, "memory", "add", "Personal")
	runProject(t, 0, "memory", "add", "--project", "garden", "Project")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "@personal", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	agents, err := cli.AgentInventory(t.Context(), prefs, testStore)
	if err != nil || len(agents) != 5 {
		t.Fatal(agents, err)
	}
	claude, codex := agents[0], agents[1]
	if claude.Tool != "claude" || len(claude.Available) != 3 || len(claude.From) != 1 ||
		claude.From[0].Note.Content != "Use fixtures" {
		t.Fatal(claude)
	}
	if len(codex.Available) != 1 || codex.Sent != 0 || len(codex.From) != 0 || len(codex.Excluded) != 2 ||
		!slices.Contains(codex.Available[0].Delivery.Ready, "codex") {
		t.Fatal(codex)
	}
	for _, n := range codex.Excluded {
		if n.Reason != "Project excluded" {
			t.Fatal(n.Reason)
		}
	}
	if agents[2].Connected || len(agents[2].Available) != 0 || len(agents[2].Excluded) != 3 {
		t.Fatal(agents[2])
	}
	if !strings.Contains(startWithStore(t, "codex", testStore), "Personal") {
		t.Fatal("missing startup memory")
	}
	agents, err = cli.AgentInventory(t.Context(), prefs, unavailable)
	if err != nil || !agents[1].Offline || len(agents[1].Available) != 1 || agents[1].Sent != 1 ||
		agents[0].Sent != 0 ||
		!slices.Contains(agents[1].Available[0].Delivery.Active, "codex") {
		t.Fatal(agents, err)
	}
}

func TestAgentInventoryHook(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Personal")
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	prefs := checkSyncProviders(t, "claude")
	if err := os.Remove(filepath.Join(home, ".claude", "settings.json")); err != nil {
		t.Fatal(err)
	}
	agents, err := cli.AgentInventory(t.Context(), prefs, testStore)
	if err != nil || agents[0].Hook || len(agents[0].Available) != 0 || len(agents[0].Excluded) != 1 ||
		!strings.Contains(agents[0].Excluded[0].Reason, "hook") {
		t.Fatal(agents, err)
	}
}

func TestAgentInventoryModules(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", "codex")
	prefs := checkSyncProviders(t, "claude", "codex")
	agents, err := cli.AgentInventory(t.Context(), prefs, testStore)
	if err != nil || len(agents[0].Excluded) != 2 || len(agents[1].Available) != 2 {
		t.Fatal(agents, err)
	}
	first, second := agents[1].Available[0], agents[1].Available[1]
	if first.Module == second.Module || first.Note.ID == second.Note.ID ||
		!strings.Contains(agents[0].Excluded[0].Reason, "Module") {
		t.Fatal(first, second, agents[0].Excluded[0])
	}
	const key = "team/onboarding/decision"
	approvedSource(t, "module", "correct", key, "--text", "Private correction")
	write(t, dir, "modules/onboarding/memories/decision.md", "Changed upstream")
	runRefresh(t)
	agents, err = cli.AgentInventory(t.Context(), prefs, testStore)
	if err != nil || len(agents[1].Excluded) != 1 || len(agents[1].Available) != 1 {
		t.Fatal(agents, err)
	}
	held := agents[1].Excluded[0]
	if held.Note.ID != key || held.Note.Content != "Private correction" || !held.Delivery.Pending ||
		held.Reason != "Module change pending review" || held.Action != cli.ActionModule {
		t.Fatal(held)
	}
}
