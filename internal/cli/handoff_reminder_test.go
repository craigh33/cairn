package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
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

func TestConfigureReminderRetry(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	args := []string{"handoff", "reminders", "codex", "off"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	private := filepath.Join(home, ".local", "state", "cairn")
	files, err := filepath.Glob(filepath.Join(private, "recall", "*.codex.end"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	name := "recall/" + filepath.Base(files[0])
	hook := filepath.Join(repo, ".codex", "hooks.json")
	for _, action := range []string{"on", "off"} {
		args = []string{"handoff", "reminders", "codex", action}
		_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
		args = append(args, "--approve", strings.TrimSpace(code))
		original, err := os.ReadFile(hook)
		if err != nil {
			t.Fatal(err)
		}
		prior, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		block := fmt.Sprintf("%x-%x.bak", sha256.Sum256([]byte(name)), sha256.Sum256(prior))
		path := filepath.Join(private, "backups", block)
		if err = os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		runProject(t, 1, args...)
		checkFile(t, hook, string(original))
		checkFile(t, files[0], string(prior))
		if err = os.Remove(path); err != nil {
			t.Fatal(err)
		}
		runProject(t, 0, args...)
		status := projectStatus(t).Agents[0]
		if status.Reminder != (action == "on") || !status.HookCurrent() {
			t.Fatal(action, status)
		}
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
	view, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	sourceGit(t, repo, "checkout", "-b", "hotfix")
	if cli.HandoffReminder(ctx, prefs) || cli.DismissHandoffReminder(ctx, prefs, view.Key()) == nil {
		t.Fatal("reminder crossed branches")
	}
	sourceGit(t, repo, "checkout", "main")
	if !cli.HandoffReminder(ctx, prefs) {
		t.Fatal("lost reminder")
	}
	runProject(t, 0, "agent", "wrap-up", view.Review, "Finish the migration")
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

func TestDismissHandoffReminder(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runProject(t, 0, "setup", "claude:startup", "codex:startup", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	event, err := json.Marshal(map[string]string{"cwd": repo, "hook_event_name": "SessionEnd"})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"dismiss", "save", "revoke"} {
		for _, tool := range []string{"claude", "codex"} {
			args := []string{"handoff", "reminders", tool, "on"}
			_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
			runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
			var messages bytes.Buffer
			cmd := cli.Command("test", &messages, &messages, nil, nil)
			cmd.SetIn(bytes.NewReader(event))
			cmd.SetArgs([]string{"agent", "session-end", tool})
			if err = cmd.ExecuteContext(ctx); err != nil || messages.Len() > 0 {
				t.Fatal(err, messages.String())
			}
		}
		if action == "revoke" {
			args := []string{"handoff", "reminders", "codex", "off"}
			_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
			runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
		}
		if !cli.HandoffReminder(ctx, prefs) {
			t.Fatal(action, "lost pending reminder")
		}
		view, err := cli.ReadHandoff(ctx, switchStore)
		if err != nil {
			t.Fatal(err)
		}
		if action == "save" {
			runProject(t, 0, "agent", "wrap-up", view.Review, "Finish the migration")
		} else if err = cli.DismissHandoffReminder(ctx, prefs, view.Key()); err != nil {
			t.Fatal(err)
		}
		if cli.HandoffReminder(ctx, prefs) {
			t.Fatal(action, "left a pending reminder")
		}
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
