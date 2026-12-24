package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func switchHome(t *testing.T) (string, string) {
	t.Helper()
	home := detectionHome(t)
	t.Setenv("CAIRN_DATABASE", "")
	t.Setenv("CAIRN_DRIVER", "")
	repo := filepath.Join(home, "garden")
	write(t, repo, ".git/HEAD", "fixture")
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	t.Chdir(repo)
	resolved, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	return home, resolved
}

func switchStore(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
	if cfg.ReadOnly {
		return sqlite.Preview(ctx, cfg.Database)
	}
	return sqlite.Open(ctx, cfg.Database)
}

func runProject(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, switchStore, nil)
	cmd.SetArgs(args)
	if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag); code != want {
		t.Fatalf("%s returned %d: %s", args[0], code, diag.String())
	}
	if want != 0 && out.Len() > 0 {
		t.Fatal("unexpected output on failure")
	}
	return out.String()
}

func projectSkill(t *testing.T, repo, dir, name, extra string) {
	t.Helper()
	write(
		t,
		repo,
		dir+"/"+name+"/SKILL.md",
		"---\nname: "+name+"\ndescription: Check the guide\n"+extra+"---\nSee [notes](notes.md).",
	)
	write(t, repo, dir+"/"+name+"/notes.md", "Read me")
}

