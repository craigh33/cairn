package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestAgentRepair(t *testing.T) {
	home, repo := gravityHome(t, "codex,claude,antigravity")
	runProject(t, 0, "setup", "codex:memory", "claude:startup", "--apply")
	skill := filepath.Join(repo, ".agents/skills/cairn/SKILL.md")
	before, err := os.ReadFile(skill)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(skill); err != nil {
		t.Fatal(err)
	}
	status := projectStatus(t)
	if !status.Agents[0].Managed || status.Agents[0].Attention == "" ||
		status.Agents[2].Managed || status.Agents[2].Attention != "" {
		t.Fatal(status)
	}
	runProject(t, 1, "agent", "repair", "antigravity")
	preview := runProject(t, 0, "agent", "repair", "codex")
	_, code, ok := strings.Cut(preview, "--approve ")
	if !ok || strings.Contains(preview, home) || !strings.Contains(preview, "+name: cairn") {
		t.Fatal(preview)
	}
	runProject(t, 1, "agent", "repair", "codex", "--approve", "wrong")
	requireNoSetupFiles(t, repo, ".agents/skills/cairn/SKILL.md")
	runProject(t, 0, "agent", "repair", "codex", "--approve", strings.TrimSpace(code))
	checkFile(t, skill, string(before))
	requireNoSetupFiles(t, repo, ".codex/hooks.json")
	after := projectStatus(t)
	if after.Attention() != "" || after.Agents[0].Startup || !after.Agents[1].Startup {
		t.Fatal(after)
	}
	runProject(t, 1, "agent", "repair", "codex", "--approve", strings.TrimSpace(code))
}

func TestPrepareRepair(t *testing.T) {
	for _, level := range []string{"startup", "capture"} {
		t.Run(level, func(t *testing.T) {
			_, repo := switchHome(t)
			runRefresh(t)
			approvedSource(t, "project", "bind", "garden")
			runProject(t, 0, "setup", "claude:"+level, "--apply")
			hook := filepath.Join(repo, ".claude/settings.local.json")
			before, err := os.ReadFile(hook)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(hook); err != nil {
				t.Fatal(err)
			}
			status, err := cli.InspectProject(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			plan, err := status.PrepareRepair(t.Context(), "claude")
			if err != nil || strings.Contains(plan.Summary(), "cairn agent capture claude") != (level == "capture") ||
				strings.Contains(plan.Summary(), "SKILL.md") {
				t.Fatal("expected the approved hook only", err)
			}
			if err = plan.Apply(t.Context()); err != nil {
				t.Fatal(err)
			}
			checkFile(t, hook, string(before))
			if after := projectStatus(t); after.Agents[1].Capture != (level == "capture") {
				t.Fatal(after)
			}
		})
	}
}

func TestRepairPlanCancel(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "setup", "claude:startup", "--apply")
	const hook = ".claude/settings.local.json"
	if err := os.Remove(filepath.Join(repo, hook)); err != nil {
		t.Fatal(err)
	}
	status, err := cli.InspectProject(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := status.PrepareRepair(t.Context(), "claude")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = plan.Apply(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled repair", err)
	}
	requireNoSetupFiles(t, repo, hook)
}

func TestRepairSkill(t *testing.T) {
	for _, file := range []string{"SKILL.md", "extra.md"} {
		t.Run(file, func(t *testing.T) {
			_, repo := switchHome(t)
			runRefresh(t)
			runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
			const custom = "keep my edit"
			dir := filepath.Join(repo, ".claude/skills/cairn")
			write(t, dir, file, custom)
			if status := projectStatus(t); status.Agents[1].Attention == "" {
				t.Fatal(status)
			}
			runProject(t, 1, "agent", "repair", "claude")
			checkFile(t, filepath.Join(dir, file), custom)
		})
	}
}

func TestRepairPlanApply(t *testing.T) {
	for _, change := range []string{"hook", "storage", "checkout", "disabled", "disconnect", "capture"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			runRefresh(t)
			runProject(t, 0, "switch", "claude", "--on-start", "--apply")
			const hook = ".claude/settings.local.json"
			if err := os.Remove(filepath.Join(repo, hook)); err != nil {
				t.Fatal(err)
			}
			status, err := cli.InspectProject(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			plan, err := status.PrepareRepair(t.Context(), "claude")
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "hook":
				write(t, repo, hook, "private custom file")
			case "storage":
				t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
			case "checkout":
				replaceCheckout(t, home, repo)
			case "disabled":
				runProject(t, 0, "settings", "set", "providers", "codex")
			case "disconnect":
				runProject(t, 0, "agent", "disconnect")
			case "capture":
				runProject(t, 0, "switch", "claude", "--capture", "--apply")
			}
			if plan.Apply(t.Context()) == nil {
				t.Fatal("applied a stale repair")
			}
			runProject(t, 1, "agent", "repair", "claude")
		})
	}
}

func TestAgentRepairApproval(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "setup", "claude:startup", "--apply")
	const hook = ".claude/settings.local.json"
	if err := os.Remove(filepath.Join(repo, hook)); err != nil {
		t.Fatal(err)
	}
	_, code, ok := strings.Cut(runProject(t, 0, "agent", "repair", "claude"), "--approve ")
	if !ok {
		t.Fatal("expected an approval code")
	}
	runProject(t, 0, "setup", "claude:capture", "--apply")
	if err := os.Remove(filepath.Join(repo, hook)); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "agent", "repair", "claude", "--approve", strings.TrimSpace(code))
	requireNoSetupFiles(t, repo, hook)
	preview := runProject(t, 0, "agent", "repair", "claude")
	if !strings.Contains(preview, "cairn agent capture claude") || strings.Contains(preview, strings.TrimSpace(code)) {
		t.Fatal("repair reused the preview for a different access level")
	}
}
