package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func requireNoSetupFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected setup file %s, stat error %v", name, err)
		}
	}
}

func TestProjectSetupSharedSkill(t *testing.T) {
	home, repo := gravityHome(t, "codex,claude,antigravity")
	projectSkill(t, repo, ".claude/skills", "check", "")
	manifest := filepath.Join(home, ".cairn", "cairn.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const decision = "Private garden decision"
	runProject(t, 0, "memory", "add", "--project", "garden", decision)
	runProject(t, 0, "memory", "add", "--project", "other", "Other decision")
	runProject(t, 0, "memory", "add", "Personal decision")
	choices := []cli.SwitchOptions{
		{Tool: "codex", Project: "garden", Recall: true, OnStart: true},
		{Tool: "claude", Project: "garden", Recall: true, Capture: true},
		{Tool: gravity, Project: "garden", Recall: true},
	}
	plan, err := cli.PrepareProjectSetup(t.Context(), choices, switchStore)
	if err != nil || !plan.Changed() || plan.Memories != 1 {
		t.Fatal("expected one searchable memory for the entire setup", err)
	}
	args := []string{"setup", "codex:startup", "claude:capture", "antigravity:memory", "--project", "garden"}
	preview := runProject(t, 0, args...)
	if strings.Count(preview, ".agents/skills/cairn/SKILL.md") != 1 ||
		strings.Count(preview, ".claude/skills/cairn/SKILL.md") != 1 {
		t.Fatal("expected each distinct skill destination exactly once")
	}
	if strings.Contains(preview+plan.Summary()+plan.MemoryHelp(), decision) {
		t.Fatal("preview or example disclosed a private note")
	}
	requireGrantOff(t, repo)
	requireNoSetupFiles(t, repo, ".agents", ".codex", ".claude/skills/cairn", ".claude/settings.local.json")
	requireNoSetupFiles(t, home, ".local/state/cairn/recall")
	runProject(t, 0, append(args, "--apply")...)
	status := projectStatus(t)
	if !status.Access || status.Project != "garden" || len(status.Agents) != 3 {
		t.Fatal(status)
	}
	for _, a := range status.Agents {
		if a.Skill != "current" || a.Startup != (a.Tool != gravity) || a.Capture != (a.Tool == "claude") ||
			(a.Startup && a.Hook != "current") {
			t.Fatal("unexpected approval or file", a)
		}
	}
	requireNoSetupFiles(t, repo, ".agents/hooks.json", ".agents/skills/check")
	checkFile(t, manifest, string(before))
	got := runProject(t, 0, "agent", "search", "decision")
	if !strings.Contains(got, decision) || strings.Contains(got, "Other decision") ||
		strings.Contains(got, "Personal decision") {
		t.Fatal("setup used the wrong project")
	}
	repeat, err := cli.PrepareProjectSetup(t.Context(), choices, switchStore)
	if err != nil || repeat.Changed() || repeat.Memories != 1 {
		t.Fatal("identical setup should need no writes or new approvals", err)
	}
	runProject(t, 0, "agent", "disconnect")
	requireGrantOff(t, repo)
}

func TestProjectSetupMemoryKeepsHooks(t *testing.T) {
	_, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	const custom = `{"hooks":{"custom":[]}}`
	write(t, repo, ".claude/settings.local.json", custom)
	runProject(t, 0, "setup", "codex:memory", "claude:memory", "--apply")
	checkFile(t, filepath.Join(repo, ".claude/settings.local.json"), custom)
	status := projectStatus(t)
	if !status.Access || !status.Agents[0].Capture || status.Agents[0].Hook != "current" ||
		status.Agents[1].Startup || status.Agents[1].Skill != "current" {
		t.Fatal("memory-only setup changed existing hook approvals", status)
	}
}

func TestProjectSetupKeepsReviewedSelection(t *testing.T) {
	_, repo := switchHome(t)
	choices := []cli.SwitchOptions{{Tool: "codex", Recall: true}, {Tool: "claude", Recall: true}}
	plan, err := cli.PrepareProjectSetup(t.Context(), choices, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	summary := plan.Summary()
	choices[1].Capture = true
	if plan.Summary() != summary {
		t.Fatal("a later selection changed the pending review")
	}
	if err = plan.Apply(); err != nil {
		t.Fatal(err)
	}
	requireNoSetupFiles(t, repo, ".codex/hooks.json", ".claude/settings.local.json")
	if status := projectStatus(t); !status.Access || status.Agents[0].Startup || status.Agents[1].Startup {
		t.Fatal("applied a level outside the reviewed selection")
	}
}

func TestProjectSetupRejectsInvalidSelections(t *testing.T) {
	_, repo := switchHome(t)
	runProject(t, 0, "settings", "set", "providers", "codex,claude,cursor")
	for _, args := range [][]string{
		{}, {"codex"}, {"codex:"}, {"codex:auto"}, {"codex:memory:startup"},
		{"codex:memory", "codex:capture"}, {"codex:startup", "cursor:memory"},
		{"codex:startup", "antigravity:memory"}, {"codex:memory", "--project", "../bad"},
	} {
		var out, diag bytes.Buffer
		cmd := cli.Command("test", &out, &diag, switchStore, nil)
		cmd.SetArgs(append([]string{"setup", "--apply"}, args...))
		if err := cmd.ExecuteContext(t.Context()); err == nil {
			t.Fatalf("accepted invalid setup %v", args)
		}
	}
	for _, choices := range [][]cli.SwitchOptions{
		nil,
		{{Tool: "codex"}},
		{{Tool: "codex", Recall: true}, {Tool: "codex", Recall: true, Capture: true}},
		{{Tool: "codex", Recall: true, Project: "one"}, {Tool: "claude", Recall: true, Project: "two"}},
		{{Tool: "codex", Recall: true}, {Tool: "claude", Recall: true, Synced: true}},
	} {
		if _, err := cli.PrepareProjectSetup(t.Context(), choices, switchStore); err == nil {
			t.Fatalf("accepted invalid choices %v", choices)
		}
	}
	requireNoSetupFiles(t, repo, ".agents", ".codex", ".claude")
	requireGrantOff(t, repo)
}

func TestProjectSetupRejectsCustomFilesBeforeWriting(t *testing.T) {
	for _, name := range []string{".claude/settings.local.json", ".claude/skills/cairn/SKILL.md"} {
		t.Run(name, func(t *testing.T) {
			home, repo := switchHome(t)
			write(t, repo, name, "Keep my custom file")
			runProject(t, 1, "setup", "codex:startup", "claude:capture", "--apply")
			checkFile(t, filepath.Join(repo, name), "Keep my custom file")
			if name == ".claude/settings.local.json" {
				requireNoSetupFiles(t, repo, ".claude/skills")
			} else {
				requireNoSetupFiles(t, repo, ".claude/settings.local.json")
			}
			requireNoSetupFiles(t, repo, ".agents", ".codex")
			requireNoSetupFiles(t, home, ".local/state/cairn/recall", ".local/state/cairn/profile.toml")
			requireGrantOff(t, repo)
		})
	}
}

func TestProjectSetupRechecksPreview(t *testing.T) {
	for _, change := range []string{"hook", "checkout", "storage", "provider", "count"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			plan, err := cli.PrepareProjectSetup(t.Context(), []cli.SwitchOptions{
				{Tool: "codex", Recall: true, Project: "garden"},
				{Tool: "claude", Recall: true, Project: "garden", OnStart: true},
			}, switchStore)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "hook":
				write(t, repo, ".claude/settings.local.json", "edited after preview")
			case "checkout":
				replaceCheckout(t, home, repo)
			case "storage":
				t.Setenv("CAIRN_DATABASE", filepath.Join(home, "another.sqlite"))
			case "provider":
				runProject(t, 0, "settings", "set", "providers", "codex")
			case "count":
				runProject(t, 0, "memory", "add", "--project", "garden", "added after preview")
			}
			if plan.Apply() == nil {
				t.Fatal("accepted a stale preview")
			}
			requireNoSetupFiles(t, repo, ".agents", ".claude/skills")
			requireGrantOff(t, repo)
		})
	}
}

