package cli_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/craigh33/cairn/internal/cli"
)

const gravity = "antigravity"

func gravityHome(t *testing.T, providers string) (string, string) {
	t.Helper()
	home, repo := switchHome(t)
	runProject(t, 0, "settings", "set", "providers", providers)
	runRefresh(t)
	return home, repo
}

func gravityHook(t *testing.T, action, repo string, extra map[string]any) string {
	t.Helper()
	event := "SessionStart"
	if action == "capture" {
		event = "PreInvocation"
	}
	fields := map[string]any{
		"hookEventName":      event,
		"cwd":                repo,
		"workspacePaths":     []string{repo},
		"conversationId":     "top",
		"rootConversationId": "top",
		"invocationNum":      0,
		"lastUserInput":      "For this repo, always run the alpine tests.",
	}
	maps.Copy(fields, extra)
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, switchStore, nil)
	cmd.SetIn(bytes.NewReader(data))
	cmd.SetArgs([]string{"agent", action, gravity})
	synctest.Test(t, func(t *testing.T) {
		if err = cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err, diag.String())
		}
	})
	if !json.Valid(out.Bytes()) {
		t.Fatal("invalid hook response", out.String())
	}
	return strings.TrimSpace(out.String())
}

func TestSwitchAntigravityPreferenceUpdate(t *testing.T) {
	_, repo := gravityHome(t, gravity)
	runProject(t, 0, "switch", gravity, "--capture", "--apply")
	const rule = "list test commands and results in PR descriptions."
	for _, text := range []string{
		"Update my project preference: include tests for the next PR.",
		"Remember for this project:\n" + rule,
		"Update my project preference to " + rule,
	} {
		if got := gravityHook(t, "capture", repo, map[string]any{"lastUserInput": text}); got != "{}" {
			t.Fatal("unexpected capture response")
		}
	}
	r := suggestions(t)
	if r.Revision != 1 || len(r.Items) != 1 || r.Items[0].Text != rule || r.Items[0].Source != gravity ||
		len(r.Items[0].Targets) != 0 || strings.Contains(gravityHook(t, "session-start", repo, nil), rule) {
		t.Fatal("expected just one private rule with no recipients")
	}
}

func TestSwitchAntigravityMemory(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['antigravity']\n")
	runRefresh(t)
	preview := runProject(t, 0, "switch", gravity, "--capture")
	if !strings.Contains(preview, ".agents/hooks.json") || !strings.Contains(preview, "PreInvocation") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	out := runProject(t, 0, "switch", gravity, "--capture", "--apply")
	if !strings.Contains(out, "/cairn resume") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "remember", "Private memory")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Private progress")
	if !strings.Contains(runProject(t, 0, "agent", "search", "memory"), "Private memory") {
		t.Fatal("recall failed")
	}
	for range 2 {
		if got := gravityHook(t, "capture", repo, nil); got != "{}" {
			t.Fatal(got)
		}
	}
	r := suggestions(t)
	if r.Revision != 1 || len(r.Items) != 1 || r.Items[0].Source != gravity || len(r.Available) != 1 ||
		r.Available[0] != gravity {
		t.Fatal(r)
	}
	if got := gravityHook(
		t,
		"session-start",
		repo,
		nil,
	); strings.Contains(got, "alpine") || strings.Contains(got, "Private") ||
		!strings.Contains(got, "cairn agent search") ||
		!strings.Contains(got, "handoff is available") {
		t.Fatal(got)
	}
	runProject(t, 0, "preferences", "approve", r.Items[0].ID, "1", gravity)
	t.Chdir(t.TempDir())
	got := gravityHook(t, "session-start", repo, nil)
	t.Chdir(repo)
	var response struct {
		Steps []struct {
			Message string `json:"userMessage"`
		} `json:"injectSteps"`
	}
	if json.Unmarshal([]byte(got), &response) != nil || len(response.Steps) != 1 ||
		!strings.Contains(response.Steps[0].Message, "alpine") ||
		!strings.Contains(response.Steps[0].Message, "handoff is available") ||
		strings.Contains(got, "systemMessage") {
		t.Fatal(got)
	}
	runProject(t, 0, "agent", "disconnect")
	if got = gravityHook(t, "session-start", repo, nil); got != "{}" {
		t.Fatal(got)
	}
	runProject(t, 1, "agent", "handoff")
	runProject(t, 0, "switch", gravity, "--with-memory", "--apply")
	if got = gravityHook(t, "session-start", repo, nil); got != "{}" {
		t.Fatal(got)
	}
}

func TestAntigravityHook(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['antigravity']\n")
	runRefresh(t)
	runProject(t, 0, "switch", gravity, "--capture", "--apply")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Private progress")
	approvedSource(t, "project", "separate")
	if projectStatus(t).Access {
		t.Fatal("separate project inherited access")
	}
	t.Chdir(t.TempDir())
	gravityHook(t, "capture", repo, nil)
	if got := gravityHook(t, "session-start", repo, nil); got != "{}" {
		t.Error("received startup guidance for the previous project")
	}
	t.Chdir(repo)
	approvedSource(t, "project", "undo")
	if got := suggestions(t); len(got.Items) != 0 {
		t.Fatal("captured a preference for the previous project")
	}
	if got := gravityHook(t, "session-start", repo, nil); !strings.Contains(got, "handoff is available") ||
		strings.Contains(got, "Private progress") {
		t.Fatal("undo did not restore reviewed project access")
	}
}

