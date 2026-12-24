package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/scheduler"
	"github.com/craigh33/cairn/pkg/models"
)

func TestScheduleControls(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 1, "schedule", "enable", "--every", "10s", "--dry-run")
	preview := runProject(t, 0, "schedule", "enable", "--every", "3m", "--dry-run")
	if !strings.Contains(preview, "Every 3m") || !strings.Contains(preview, "Next attempt") {
		t.Fatal(preview)
	}
	runProject(t, 0, "schedule", "tick")
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn/schedule.json")); !os.IsNotExist(err) {
		t.Fatal("off tick wrote state")
	}
	runProject(t, 0, "memory", "add", "Synthetic garden decision")
	summary := runProject(t, 0, "schedule", "run")
	if !strings.Contains(summary, "Last run") || strings.Contains(summary, home) ||
		strings.Contains(summary, "garden") {
		t.Fatal(summary)
	}
	var status scheduler.Status
	raw := runProject(t, 0, "schedule", "status", "--json")
	if err := json.Unmarshal(
		[]byte(raw),
		&status,
	); err != nil || status.Enabled || status.LastSuccess.IsZero() ||
		!status.Next.IsZero() {
		t.Fatal(raw, err)
	}
}

func TestScheduleRetry(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Plant cedar")
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	prefs := checkSyncProviders(t, "codex", "claude")
	agents, err := cli.AgentInventory(t.Context(), prefs, switchStore)
	if err != nil || len(agents[0].Available) != 1 {
		t.Fatal("expected one Claude topic")
	}
	keep := agents[0].Available[0].Note
	remove := strings.Fields(runProject(t, 0, "memory", "add", "--project", "pond", "Grow reeds"))[0]
	key, err := prefs.GrantStorageID()
	if err != nil {
		t.Fatal(err)
	}
	const interval = 15 * time.Minute
	plan, err := scheduler.Prepare(prefs.PrivateDir, key, "enable", interval, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	timer := func(ctx context.Context, _ bool) error { return ctx.Err() }
	if err = plan.Apply(t.Context(), timer, nil, time.Now); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		runProject(t, 0, "schedule", "tick")
		success := time.Now()
		time.Sleep(interval)
		execute(t, unavailable, 1, "schedule", "tick")
		status, err := cli.ScheduleStatus()
		if err != nil || status.Outcome != "Needs retry" || !status.LastSuccess.Equal(success) ||
			time.Until(status.Next) != time.Minute {
			t.Fatal(status, err)
		}
		execute(t, unavailable, 0, "sync", "--to", "claude", "--apply")
		if startWithStore(t, "codex", unavailable) != "{}" {
			t.Fatal("delivered to a revoked recipient while offline")
		}
		runProject(t, 0, "memory", "update", "--revision", "1", remove, "Remove reeds")
		runProject(t, 0, "memory", "delete", "--revision", "2", remove)
		write(t, home, topicFixture, "Plant oak")
		time.Sleep(time.Minute)
		runProject(t, 0, "schedule", "tick")
	})
	status, err := cli.ScheduleStatus()
	if err != nil || status.Outcome != "Complete" || status.Failures != 0 || !status.LastSuccess.Equal(status.Last) ||
		status.Next.Sub(status.Last) != interval || status.Result.Changes != 1 || status.Result.Published != 1 {
		t.Fatal(status, err)
	}
	for _, open := range []cli.OpenStore{unavailable, switchStore} {
		if startWithStore(t, "codex", open) != "{}" {
			t.Fatal("retry restored a revoked recipient")
		}
		var response struct {
			Hook struct {
				Context string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err = json.Unmarshal([]byte(startWithStore(t, "claude", open)), &response); err != nil {
			t.Fatal(err)
		}
		_, line, _ := strings.Cut(response.Hook.Context, "\n")
		var note struct {
			ID       string `json:"id"`
			Project  string `json:"project"`
			Text     string `json:"text"`
			Revision int    `json:"revision"`
		}
		if json.Unmarshal([]byte(line), &note) != nil || note.ID != keep.ID ||
			note.Project != keep.Scope.Project || note.Text != "Plant oak" || note.Revision != 2 {
			t.Fatal("expected only the latest approved revision")
		}
	}
}

func TestScheduleRun(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "schedule", "run")
	prefs := checkSyncProviders(t)
	key, err := prefs.GrantStorageID()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := scheduler.Prepare(prefs.PrivateDir, key, "enable", time.Minute, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	timer := func(ctx context.Context, _ bool) error { return ctx.Err() }
	if err = plan.Apply(t.Context(), timer, nil, time.Now); err != nil {
		t.Fatal(err)
	}
	prior := runProject(t, 0, "schedule", "status", "--json")
	lock, err := filesystem.TryLock(prefs.PrivateDir, "refresh.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if got := execute(t, unavailable, 0, "schedule", "tick"); got != "" {
		t.Fatal("overlapping tick produced output")
	}
	if got := execute(t, unavailable, 0, "schedule", "run"); strings.TrimSpace(got) != "Refresh already running" {
		t.Fatal(got)
	}
	var status scheduler.Status
	raw := execute(t, unavailable, 0, "schedule", "run", "--json")
	if json.Unmarshal([]byte(raw), &status) != nil || !status.Result.Coalesced ||
		status.Outcome != "Refresh already running" {
		t.Fatal(raw)
	}
	if runProject(t, 0, "schedule", "status", "--json") != prior {
		t.Fatal("coalesced run changed schedule history")
	}
}

func TestScheduleHooks(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	hook := filepath.Join(home, ".codex/hooks.json")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"missing", "changed"} {
		if change == "changed" {
			write(t, home, ".codex/hooks.json", `{"key":"SYNTHETIC_PRIVATE"}`)
		}
		write(t, home, topicFixture, "Synthetic topic "+change)
		raw := runProject(t, 0, "schedule", "run", "--json")
		var status scheduler.Status
		if json.Unmarshal([]byte(raw), &status) != nil || status.Result.HookReview != 1 ||
			status.Outcome != "Needs review" || status.Result.Pending != 1 || status.Failures != 0 ||
			strings.Contains(
				raw,
				"SYNTHETIC_PRIVATE",
			) || strings.Contains(raw, "Synthetic topic") || strings.Contains(raw, home) {
			t.Fatal("unexpected hook review status", status)
		}
		if startWithStore(t, "codex", switchStore) != "{}" ||
			!strings.Contains(startWithStore(t, "claude", switchStore), "Synthetic topic "+change) {
			t.Fatal("unavailable hook affected healthy provider", change)
		}
		if change == "missing" {
			if _, err := os.Stat(hook); !os.IsNotExist(err) {
				t.Fatal("reinstalled hook without approval")
			}
		} else {
			checkFile(t, hook, `{"key":"SYNTHETIC_PRIVATE"}`)
		}
	}
	runProject(t, 0, "filters", "codex", "--pause", "--apply")
	runProject(t, 0, "schedule", "run")
	status, err := cli.ScheduleStatus()
	if err != nil || status.Result.HookReview != 0 || status.Result.Pending != 0 || status.Failures != 0 {
		t.Fatal("paused recipient requested hook repair", status, err)
	}
	checkFile(t, hook, `{"key":"SYNTHETIC_PRIVATE"}`)
}

