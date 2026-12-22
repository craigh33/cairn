package cli_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

const adoptionSkill = "---\nname: check\ndescription: Check docs\ndisable-model-invocation: true\n---\nReview."
const adoptionClaude = ".claude/CLAUDE.md"

func mixedAdoption(t *testing.T) (cli.Workspace, string) {
	t.Helper()
	home := detectionHome(t)
	repo := filepath.Join(home, "work", "example")
	write(t, repo, ".git", "gitdir: ignored")
	write(t, repo, "src/main.go", "package main")
	write(t, repo, "AGENTS.md", "Keep shared context.")
	write(t, repo, ".claude/skills/check/SKILL.md", adoptionSkill)
	write(t, repo, ".claude/skills/check/assets/demo.txt", "Reference text")
	write(t, home, adoptionClaude, "Claude instructions.")
	write(t, home, ".claude/skills/broken/SKILL.md", "invalid")
	write(t, home, ".codex/AGENTS.md", "Codex instructions.")
	write(t, home, ".codex/memories_v2/notes.md", "SYNTHETIC_PRIVATE")
	write(t, home, "other/AGENTS.md", "Unrelated repository.")
	t.Chdir(filepath.Join(repo, "src"))
	repoPath, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	return cli.Workspace{Root: filepath.Join(home, ".cairn")}, repoPath
}

func findAdoption(t *testing.T, w cli.Workspace, want int) cli.Adoption {
	t.Helper()
	a, err := w.Adoption(t.Context(), config.Providers())
	if err != nil || len(a.Items) != want {
		t.Fatalf("got %d candidates, want %d, notices %q: %v", len(a.Items), want, a.Notices, err)
	}
	return a
}

func TestAdoptionMixedProfiles(t *testing.T) {
	w, repo := mixedAdoption(t)
	a := findAdoption(t, w, 4)
	if a.Project == "" || a.Repo != repo ||
		!strings.Contains(strings.Join(a.Notices, " "), "Skipped Claude skills (1)") {
		t.Fatalf("scope %q, notices %q", a.Project, a.Notices)
	}
	var ids []string
	for _, item := range a.Items {
		ids = append(ids, item.ID)
	}
	ctx, cancel := context.WithCancel(t.Context())
	review, err := a.Prepare(ctx, ids)
	cancel()
	if err != nil || len(review.Files()) == 0 || review.Destination != w.Root {
		t.Fatalf("expected a single dotfiles review: %v", err)
	}
	if _, err = os.Stat(w.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview wrote to the checkout")
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	items, err := w.Inventory(t.Context())
	if err != nil || len(items) != 4 {
		t.Fatalf("library contains %d artifacts: %v", len(items), err)
	}
	checkAdoptionItems(t, items, a.Project)
	if data, readErr := os.ReadFile(filepath.Join(w.Root, "cairn.json")); readErr != nil ||
		strings.Contains(string(data), repo) {
		t.Fatal("expected a portable manifest")
	}
	repeat := findAdoption(t, w, 0)
	if strings.Count(strings.Join(repeat.Notices, " "), "already in") != len(items) {
		t.Fatalf("repeat: %q", repeat.Notices)
	}
}

func TestAdoptionClaudeSkillLinks(t *testing.T) {
	home := detectionHome(t)
	repo := filepath.Join(home, "demo")
	write(t, home, adoptionClaude, "Personal guidance.")
	write(t, repo, ".claude/skills/check/SKILL.md", adoptionSkill)
	write(t, repo, ".claude/skills/broken/SKILL.md", "invalid")
	for _, root := range []string{home, repo} {
		dir := filepath.Join(root, ".claude/skills")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("../../.agents/skills/example", filepath.Join(dir, "example")); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Project: "demo", Repo: repo}
	a, err := w.Adoption(t.Context(), []string{"claude"})
	if err != nil || len(a.Items) != 2 || a.Items[0].Kind != models.Guidance || a.Items[1].Kind != models.Bundle {
		t.Fatalf("expected both scopes to remain available: %v, %v", a.Items, err)
	}
	if !strings.Contains(strings.Join(a.Notices, " "), "Skipped Claude skills (1)") {
		t.Fatal(a.Notices)
	}
	if strings.Count(strings.Join(a.Notices, " "), "Skipped Claude skill links (1)") != 2 {
		t.Fatalf("expected a separate notice for each scope: %q", a.Notices)
	}
}

func checkAdoptionItems(t *testing.T, items []models.Artifact, project string) {
	t.Helper()
	var shared, skill, personal int
	for _, item := range items {
		if item.Extensions["cairn.managed"] != item.Source.Tool || item.Extensions["native.path"] == "" {
			t.Fatalf("missing origin on %q", item.Path)
		}
		switch {
		case item.Scope.Project == "":
			personal++
		case item.Scope.Project != project:
			t.Fatalf("unexpected project %q", item.Scope.Project)
		case item.Kind == models.Bundle:
			skill++
			if len(item.Files) != 2 || item.Activation != "manual" {
				t.Fatalf("incomplete skill %q", item.Path)
			}
		case item.Extensions["native.path"] == "AGENTS.md" && item.Source.Tool == "codex":
			shared++
		}
	}
	if personal != 2 || shared != 1 || skill != 1 {
		t.Fatalf("personal %d, shared %d, skills %d", personal, shared, skill)
	}
}

func TestAdoptionRechecksSelectedSources(t *testing.T) {
	w, repo := mixedAdoption(t)
	a := findAdoption(t, w, 4)
	var ids []string
	for _, item := range a.Items {
		if item.Scope.Project != "" {
			ids = append(ids, item.ID)
		}
	}
	review, err := a.Prepare(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".claude/skills/check/assets/demo.txt", "Updated after preview")
	if err = review.Apply(); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatalf("expected drift to block all changes: %v", err)
	}
	if _, err = os.Stat(w.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed review changed the checkout")
	}
}

