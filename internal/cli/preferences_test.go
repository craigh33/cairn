package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestSwitchPreferenceCorrection(t *testing.T) {
	for _, pair := range [][2]string{{"claude", "codex"}, {"codex", "claude"}} {
		t.Run(pair[0], func(t *testing.T) {
			_, repo := switchHome(t)
			runRefresh(t)
			for _, tool := range pair {
				runProject(t, 0, "switch", tool, "--capture", "--apply")
			}
			const old = "When you open a PR for this project, include the test commands and their results."
			const next = "always list commands and results."
			submitPrompt(t, pair[0], repo, old)
			id := suggestions(t).Items[0].ID
			runProject(t, 0, "preferences", "approve", id, "1", "claude,codex")
			submitPrompt(t, pair[1], repo, "For this repo, always skip tests for this conversation only.")
			submitPrompt(t, pair[1], repo, "Update my project preference: always skip tests, don't persist this.")
			correction := submitCorrection(t, pair[1], repo, next)
			check := func(want, absent string) {
				t.Helper()
				for _, tool := range pair {
					out := runProject(t, 0, "agent", "session-start", tool)
					if !strings.Contains(out, want) || strings.Contains(out, absent) {
						t.Fatal(tool, out)
					}
				}
			}
			check(old, next)
			runProject(t, 0, "preferences", "replace", id, "3", correction)
			r := suggestions(t)
			if len(r.Items) != 1 || r.Revision != 4 || r.Items[0].Source != pair[0] ||
				r.Items[0].CorrectedBy != pair[1] || r.Items[0].ID != id ||
				!slices.Equal(r.Items[0].Targets, []string{"claude", "codex"}) {
				t.Fatal(r)
			}
			check(next, old)
			runProject(t, 0, "preferences", "remove", id, "4")
			runProject(t, 1, "preferences", "replace", id, "3", correction)
			submitPrompt(t, pair[0], repo, old)
			check("{}", old)
		})
	}
}

func submitCorrection(t *testing.T, tool, repo, next string) string {
	t.Helper()
	submitPrompt(t, tool, repo, "Update my project preference:\n"+next)
	submitPrompt(t, tool, repo, "Please remember for this repo: "+next)
	pending := suggestions(t)
	if len(pending.Items) != 2 || pending.Revision != 3 ||
		pending.Items[1].Text != next || len(pending.Items[1].Targets) > 0 {
		t.Fatal("correction must stay private and deduplicate across phrasings")
	}
	return pending.Items[1].ID
}

func TestPreferenceCorrectionChangedDuringReview(t *testing.T) {
	home, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	submitPrompt(t, "claude", repo, "For this project always include test results.")
	id := suggestions(t).Items[0].ID
	runProject(t, 0, "preferences", "approve", id, "1", "claude")
	submitPrompt(t, "codex", repo, "For this project always include the test commands.")
	r, err := cli.ProjectPreferences(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	correction := r.Items[1].ID
	replace := func() error { return r.Decide(t.Context(), switchStore, id, "replace", correction) }
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
	if err = replace(); err == nil || !strings.Contains(err.Error(), "database changed") {
		t.Fatal("changed database", err)
	}
	t.Setenv("CAIRN_DATABASE", "")
	runProject(t, 0, "settings", "set", "providers", "codex")
	if err = replace(); err == nil {
		t.Fatal("approved a correction for a disabled recipient")
	}
	runProject(t, 0, "settings", "set", "providers", "claude,codex")
	runProject(t, 0, "preferences", "edit", correction, "3", "another proposal")
	if err = replace(); err == nil {
		t.Fatal("used a changed suggestion")
	}
	runProject(t, 1, "preferences", "replace", id, "3", correction)
	runProject(t, 0, "preferences", "remove", id, "4")
	runProject(t, 1, "preferences", "replace", id, "5", correction)
	if p := suggestions(t); len(p.Items) != 1 || len(p.Items[0].Targets) != 0 || p.Items[0].ID != correction {
		t.Fatal(p)
	}
}

func submitPrompt(t *testing.T, tool, cwd, prompt string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"hook_event_name": "UserPromptSubmit", "cwd": cwd, "prompt": prompt})
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, switchStore, nil)
	cmd.SetIn(bytes.NewReader(data))
	cmd.SetArgs([]string{"agent", "capture", tool})
	if err = cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	return out.String()
}

