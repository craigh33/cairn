package cli_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

func projectStatus(t *testing.T) cli.ProjectSetup {
	t.Helper()
	raw := runProject(t, 0, "agent", "status", "--json")
	var report cli.ProjectSetup
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestAgentStatus(t *testing.T) {
	home, repo := switchHome(t)
	before := projectStatus(t)
	if before.Access || len(before.Agents) != 2 || before.Agents[0].Skill != "missing" || before.Agents[0].Startup {
		t.Fatal(before)
	}
	for _, name := range []string{".agents", ".codex", ".claude", ".local"} {
		if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatal("status wrote to checkout")
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn")); !os.IsNotExist(err) {
		t.Fatal("status initialised private storage")
	}
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	runProject(t, 0, "switch", "claude", "--on-start", "--apply")
	runProject(t, 0, "agent", "remember", "Private garden decision")
	check := projectStatus(t)
	codex, claude := check.Agents[0], check.Agents[1]
	if !check.Access || !codex.Capture || !codex.Startup || !claude.Startup || claude.Capture ||
		codex.Skill != "current" || codex.Hook != "current" || claude.Skill != "current" || claude.Hook != "current" {
		t.Fatal(check)
	}
	text := runProject(t, 0, "agent", "status")
	if !strings.Contains(text, "/hooks") || strings.Contains(text, home) ||
		strings.Contains(text, "Private garden decision") {
		t.Fatal(text)
	}
	runProject(t, 0, "agent", "disconnect")
	off := projectStatus(t)
	if off.Access || off.Agents[0].Startup || off.Agents[0].Capture || off.Agents[0].Hook != "current" ||
		off.Agents[0].Skill != "current" {
		t.Fatal(off)
	}
}

func TestAgentStatusChecksFilesWithoutExecutingThem(t *testing.T) {
	home, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	const marker = "Private metadata"
	write(t, repo, ".codex/hooks.json", marker)
	write(t, repo, ".agents/skills/cairn/SKILL.md", strings.Repeat(marker, 10000))
	state := projectStatus(t)
	if !state.Access || !state.Agents[0].Startup || state.Agents[0].Hook != "changed" ||
		state.Agents[0].Skill != "unavailable" {
		t.Fatal(state)
	}
	text := runProject(t, 0, "agent", "status")
	if strings.Contains(text, marker) || !strings.Contains(text, "Check hook") {
		t.Fatal(text)
	}
	if err := os.Remove(filepath.Join(repo, ".codex/hooks.json")); err != nil {
		t.Fatal(err)
	}
	if got := projectStatus(t).Agents[0].Hook; got != "missing" {
		t.Fatal(got)
	}
	write(t, home, "other/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "other"))
	if other := projectStatus(t); other.Access || other.Agents[0].Startup || other.Project == state.Project {
		t.Fatal(other)
	}
}

func TestAgentStatusSharedSkillAndDisabledProvider(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "settings", "set", "providers", "codex,antigravity")
	runRefresh(t)
	runProject(t, 0, "switch", "antigravity", "--capture", "--apply")
	status := projectStatus(t)
	if !status.Access || len(status.Agents) != 2 || status.Agents[0].Skill != "current" || status.Agents[0].Startup ||
		!status.Agents[1].Capture || status.Agents[1].Hook != "current" {
		t.Fatal(status)
	}
	runProject(t, 0, "settings", "set", "providers", "none")
	if status = projectStatus(t); status.Access || !status.Granted || len(status.Agents) > 0 {
		t.Fatal(status)
	}
	if got := runProject(t, 0, "agent", "status"); !strings.Contains(got, "agent disconnect") {
		t.Fatal(got)
	}
	runProject(t, 0, "agent", "disconnect")
	if projectStatus(t).Granted {
		t.Fatal("saved grant remains")
	}
	t.Chdir(home)
	runProject(t, 1, "agent", "status")
}

func TestPreferenceListsKeepStartupApprovalsSeparateFromHooks(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	write(t, repo, ".codex/hooks.json", "Changed hook")
	for _, args := range [][]string{{"preferences", "list"}, {"preferences", "defaults", "list"}} {
		raw := runProject(t, 0, args...)
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			t.Fatal(err)
		}
		if len(fields) != 4 || fields["project"] == nil || fields["revision"] == nil || fields["items"] == nil ||
			string(fields["available"]) != `["codex"]` {
			t.Fatalf("unexpected review in %v: %s", args, raw)
		}
	}
}

func TestDisconnect(t *testing.T) {
	_, repo := switchHome(t)
	runProject(t, 1, "agent", "disconnect")
	approvedSource(t, "project", "bind", "orchard")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	setup, err := cli.InspectProject(t.Context())
	if err != nil || setup.BoundRepository != repo || !setup.Access {
		t.Fatal("bound checkout", err)
	}
	if err = setup.Disconnect(); err != nil || projectStatus(t).Granted {
		t.Fatal("disconnect", err)
	}
}

func TestDisconnectStorage(t *testing.T) {
	for _, change := range []string{"library", "database"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			approvedSource(t, "project", "bind", "garden")
			runProject(t, 0, "setup", "codex:startup", "--apply")
			approvedSource(t, "project", "bind", "orchard")
			if change == "library" {
				write(t, home, "other/settings.toml", "version=1\nproviders=['codex']\n")
				runProject(t, 0, "settings", "set", "root", filepath.Join(home, "other"))
			} else {
				t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
			}
			runProject(t, 0, "agent", "disconnect")
			if change == "library" {
				runProject(t, 0, "settings", "set", "root", filepath.Join(home, ".cairn"))
			} else {
				t.Setenv("CAIRN_DATABASE", "")
			}
			approvedSource(t, "project", "bind", "garden")
			runProject(t, 0, "settings", "set", "project", "garden="+repo)
			requireGrantOff(t, repo)
		})
	}
}