func TestAdoptionSkipsConflictingAndSensitiveFiles(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	repo := filepath.Join(home, "chosen")
	write(t, repo, ".claude/skills/check/SKILL.md", adoptionSkill)
	write(t, repo, ".agents/skills/check/SKILL.md", adoptionSkill+" Different.")
	write(t, home, ".codex/AGENTS.md", "token=SYNTHETIC_PRIVATE")
	write(t, home, adoptionClaude, "Retain this.")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: repo, Project: "chosen"}
	a := findAdoption(t, w, 1)
	text := strings.Join(a.Notices, " ")
	if !strings.Contains(text, "potentially private") || !strings.Contains(text, "conflicting") ||
		strings.Contains(text, home) || strings.Contains(text, "SYNTHETIC_PRIVATE") {
		t.Fatalf("unsafe or missing notices: %q", text)
	}
	review, err := a.Prepare(t.Context(), []string{a.Items[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	write(t, home, adoptionClaude, "Changed.")
	repeat := findAdoption(t, w, 0)
	if !strings.Contains(strings.Join(repeat.Notices, " "), "differs") {
		t.Fatal("missing conflict notice")
	}
	data, err := os.ReadFile(filepath.Join(w.Root, a.Items[0].Path))
	if err != nil || string(data) != "Retain this." {
		t.Fatal("overwrote portable copy")
	}
}

func TestAdoptionSharedSkillRetainsCodexPolicy(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	repo := filepath.Join(home, "chosen")
	write(t, repo, ".agents/skills/check/SKILL.md", adoptionSkill)
	write(t, repo, ".agents/skills/check/agents/openai.yaml", "policy:\n  allow_implicit_invocation: false\n")
	write(t, repo, ".agents/skills/check/scripts/run.sh", "exit 1")
	write(t, home, adoptionClaude, "<!-- cairn:promoted -->")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: repo, Project: "chosen"}
	a := findAdoption(t, w, 1)
	item := a.Items[0]
	if item.Source.Tool != "codex" || item.Activation != "manual" || len(item.Files) != 3 {
		t.Fatalf("missing Codex skill policy: %s %s", item.Source.Tool, item.Activation)
	}
	if !strings.Contains(strings.Join(a.Notices, " "), "promoted memory") {
		t.Fatal("expected notice for promoted memory")
	}
}

func TestAdoptionLeavesPriorImportUnmanaged(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	write(t, home, ".git", "ignore")
	write(t, home, "AGENTS.md", "Home is not a repository")
	write(t, home, adoptionClaude, "Canonical")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Tool: "claude"}
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected one instruction: %v", err)
	}
	review, err := w.Prepare(t.Context(), items, []string{items[0].ID}, "", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	a := findAdoption(t, w, 0)
	if a.Project != "" || !strings.Contains(strings.Join(a.Notices, " "), "already in") {
		t.Fatalf("unexpected project or prior import status: %q", a.Notices)
	}
	portable, err := w.Inventory(t.Context())
	if err != nil || portable[0].Extensions["cairn.managed"] != "" {
		t.Fatalf("prior import changed: %v", err)
	}
}