func suggestions(t *testing.T) cli.PreferenceReview {
	t.Helper()
	var r cli.PreferenceReview
	if err := json.Unmarshal([]byte(runProject(t, 0, "preferences", "list")), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSwitchCaptureApproval(t *testing.T) {
	home, repo := switchHome(t)
	runRefresh(t)
	const prompt = "For this repo, always include test results."
	runProject(t, 0, "switch", "claude", "--on-start", "--apply")
	preview := runProject(t, 0, "switch", "claude", "--capture")
	if !strings.Contains(preview, "cairn agent capture claude") || submitPrompt(t, "claude", repo, prompt) != "" {
		t.Fatal(preview)
	}
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	const oneOff = "For this repo, always include test results, but don’t save this."
	if submitPrompt(t, "claude", home, prompt) != "" || submitPrompt(t, "claude", repo, oneOff) != "" ||
		submitPrompt(t, "codex", repo, prompt) != "" {
		t.Fatal("unapproved capture")
	}
	if msg := submitPrompt(
		t,
		"claude",
		repo,
		prompt,
	); !strings.Contains(msg, "private suggestion") ||
		strings.Contains(msg, "test results") {
		t.Fatal(msg)
	}
	if submitPrompt(t, "claude", repo, prompt) != "" {
		t.Fatal("duplicate proposal")
	}
	r := suggestions(t)
	if r.Revision != 1 || len(r.Items) != 1 || r.Items[0].Text != "always include test results." ||
		r.Items[0].Source != "claude" {
		t.Fatal(r)
	}
	id := r.Items[0].ID
	runProject(t, 1, "preferences", "approve", id, "1", "codex")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	startup := func(tool string) string { return runProject(t, 0, "agent", "session-start", tool) }
	if strings.Contains(startup("codex"), "test results") {
		t.Fatal("pending preference sent")
	}
	runProject(t, 0, "preferences", "approve", id, "1", "codex")
	if !strings.Contains(startup("codex"), "test results") || strings.Contains(startup("claude"), "test results") {
		t.Fatal("wrong recipients")
	}
	runProject(t, 1, "preferences", "remove", id, "1")
	runProject(t, 0, "preferences", "edit", id, "2", "prefer short descriptions")
	if strings.Contains(startup("codex"), "descriptions") || strings.Contains(startup("codex"), "test results") {
		t.Fatal("edit left rule active")
	}
	runProject(t, 0, "preferences", "approve", id, "3", "claude,codex")
	for _, tool := range []string{"claude", "codex"} {
		if !strings.Contains(startup(tool), "short descriptions") {
			t.Fatal(tool)
		}
	}
	runProject(t, 0, "preferences", "remove", id, "4")
	if strings.Contains(startup("codex"), "short descriptions") {
		t.Fatal("removed preference sent")
	}
	runProject(t, 0, "switch", "claude", "--on-start", "--apply")
	if submitPrompt(t, "claude", repo, prompt) != "" || len(suggestions(t).Items) != 0 {
		t.Fatal("capture persisted")
	}
}

func TestSwitchCaptureRevocation(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	runProject(t, 0, "agent", "disconnect")
	if submitPrompt(t, "codex", repo, "For this project always run tests") != "" {
		t.Fatal("access still active")
	}
	runProject(t, 1, "preferences", "list")
}

func TestSwitchPreferencesSurviveIncompleteRefresh(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	r := suggestions(t)
	runProject(t, 0, "preferences", "approve", r.Items[0].ID, "1", "codex")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	runProject(t, 0, "agent", "wrap-up", previous.Review, "Private progress")
	brokenNotes := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		db, err := switchStore(ctx, cfg)
		if err != nil {
			return nil, err
		}
		if _, err = db.DB.ExecContext(
			ctx,
			"INSERT INTO cairn_notes(id,project,directory,revision,payload) VALUES('broken',$1,'',1,'invalid')",
			r.Project,
		); err != nil {
			t.Fatal(err)
		}
		return db, nil
	}
	out := execute(t, brokenNotes, 0, "agent", "session-start", "codex")
	if !strings.Contains(out, "incomplete") || !strings.Contains(out, "always run tests") ||
		!strings.Contains(out, "handoff is available") ||
		strings.Contains(out, "Private progress") ||
		strings.Contains(out, "cairn agent search") {
		t.Fatal(out)
	}
}