func TestSwitchAntigravityScope(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['antigravity']\n")
	runRefresh(t)
	runProject(t, 0, "switch", gravity, "--capture", "--apply")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Synthetic")
	for _, fields := range []map[string]any{
		{"hookEventName": "PostInvocation"}, {"cwd": home}, {"cwd": ""}, {"workspacePaths": []string{repo, home}},
		{"workspacePaths": []string{home}}, {"workspacePaths": nil}, {"rootConversationId": "another"}, {"rootConversationId": nil},
		{"lastUserInput": strings.Repeat("a", 66000)},
	} {
		for _, action := range []string{"capture", "session-start"} {
			if got := gravityHook(t, action, repo, fields); got != "{}" {
				t.Fatal(action, got)
			}
		}
	}
	for _, n := range []any{nil, 1, -1} {
		gravityHook(t, "capture", repo, map[string]any{"invocationNum": n})
	}
	if r := suggestions(t); r.Revision != 0 {
		t.Fatal(r)
	}
	runProject(t, 0, "switch", gravity, "--on-start", "--apply")
	gravityHook(t, "capture", repo, nil)
	if r := suggestions(t); r.Revision != 0 {
		t.Fatal(r)
	}
	if got := gravityHook(t, "session-start", repo, nil); !strings.Contains(got, "handoff is available") {
		t.Fatal(got)
	}
}

func TestSwitchAntigravityRecipients(t *testing.T) {
	_, repo := gravityHome(t, "claude,codex,antigravity")
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	submitPrompt(t, "claude", repo, "For this repo, always include screenshots.")
	id := suggestions(t).Items[0].ID
	runProject(t, 0, "preferences", "approve", id, "1", "claude,codex")
	runProject(t, 0, "switch", gravity, "--on-start", "--apply")
	if got := gravityHook(t, "session-start", repo, nil); got != "{}" {
		t.Fatal("approval widened", got)
	}
	runProject(t, 1, "preferences", "approve", id, "2", "antigravity,antigravity")
	runProject(t, 0, "preferences", "approve", id, "2", "antigravity,codex")
	if got := gravityHook(t, "session-start", repo, nil); !strings.Contains(got, "screenshots") {
		t.Fatal(got)
	}
	if got := runProject(t, 0, "agent", "session-start", "claude"); strings.Contains(got, "screenshots") {
		t.Fatal(got)
	}
	runProject(t, 0, "settings", "set", "providers", "claude,codex")
	if got := gravityHook(t, "session-start", repo, nil); got != "{}" {
		t.Fatal("disabled provider", got)
	}
}

func TestSwitchAntigravitySkills(t *testing.T) {
	home, repo := gravityHome(t, "claude,codex,antigravity")
	projectSkill(t, repo, ".claude/skills", "tour", "")
	projectSkill(t, repo, ".claude/skills", "manual", "disable-model-invocation: true\n")
	projectSkill(t, repo, ".claude/skills", "blocked", "")
	write(t, repo, ".agents/workflows/blocked.md", "workflow")
	out := runProject(t, 0, "switch", gravity, "--with-memory", "--apply")
	if !strings.Contains(out, "unrestricted") || !strings.Contains(out, "workflow") {
		t.Fatal(out)
	}
	if data, err := os.ReadFile(
		filepath.Join(repo, ".agents/skills/tour/notes.md"),
	); err != nil ||
		string(data) != "Read me" {
		t.Fatal(err)
	}
	for _, name := range []string{"manual", "blocked"} {
		if _, err := os.Stat(filepath.Join(repo, ".agents/skills", name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	if out = runProject(t, 0, "switch", gravity, "--with-memory"); !strings.Contains(out, "No eligible changes") {
		t.Fatal(out)
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	r := suggestions(t)
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: repo, Project: r.Project}
	pending(t, w, 0)
}

func TestSwitchAntigravityExistingSettings(t *testing.T) {
	_, repo := gravityHome(t, gravity)
	const existing = `{"custom":{"Stop":[]}}`
	write(t, repo, ".agents/hooks.json", existing)
	runProject(t, 1, "switch", gravity, "--capture", "--apply")
	if data, err := os.ReadFile(filepath.Join(repo, ".agents/hooks.json")); err != nil || string(data) != existing {
		t.Fatal("overwrote hooks")
	}
	write(t, repo, ".agents/skills.json", `{"exclude":["cairn"]}`)
	out := runProject(t, 0, "switch", gravity, "--with-memory", "--apply")
	if !strings.Contains(out, "excludes") {
		t.Fatal(out)
	}
	runProject(t, 1, "agent", "handoff")
}