func TestDisconnectLabels(t *testing.T) {
	_, repo := switchHome(t)
	// Both checkout bindings must use the physical path, even when TMPDIR is a symlink.
	other := filepath.Join(filepath.Dir(repo), "other")
	write(t, other, ".git/HEAD", "fixture")
	t.Chdir(other)
	runProject(t, 0, "setup", "codex:startup", "--project", "garden", "--apply")
	if !projectStatus(t).Access {
		t.Fatal("second checkout was never connected")
	}
	t.Chdir(repo)
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "setup", "claude:startup", "codex:capture", "--apply")
	runProject(t, 0, "setup", "codex:startup", "--project", "orchard", "--apply")
	runProject(t, 0, "agent", "disconnect")
	requireGrantOff(t, repo)
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "settings", "set", "project", "garden="+repo)
	requireGrantOff(t, repo)
	runProject(t, 0, "setup", "codex:memory", "--apply")
	if setup := projectStatus(t); !setup.Access || setup.Agents[0].Startup || setup.Agents[1].Startup {
		t.Fatal("reconnected with old startup approvals")
	}
	approvedSource(t, "project", "bind", "orchard")
	requireGrantOff(t, repo)
	runProject(t, 0, "agent", "disconnect")
	approvedSource(t, "project", "bind", "garden")
	requireGrantOff(t, repo)
	t.Chdir(other)
	runProject(t, 0, "settings", "set", "project", "garden="+other)
	if !projectStatus(t).Access {
		t.Fatal("disconnected another checkout")
	}
}

func TestConnectionState(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "setup", "codex:startup", "--project", "orchard", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filesystem.DirectoryID(repo)
	if err != nil {
		t.Fatal(err)
	}
	storage, err := prefs.GrantStorageID()
	if err != nil {
		t.Fatal(err)
	}
	hint := "checkouts/" + models.StableID("cairn", models.Scope{}, repo) + ".json"
	data := fmt.Sprintf(`{"project":"orchard","checkout":%q,"storage":%q}`, dir, storage)
	write(t, prefs.PrivateDir, hint, data)
	key := models.StableID("cairn", models.Scope{Project: "orchard"}, repo+"\x00"+prefs.Config.Root)
	file := "recall/" + key + ".txt"
	receipt := fmt.Sprintf("%x", sha256.Sum256([]byte(file+"\x00"+dir+"\x00"+storage)))
	write(t, prefs.PrivateDir, file, receipt)
	write(t, prefs.PrivateDir, file+".codex", receipt+"\x00codex\x00startup")

	if got := projectStatus(t); got.State != "legacy-approval" || !strings.Contains(got.Attention(), "Switch agent") {
		t.Fatal(got)
	}
	requireGrantOff(t, repo)
	replaceCheckout(t, home, repo)
	if got := projectStatus(t); got.State != "changed-checkout" || got.Access {
		t.Fatal(got)
	}
}

func TestInspectProject(t *testing.T) {
	home, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "setup", "codex:startup", "--project", "orchard", "--apply")
	original, err := cli.InspectProject(t.Context())
	if err != nil || original.State != "current" || !original.Access || original.Attention() != "" {
		t.Fatal(original, err)
	}
	hints, err := filepath.Glob(filepath.Join(home, ".local", "state", "cairn", "checkouts", "*.json"))
	if err != nil || len(hints) != 1 {
		t.Fatal("missing private checkout hint", err)
	}
	data, err := os.ReadFile(hints[0])
	if err != nil || strings.Contains(string(data), home) || strings.Contains(string(data), repo) {
		t.Fatal("unexpected checkout details in private hint", err)
	}

	other := filepath.Join(home, "other")
	write(t, other, ".git/HEAD", "fixture")
	t.Chdir(other)
	if fresh := projectStatus(t); fresh.State != "new" || fresh.Attention() != "" {
		t.Fatal(fresh)
	}
	runProject(t, 0, "setup", "claude:memory", "--project", "orchard", "--apply")
	if original.Disconnect() == nil || !projectStatus(t).Access {
		t.Fatal("stale disconnect revoked access in a different checkout")
	}

	t.Chdir(repo)
	previous := projectStatus(t)
	if previous.State != "previous" || previous.Access || previous.Project != "orchard" || previous.Attention() == "" {
		t.Fatal(previous)
	}
	runProject(t, 1, "agent", "search", "decision")
	choices, err := cli.SwitchProjects(t.Context(), switchStore)
	if err != nil || choices.Projects[0] != "orchard" || choices.Setup.Access {
		t.Fatal("expected the saved label without its grant", err)
	}
	runProject(t, 0, "setup", "codex:memory", "--apply")
	if status := projectStatus(t); !status.Access || !status.Agents[0].Startup || status.Attention() != "" {
		t.Fatal(status)
	}

	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "replacement.sqlite"))
	if status := projectStatus(t); status.State != "changed-storage" || status.Access || status.Attention() == "" {
		t.Fatal(status)
	}
	t.Setenv("CAIRN_DATABASE", "")
	replaceCheckout(t, home, repo)
	if status := projectStatus(t); status.State != "changed-checkout" || status.Access || status.Attention() == "" {
		t.Fatal(status)
	}
	runProject(t, 1, "agent", "repair", "codex")
	runProject(t, 1, "agent", "search", "decision")
}