func TestProjectSetupRechecksSyncedScope(t *testing.T) {
	home, repo, label := boundTopics(t)
	plan, err := cli.PrepareProjectSetup(t.Context(), []cli.SwitchOptions{
		{Tool: "codex", Project: label, Recall: true, Synced: true},
		{Tool: "claude", Project: label, Recall: true, Synced: true},
	}, switchStore)
	if err != nil || plan.Memories != 1 {
		t.Fatal("missing synced topic for this checkout", err)
	}
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/other"}`)
	if plan.Apply() == nil {
		t.Fatal("approved a synced scope that no longer matches the checkout")
	}
	requireNoSetupFiles(t, repo, ".agents", ".claude")
	requireGrantOff(t, repo)
}

func TestProjectSetupReplacesStaleGrant(t *testing.T) {
	home, repo := gravityHome(t, "codex,claude,antigravity")
	runProject(t, 0, "setup", "codex:capture", "claude:capture", "antigravity:capture", "--apply")
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "another.sqlite"))
	requireGrantOff(t, repo)
	runProject(t, 0, "setup", "codex:startup", "claude:startup", "antigravity:memory", "--apply")
	status := projectStatus(t)
	if !status.Access || !status.Agents[0].Startup || status.Agents[0].Capture ||
		!status.Agents[1].Startup || status.Agents[1].Capture || status.Agents[2].Startup {
		t.Fatal("stale approvals survived a storage change", status)
	}
	t.Setenv("CAIRN_DATABASE", "")
	requireGrantOff(t, repo)
	runProject(t, 0, "setup", "codex:memory", "--apply")
	if r := suggestions(t); len(r.Available) != 0 {
		t.Fatal("reconnecting to original storage revived old hooks")
	}
}

func TestProjectSetupReviewsResumingHooks(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "setup", "claude:capture", "--project", "one", "--apply")
	runProject(t, 0, "setup", "codex:memory", "--project", "two", "--apply")
	options := []cli.SwitchOptions{{Tool: "codex", Project: "one", Recall: true}}
	plan, err := cli.PrepareProjectSetup(t.Context(), options, switchStore)
	if err != nil || !strings.Contains(plan.Summary(), "claude · capture") {
		t.Fatal("returning to a project must disclose previously approved prompt checks", err)
	}
	hooks, err := filepath.Glob(filepath.Join(home, ".local", "state", "cairn", "recall", "*.claude"))
	if err != nil || len(hooks) != 1 {
		t.Fatal("expected a capture receipt", err)
	}
	if err = os.Remove(hooks[0]); err != nil {
		t.Fatal(err)
	}
	if plan.Apply() == nil || projectStatus(t).Project != "two" {
		t.Fatal("a changed hook approval must invalidate the preview")
	}
}
