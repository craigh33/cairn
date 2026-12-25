package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
)

func TestConfigureReminder(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex','claude','antigravity']\n")
	runProject(t, 0, "setup", "codex:startup", "claude:memory", "--apply")
	runProject(t, 1, "handoff", "reminders", "antigravity", "on")
	runProject(t, 1, "handoff", "reminders", "claude", "on")
	runProject(t, 1, "handoff", "reminders", "codex", "wrong")
	args := []string{"handoff", "reminders", "codex", "on"}
	preview := runProject(t, 0, args...)
	_, code, ok := strings.Cut(preview, "--approve ")
	if !ok || !strings.Contains(preview, "SessionEnd") || projectStatus(t).Agents[0].Reminder {
		t.Fatal(preview)
	}
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	runProject(t, 1, append(args, "--approve", strings.TrimSpace(code))...)
	preview = runProject(t, 0, args...)
	_, code, _ = strings.Cut(preview, "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	hook := filepath.Join(repo, ".codex/hooks.json")
	data, err := os.ReadFile(hook)
	a := projectStatus(t).Agents[0]
	if err != nil || !json.Valid(data) || !a.Reminder || !a.Capture || !a.HookCurrent() ||
		!bytes.Contains(data, []byte("SessionEnd")) ||
		!bytes.Contains(data, []byte("UserPromptSubmit")) {
		t.Fatal(a, err)
	}
	if err = os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	repair := runProject(t, 0, "agent", "repair", "codex")
	_, code, _ = strings.Cut(repair, "--approve ")
	runProject(t, 0, "agent", "repair", "codex", "--approve", strings.TrimSpace(code))
	checkFile(t, hook, string(data))
	write(t, repo, ".codex/hooks.json", "{}")
	runProject(t, 1, args...)
	args[3] = "off"
	_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	checkFile(t, hook, "{}")
	if projectStatus(t).Agents[0].Reminder {
		t.Fatal("edited hook prevented revocation")
	}
}

func TestRecordSessionEnd(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runProject(t, 0, "setup", "claude:startup", "codex:startup", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	key, err := cli.HandoffKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	event, err := json.Marshal(
		map[string]string{
			"cwd":                    repo,
			"hook_event_name":        "SessionEnd",
			"transcript_path":        "unused-private-path",
			"last_assistant_message": "unused-private-text",
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	var messages bytes.Buffer
	end := func(tool string, data []byte) {
		t.Helper()
		cmd := cli.Command("test", &messages, &messages, nil, nil)
		cmd.SetIn(bytes.NewReader(data))
		cmd.SetArgs([]string{"agent", "session-end", tool})
		if e := cmd.ExecuteContext(ctx); e != nil || messages.Len() > 0 {
			t.Fatal(e, messages.String())
		}
	}
	end("claude", event)
	args := []string{"handoff", "reminders", "claude", "on"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	end("claude", []byte("{"))
	end("claude", bytes.ReplaceAll(event, []byte("SessionEnd"), []byte("SessionStart")))
	end("claude", []byte(`{"hook_event_name":"SessionEnd","cwd":"."}`))
	end("claude", []byte(`{"hook_event_name":"SessionEnd","cwd":"/"}`))
	end("codex", event)
	lock, err := filesystem.TryLock(prefs.PrivateDir, "handoff-reminder.lock")
	if err != nil {
		t.Fatal(err)
	}
	end("claude", event)
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	if cli.HandoffReminder(ctx, prefs) {
		t.Fatal("unexpected reminder")
	}
	end("claude", event)
	if !cli.HandoffReminder(ctx, prefs) {
		t.Fatal("missing reminder")
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "handoff-*.pending"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	content, err := os.ReadFile(files[0])
	if err != nil || uuid.Validate(string(content)) != nil {
		t.Fatal("unexpected reminder content", err)
	}
	sourceGit(t, repo, "checkout", "-b", "hotfix")
	if cli.HandoffReminder(ctx, prefs) || cli.DismissHandoffReminder(ctx, prefs, key) == nil {
		t.Fatal("reminder crossed branches")
	}
	sourceGit(t, repo, "checkout", "main")
	if !cli.HandoffReminder(ctx, prefs) {
		t.Fatal("lost reminder")
	}
	runProject(t, 0, "agent", "wrap-up", "0", "Finish the migration")
	if cli.HandoffReminder(ctx, prefs) {
		t.Fatal("saving left a reminder")
	}
	end("claude", event)
	args[3] = "off"
	_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	args[3] = "on"
	_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	if cli.HandoffReminder(ctx, prefs) {
		t.Fatal("old reminder reappeared")
	}
	end("claude", event)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 0, "switch", "claude", "--on-start", "--apply")
	end("claude", event)
	if cli.HandoffReminder(ctx, prefs) {
		t.Fatal("disconnect retained consent")
	}
}

func TestHandoffReminder(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	args := []string{"handoff", "reminders", "codex", "on"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	cwd := repo
	if alias := filepath.Join(home, "checkout"); os.Symlink(repo, alias) == nil {
		cwd = alias
	}
	event, err := json.Marshal(map[string]string{"cwd": cwd, "hook_event_name": "SessionEnd"})
	if err != nil {
		t.Fatal(err)
	}
	var messages bytes.Buffer
	cmd := cli.Command("test", &messages, &messages, nil, nil)
	cmd.SetIn(bytes.NewReader(event))
	cmd.SetArgs([]string{"agent", "session-end", "codex"})
	if err = cmd.ExecuteContext(t.Context()); err != nil || !cli.HandoffReminder(t.Context(), prefs) {
		t.Fatal("missing reminder in same checkout", err)
	}
	_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	if !cli.HandoffReminder(t.Context(), prefs) {
		t.Fatal("enabling reminders again dismissed a pending reminder")
	}
}