func TestScheduleModuleUpdates(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "First version")
	publish := []string{"source", "init", dir, "--module", "tools", "--file", "build=" + file}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", dir, "--module", "tools")
	write(t, home, "build.md", "Second version")
	approvedSource(t, publish...)
	for _, want := range []int{1, 0} {
		raw := runProject(t, 0, "schedule", "run", "--json")
		var status scheduler.Status
		if json.Unmarshal([]byte(raw), &status) != nil || status.Outcome != "Complete" ||
			status.Result.Changes != want || status.Result.Pending != 0 {
			t.Fatal(raw)
		}
	}
}

func TestScheduleRetirement(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Old guidance"))[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")
	t.Run("other machine", func(t *testing.T) {
		privateHome(t)
		t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
		runProject(t, 0, "sync")
		approvedSource(t, "memory", "retire", id)
	})
	for _, want := range []int{1, 0} {
		runProject(t, 0, "schedule", "run")
		status, err := cli.ScheduleStatus()
		if err != nil || status.Outcome != "Complete" || status.Result.Changes != want {
			t.Fatal(status, err)
		}
	}
	runProject(t, 1, "memory", "show", id)
}

func TestScheduleSkillEdits(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "team")
	runProject(t, 0, "sync", "--to", "cursor", "--apply")
	projectSkill(t, home, "examples", "check", "")
	approvedSource(t, "source", "init", dir, "--module", "one", "--bundle", filepath.Join(home, "examples/check"))
	approvedSource(t, "source", "add", dir, "--module", "one", "--skills", "--to", "cursor")
	const notes = ".cursor/skills/check/notes.md"
	checkFile(t, filepath.Join(home, notes), "Read me")
	write(t, home, notes, "Personal edit")
	runProject(t, 0, "schedule", "run")
	status, err := cli.ScheduleStatus()
	if err != nil || status.Outcome != "Needs review" || status.Result.Pending != 1 ||
		status.Result.Skipped != 1 || status.Failures != 0 {
		t.Fatal(status, err)
	}
	checkFile(t, filepath.Join(home, notes), "Personal edit")
	write(t, home, notes, "Read me")
	key := "team/one/" + models.StableID("cairn", models.Scope{}, "check")
	runProject(t, 0, "filters", "cursor", "--skill", key, "--apply")
	runProject(t, 0, "schedule", "run")
	status, err = cli.ScheduleStatus()
	if err != nil || status.Outcome != "Complete" || status.Result.Pending != 0 {
		t.Fatal(status, err)
	}
}

func TestScheduleVault(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "Vault")
	write(t, dir, "decision.md", "Original")
	runProject(t, 0, "vault", "connect", dir, "--note", "decision.md", "--apply")
	var notes []models.Memory
	got := runProject(t, 0, "memory", "list", "--json")
	if json.Unmarshal([]byte(got), &notes) != nil || len(notes) != 1 {
		t.Fatal("expected one vault note")
	}
	runProject(t, 0, "memory", "update", "--revision", "1", notes[0].ID, "Local change")
	write(t, dir, "decision.md", "Conflicting change")
	for _, change := range []string{"conflict", "missing"} {
		if change == "missing" {
			if err := os.Remove(filepath.Join(dir, "decision.md")); err != nil {
				t.Fatal(err)
			}
		}
		runProject(t, 0, "schedule", "run")
		status, err := cli.ScheduleStatus()
		if err != nil || status.Result.Pending != 1 || status.Outcome != "Needs review" || status.Failures != 0 {
			t.Fatal(change, status, err)
		}
	}
}