func TestSwitchProjectRoundTrip(t *testing.T) {
	home, repo := switchHome(t)
	projectSkill(t, repo, ".claude/skills", "check", "disable-model-invocation: true\n")
	projectSkill(t, repo, ".claude/skills", "other", "")
	write(t, repo, "CLAUDE.md", "Leave guidance alone")
	runRefresh(t)
	args := []string{"switch", "codex"}
	before := runProject(t, 0, args...)
	if !strings.Contains(before, "manual") || !strings.Contains(before, "Preview only") {
		t.Fatal(before)
	}
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	runProject(t, 0, "switch", "codex", "--apply")
	runProject(t, 1, "agent", "search", "example")
	if out := runProject(t, 0, args...); !strings.Contains(out, "No eligible changes") {
		t.Fatal(out)
	}
	for _, name := range []string{"check/agents/openai.yaml", "other/notes.md"} {
		if _, err := os.Stat(filepath.Join(repo, ".agents/skills", name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("created instructions")
	}
	data, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || strings.Count(string(data), "claude,codex") != 2 {
		t.Fatal("lost destination preferences", err)
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	saved := runProject(t, 0, "agent", "remember", "Migration decision from old checkout")
	var r struct {
		Notes []struct {
			ID string `json:"id"`
		} `json:"notes"`
	}
	if json.Unmarshal([]byte(saved), &r) != nil || len(r.Notes) != 1 {
		t.Fatal("missing saved memory")
	}
	runProject(t, 0, "memory", "push", r.Notes[0].ID)
	other, renamed := switchHome(t)
	if err = os.CopyFS(
		filepath.Join(other, ".cairn", "restored"),
		os.DirFS(filepath.Join(home, ".cairn")),
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", filepath.Join(other, ".cairn", "restored"))
	runRefresh(t)
	choices, err := cli.SwitchProjects(t.Context(), switchStore)
	names := choices.Projects
	if err != nil || len(names) != 2 {
		t.Fatal(names, err)
	}
	runProject(t, 1, "agent", "search", "migration")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", names[1])
	if out := runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, "old checkout") {
		t.Fatal(out)
	}
	if _, err = os.Stat(filepath.Join(renamed, ".agents/skills/check/agents/openai.yaml")); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchConflicts(t *testing.T) {
	home, repo := switchHome(t)
	for _, name := range []string{"clean", "missing", "modified", "paused", "restricted"} {
		projectSkill(t, repo, ".claude/skills", name, "")
	}
	write(
		t,
		repo,
		".claude/skills/restricted/SKILL.md",
		"---\nname: restricted\ndescription: Check\nallowed-tools: Read\n---\nUse read only",
	)
	if err := os.Remove(filepath.Join(repo, ".claude/skills/missing/notes.md")); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".codex/config.toml", "[[skills.config]]\nname='paused'\nenabled=false\n")
	write(t, repo, ".agents/skills/modified/SKILL.md", "Original")
	runRefresh(t)
	prepare := func() cli.SwitchPlan {
		t.Helper()
		plan, err := cli.PrepareSwitch(t.Context(), cli.SwitchOptions{Tool: "codex"}, switchStore)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	plan := prepare()
	if len(plan.Skills) != 1 || len(plan.Notices) < 4 || !strings.Contains(plan.Skills[0], "clean") {
		t.Fatal(plan.Summary())
	}
	write(t, repo, ".claude/skills/clean/notes.md", "Changed")
	if plan.Apply() == nil {
		t.Fatal("source drift accepted")
	}
	plan = prepare()
	write(t, repo, ".agents/skills/clean/notes.md", "Changed")
	if plan.Apply() == nil {
		t.Fatal("destination drift accepted")
	}
	if _, err := os.Stat(filepath.Join(home, ".cairn", "projects")); !os.IsNotExist(err) {
		t.Fatal("rejected review changed library")
	}
}

func TestSwitchReverse(t *testing.T) {
	_, repo := switchHome(t)
	projectSkill(t, repo, ".agents/skills", "manual", "")
	write(t, repo, ".agents/skills/manual/agents/openai.yaml", "policy:\n  allow_implicit_invocation: false\n")
	runRefresh(t)
	runProject(t, 0, "switch", "claude", "--apply")
	data, err := os.ReadFile(filepath.Join(repo, ".claude/skills/manual/SKILL.md"))
	if err != nil || !strings.Contains(string(data), "disable-model-invocation: true") {
		t.Fatal("manual policy", err)
	}
	write(t, repo, ".claude/skills/manual/SKILL.md", "Changed outside Cairn")
	out := runProject(t, 0, "switch", "claude", "--apply")
	if !strings.Contains(out, "baseline") {
		t.Fatal(out)
	}
}

func TestInspectRecall(t *testing.T) {
	switchHome(t)
	runRefresh(t)
	opts := cli.SwitchOptions{Tool: "codex", Recall: true}
	p, err := cli.PrepareSwitch(t.Context(), opts, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", p.Project, "Old workaround"))[0]
	runProject(t, 0, "memory", "add", "--project", p.Project, "Keep this decision")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")...)
	p, err = cli.PrepareSwitch(t.Context(), opts, switchStore)
	if err != nil || p.Memories != 1 {
		t.Fatal("unexpected recall count", p.Memories, err)
	}
}

func TestProjectMemoryAccess(t *testing.T) {
	home, repo := switchHome(t)
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	write(t, home, ".claude/projects/"+key+"/memory/decision.md", "Migration uses cedar")
	runRefresh(t)
	runProject(t, 0, "memory", "add", "Migration personal")
	runProject(t, 0, "memory", "add", "--project", "elsewhere", "Migration other")
	runProject(t, 1, "agent", "search", "migration")
	preview := runProject(t, 0, "switch", "codex", "--with-memory")
	if strings.Contains(preview, "cedar") {
		t.Fatal("private note in preview")
	}
	runProject(t, 1, "agent", "search", "migration")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	data, err := os.ReadFile(filepath.Join(repo, ".agents/skills/cairn/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = agentskills.Parse("cairn", data); err != nil {
		t.Fatal(err)
	}
	search := runProject(t, 0, "agent", "search", "migration")
	if !strings.Contains(search, "cedar") || strings.Contains(search, "personal") || strings.Contains(search, "other") {
		t.Fatal(search)
	}
	runProject(t, 1, "agent", "remember", "password=excluded")
	saved := runProject(t, 0, "agent", "remember", "Retain logs")
	var result struct {
		Notes []struct {
			ID string `json:"id"`
		} `json:"notes"`
	}
	if json.Unmarshal([]byte(saved), &result) != nil || len(result.Notes) != 1 {
		t.Fatal(saved)
	}
	if out := runProject(t, 0, "agent", "remember", "retain logs"); !strings.Contains(out, "unchanged") {
		t.Fatal(out)
	}
	id := result.Notes[0].ID
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	runProject(t, 0, "agent", "correct", id, "1", "Retain logs for 7 days")
	runProject(t, 1, "agent", "correct", id, "1", "Stale")
	if out := runProject(t, 0, "agent", "search", "logs"); !strings.Contains(out, "7 days") {
		t.Fatal(out)
	}
	write(t, repo, "nested/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(repo, "nested"))
	runProject(t, 1, "agent", "search", "logs")
	t.Chdir(repo)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, "agent", "search", "migration")
}

func boundTopics(t *testing.T) (string, string, string) {
	t.Helper()
	home, repo := switchHome(t)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "")
	for dir, note := range map[string]string{repo: "Migration uses cedar", filepath.Join(home, "other", "garden"): "Migration uses oak"} {
		key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(dir, "-")
		write(t, home, ".claude/projects/"+key+"/memory/decision.md", note)
	}
	if r := runRefresh(t); r.ClaudeTopics != 2 {
		t.Fatal(r)
	}
	w, err := (cli.Workspace{}).AdoptionScope()
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "settings", "set", "project", "garden="+repo)
	return home, repo, w.Project
}

func TestSwitchBoundProject(t *testing.T) {
	_, repo, label := boundTopics(t)
	choices, err := cli.SwitchProjects(t.Context(), switchStore)
	if err != nil || choices.Synced != label || !slices.Equal(choices.Projects, []string{"garden", label}) {
		t.Fatal(choices, err)
	}
	preview := runProject(t, 0, "switch", "codex", "--with-memory")
	if !strings.Contains(preview, "memories · 0") || !strings.Contains(preview, "--project "+label) ||
		strings.Contains(preview, "Migration uses") {
		t.Fatal("expected only the verified label and current count", preview)
	}
	runProject(t, 1, "agent", "search", "migration")
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("preview wrote agent files")
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if out := runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, `"notes":[]`) {
		t.Fatal("default approval widened scope", out)
	}
	runProject(t, 0, "agent", "remember", "Migration uses elm")
	if out := runProject(t, 0, "switch", "codex", "--with-memory"); strings.Contains(out, label) {
		t.Fatal("unexpected alternate hint for a populated project")
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--project", label, "--apply")
	out := runProject(t, 0, "agent", "search", "migration")
	if !strings.Contains(out, "cedar") || strings.Contains(out, "oak") || strings.Contains(out, "elm") {
		t.Fatal("project contents mixed", out)
	}
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, "agent", "search", "migration")
	if out := runProject(t, 0, "memory", "search", "--project", "garden", "migration"); !strings.Contains(out, "elm") {
		t.Fatal("old project note lost")
	}
}

func TestSwitchSyncedScopeRechecked(t *testing.T) {
	home, repo, label := boundTopics(t)
	opts := cli.SwitchOptions{Tool: "codex", Project: label, Recall: true, Synced: true}
	plan, err := cli.PrepareSwitch(t.Context(), opts, switchStore)
	if err != nil || plan.Memories != 1 {
		t.Fatal("missing synced topic", err)
	}
	noSuggestion := func() {
		t.Helper()
		choices, err := cli.SwitchProjects(t.Context(), switchStore)
		if err != nil || choices.Synced != "" || !slices.Equal(choices.Projects, []string{"garden"}) {
			t.Fatal("suggested an unverified project", choices, err)
		}
		if out := runProject(t, 0, "switch", "codex", "--with-memory"); strings.Contains(out, label) {
			t.Fatal("suggested an unverified label")
		}
		if plan.Apply() == nil {
			t.Fatal("accepted stale scope")
		}
	}
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/other"}`)
	noSuggestion()
	write(t, home, ".claude/settings.json", "{}")
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	noSuggestion()
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("stale approval wrote files")
	}
}

func TestSwitchReservedSkill(t *testing.T) {
	_, repo := switchHome(t)
	write(t, repo, ".agents/skills/cairn/SKILL.md", "My custom skill")
	runRefresh(t)
	preview := runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if !strings.Contains(preview, "baseline") || strings.Contains(preview, "Adapt this example") {
		t.Fatal(preview)
	}
	runProject(t, 1, "agent", "search", "example")
	data, err := os.ReadFile(filepath.Join(repo, ".agents/skills/cairn/SKILL.md"))
	if err != nil || string(data) != "My custom skill" {
		t.Fatal("replaced existing skill", err)
	}
}

func TestSwitchPrompt(t *testing.T) {
	switchHome(t)
	runRefresh(t)
	runProject(t, 0, "memory", "add", "Personal example")
	for _, tool := range []string{"claude", "codex"} {
		prefix := "$cairn"
		if tool == "claude" {
			prefix = "/cairn"
		}
		args := []string{"switch", tool, "--with-memory"}
		if out := runProject(t, 0, args...); strings.Contains(out, "Adapt this example") {
			t.Fatal("preview claimed success")
		}
		if out := runProject(t, 0, append(args, "--apply")...); !strings.Contains(out, prefix+" Remember") {
			t.Fatal(out)
		}
		out := runProject(t, 0, args...)
		if !strings.Contains(out, prefix+" Remember") ||
			strings.Contains(out, "omit_skill_descriptions") != (tool == "codex") {
			t.Fatal(out)
		}
		if out := runProject(t, 0, "switch", tool); strings.Contains(out, "Adapt this example") {
			t.Fatal("skills only offered recall")
		}
	}
	runProject(t, 0, "agent", "remember", "Unique decision")
	out := runProject(t, 0, "switch", "codex", "--with-memory")
	if !strings.Contains(out, "$cairn What did we decide") || strings.Contains(out, "Unique decision") {
		t.Fatal(out)
	}
}