func TestAdoptionUsesOnlyEnabledProfiles(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	write(t, home, adoptionClaude, "Enabled")
	write(t, home, ".codex/AGENTS.md", "Disabled")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	a, err := w.Adoption(t.Context(), []string{"claude"})
	if err != nil || len(a.Items) != 1 || a.Items[0].Source.Tool != "claude" {
		t.Fatalf("expected only enabled Claude: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = w.Adoption(ctx, config.Providers()); !errors.Is(err, context.Canceled) {
		t.Fatalf("ignored cancellation: %v", err)
	}
	if _, err = a.Prepare(t.Context(), nil); err == nil {
		t.Fatal("accepted empty selection")
	}
}

func TestAdoptionDeclinesLinksAndUntrackedDestinations(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	write(t, home, "real/custom/CLAUDE.md", "Outside trusted profile")
	if err := os.Symlink(filepath.Join(home, "real"), filepath.Join(home, "alias")); err != nil {
		t.Skip("creating symlinks is unavailable")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "alias", "custom"))
	write(t, home, ".codex/AGENTS.md", "Keep visible")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: home, Project: "unsafe"}
	a := findAdoption(t, w, 1)
	if a.Items[0].Source.Tool != "codex" || a.Repo != "" || len(a.Notices) < 2 {
		t.Fatalf("expected only safe profile and two notices, got %q", a.Notices)
	}
	write(t, w.Root, a.Items[0].Path, "Untracked content")
	repeat := findAdoption(t, w, 0)
	if !strings.Contains(strings.Join(repeat.Notices, " "), "outside the manifest") {
		t.Fatalf("missing untracked notice: %q", repeat.Notices)
	}
}

func TestAdoptionSelectsNativeRulesAcrossProviders(t *testing.T) {
	home := detectionHome(t)
	t.Chdir(home)
	repo := filepath.Join(home, "selected")
	write(t, home, ".kiro/steering/manual.md", "---\ninclusion: manual\n---\nManual.")
	write(t, home, ".kiro/memories/private.md", "SYNTHETIC_PRIVATE")
	write(t, repo, ".cursor/rules/go.mdc", "---\nalwaysApply: false\nglobs: '*.go'\n---\nGo.")
	write(t, repo, ".cursor/rules/broken.mdc", "---\nalwaysApply: [\n---\nText")
	write(t, repo, ".agents/rules/review.md", "---\ntrigger: manual\n---\nReview.")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: repo, Project: "selected"}
	a := findAdoption(t, w, 3)
	var ids []string
	for _, item := range a.Items {
		if item.Source.Tool == "kiro" {
			continue
		}
		if len(item.Targets) != 1 || item.Targets[0] != item.Source.Tool || item.Activation == "" {
			t.Fatalf("missing scope or activation for %q", item.Source.Tool)
		}
		ids = append(ids, item.ID)
	}
	if len(ids) != 2 || !strings.Contains(strings.Join(a.Notices, " "), "unverified activation") {
		t.Fatalf("unexpected selection or missing notice: %q", a.Notices)
	}
	review, err := a.Prepare(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, ".kiro/steering/manual.md", "---\ninclusion: manual\n---\nUnselected.")
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	repeat := findAdoption(t, w, 1)
	if repeat.Items[0].Source.Tool != "kiro" || repeat.Items[0].Activation != "manual" {
		t.Fatal("unselected rule was not retained for a later review")
	}
}
