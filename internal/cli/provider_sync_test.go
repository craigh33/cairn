package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func checkSyncProviders(t *testing.T, want ...string) config.Settings {
	t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if got := cli.SyncProviders(prefs); !slices.Equal(got, want) || cli.ProviderSyncEnabled(prefs) != (len(want) > 0) {
		t.Fatalf("sync providers %v, want %v", got, want)
	}
	return prefs
}

func TestProviderSync(t *testing.T) {
	home, _ := switchHome(t)
	const original = `{"env":{"API_KEY":"SYNTHETIC_PRIVATE"}}`
	write(t, home, ".claude/settings.json", original)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "pond", "Use native plants"))[0]
	runProject(t, 0, "memory", "add", "token=SYNTHETIC_PRIVATE")
	n := privateVersion(t, id)
	var output bytes.Buffer
	cmd := cli.Command("test", &output, &output, switchStore, nil)
	cmd.SetArgs([]string{"sync", "--to", "claude,codex"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	preview := output.String()
	if strings.Contains(preview, "SYNTHETIC_PRIVATE") || strings.Contains(preview, n.Content) {
		t.Fatal("preview disclosed credentials or note text")
	}
	for _, want := range []string{"Preview only", "claude, codex", "1 to copy", "1 skipped", "every session, across projects"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("missing %q in preview", want)
		}
	}
	checkSyncProviders(t)
	checkFile(t, filepath.Join(home, ".claude/settings.json"), original)
	for _, path := range []string{".codex/hooks.json", filepath.Join(".cairn", n.Path)} {
		if _, err := os.Stat(filepath.Join(home, path)); !os.IsNotExist(err) {
			t.Fatal("preview wrote a file", path)
		}
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	checkSyncProviders(t, "claude", "codex")
	checkFile(t, filepath.Join(home, ".cairn", n.Path), n.Content)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	checkSyncProviders(t, "codex")
	if strings.TrimSpace(portableStart(t, "claude", startEvent)) != "{}" {
		t.Fatal("removed provider received memories")
	}
}

func TestProviderSyncPaths(t *testing.T) {
	_, db := portableStore(t)
	for id, path := range map[string]string{"first": "Choice.md", "second": "choice.md", "control": "control.md"} {
		n := models.Memory{Entry: models.Entry{
			ID: id, Kind: models.Note, Path: "personal/notes/" + path, Revision: 1, Updated: time.Now().UTC(),
			Source: models.Origin{Tool: "codex", Format: "markdown"},
		}, Content: id + " content"}
		if err := db.Save(t.Context(), []service.Change{{Memory: n}}); err != nil {
			t.Fatal(err)
		}
	}
	preview := runProject(t, 0, "sync", "--to", "codex")
	for _, want := range []string{"first", "second", "1 to copy", "2 skipped", "reimport"} {
		if !strings.Contains(preview, want) || strings.Contains(preview, "first content") {
			t.Fatal(preview)
		}
	}
	for range 2 {
		runProject(t, 0, "sync", "--to", "codex", "--apply")
		got := portableStart(t, "codex", startEvent)
		if !strings.Contains(got, "control content") || strings.Contains(got, "first content") ||
			strings.Contains(got, "second content") {
			t.Fatal("unexpected startup", got)
		}
	}
	if notes, err := db.ListAll(t.Context()); err != nil || len(notes) != 3 {
		t.Fatal("private notes changed", err)
	}
}

func TestProviderSyncIncomingPaths(t *testing.T) {
	other := privateHome(t)
	file := noteFile(t, other, "Choice.md", "Portable choice")
	incoming := save(t, "--from", "codex", "--file", file).IDs[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")

	home := privateHome(t)
	file = noteFile(t, home, "choice.md", "Private choice")
	local := save(t, "--from", "claude", "--file", file).IDs[0]
	control := noteFile(t, home, "project/choice.md", "Independent note")
	save(t, "--from", "claude", "--project", "garden", "--file", control)
	t.Setenv("CAIRN_ROOT", filepath.Join(other, ".cairn"))
	preview := runProject(t, 0, "sync", "--to", "codex")
	for _, want := range []string{local, incoming, "1 selected", "1 to copy", "2 skipped", "--keep-duplicates"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("missing %q in %s", want, preview)
		}
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	got := portableStart(t, "codex", startEvent)
	if !strings.Contains(got, "Independent note") || strings.Contains(got, "Private choice") ||
		strings.Contains(got, "Portable choice") {
		t.Fatal("unexpected initial delivery", got)
	}
	t.Run("update", func(t *testing.T) {
		t.Setenv("HOME", other)
		t.Setenv("USERPROFILE", other)
		runProject(t, 0, "memory", "update", "--revision", "1", incoming, "Updated choice")
		runProject(t, 0, "sync")
	})
	preview = runProject(t, 0, "sync", "--to", "codex")
	if strings.Count(preview, incoming) != 1 || strings.Count(preview, local) != 1 ||
		!strings.Contains(preview, "2 skipped") {
		t.Fatal("counted an incoming revision twice", preview)
	}
	renamed := filepath.Join(home, "different.md")
	if err := os.Rename(file, renamed); err != nil {
		t.Fatal(err)
	}
	saved := save(t, "--from", "claude", "--file", renamed, "--keep-duplicates")
	if saved.Saved != 1 || saved.IDs[0] == local || privateVersion(t, saved.IDs[0]).Content != "Private choice" {
		t.Fatal("did not preserve the renamed note")
	}
	approvedSource(t, "memory", "retire", local)
	runProject(t, 0, "sync")
	got = portableStart(t, "codex", startEvent)
	for _, want := range []string{"Independent note", "Private choice", "Updated choice"} {
		if !strings.Contains(got, want) {
			t.Fatal("missing note after recovery", want, got)
		}
	}
}

func TestProviderSyncPreview(t *testing.T) {
	home := privateHome(t)
	preview := runProject(t, 0, "sync", "--to", "codex")
	if !strings.Contains(preview, "Preview only") {
		t.Fatal("expected a preview")
	}
	for _, name := range []string{".cairn", ".local/state/cairn", ".codex/hooks.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("preview wrote", name)
		}
	}
}

func TestConnections(t *testing.T) {
	home := privateHome(t)
	const topic = ".claude/projects/garden/memory/style.md"
	write(t, home, topic, "Use native plants")
	preview := runProject(t, 0, "sync", "--to", "codex,claude")
	if !strings.Contains(preview, "Import Claude Code") || !strings.Contains(preview, "1 eligible") ||
		!strings.Contains(preview, "1 incoming before copying") {
		t.Fatal(preview)
	}
	prefs := checkSyncProviders(t)
	for _, name := range []string{".cairn", ".local/state/cairn", ".codex/hooks.json", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("preview wrote", name)
		}
	}
	p, err := cli.PrepareConnections(t.Context(), prefs, switchStore, []string{"codex", "claude"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, topic, "Use native flowers")
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("approved a changed topic")
	}
	checkSyncProviders(t)
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	prefs = checkSyncProviders(t, "codex", "claude")
	if !slices.Contains(prefs.Portable.Providers, "claude") ||
		!strings.Contains(portableStart(t, "codex", startEvent), "Use native flowers") {
		t.Fatal("did not connect in both directions")
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs = checkSyncProviders(t, "codex")
	if prefs.Portable.ImportsClaudeTopics() || !slices.Contains(prefs.Portable.Providers, "claude") {
		t.Fatal("still importing from a disconnected agent")
	}
}

func TestPrepareConnectionsNone(t *testing.T) {
	privateHome(t)
	runProject(t, 0, "sync", "--to", "none")
	if prefs := checkSyncProviders(t); prefs.Portable.Providers != nil {
		t.Fatal("preview completed setup")
	}
	runProject(t, 0, "sync", "--to", "none", "--apply")
	prefs := checkSyncProviders(t)
	if prefs.Portable.Providers == nil || len(prefs.Enabled()) != 0 || prefs.Portable.ImportsClaudeTopics() {
		t.Fatal("did not remember the standalone library")
	}
}

func TestPrepareConnections(t *testing.T) {
	home := privateHome(t)
	const topic = ".claude/projects/garden/memory/style.md"
	write(t, home, topic, "Use native plants")
	preview := runProject(t, 0, "sync", "--to", "codex,antigravity", "--claude-topics")
	if !strings.Contains(preview, "1 eligible") || !strings.Contains(preview, "Import Claude Code") {
		t.Fatal(preview)
	}
	checkSyncProviders(t)
	runProject(t, 0, "sync", "--to", "codex,antigravity", "--claude-topics", "--apply")
	checkSyncProviders(t, "codex", gravity)
	for _, recipient := range []struct{ tool, event string }{
		{"codex", startEvent},
		{gravity, `{"hookEventName":"SessionStart","conversationId":"top","rootConversationId":"top"}`},
	} {
		if got := portableStart(t, recipient.tool, recipient.event); strings.Count(got, "Use native plants") != 1 {
			t.Fatal("missing topic", recipient.tool)
		}
	}
	for _, file := range []string{".claude/settings.json", "AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(home, file)); !os.IsNotExist(err) {
			t.Fatal("unexpected write", file, err)
		}
	}
	runProject(t, 0, "sync", "--to", "codex,antigravity", "--claude-topics=false", "--apply")
	write(t, home, topic, "Use wild flowers")
	runRefresh(t)
	if strings.Contains(portableStart(t, "codex", startEvent), "Use wild flowers") {
		t.Fatal("imported while disabled")
	}
	preview = runProject(t, 0, "sync", "--to", "codex", "--claude-topics")
	if !strings.Contains(preview, "1 incoming") {
		t.Fatal(preview)
	}
	runProject(t, 0, "sync", "--to", "codex", "--claude-topics", "--apply")
	checkSyncProviders(t, "codex")
	if !strings.Contains(portableStart(t, "codex", startEvent), "Use wild flowers") {
		t.Fatal("missing edited topic")
	}
}

func TestPrepareConnectionsProjectAccess(t *testing.T) {
	t.Run("reset", func(t *testing.T) {
		_, repo := switchHome(t)
		runRefresh(t)
		runProject(t, 0, "switch", "claude", "--project", "garden", "--capture", "--apply")
		runProject(t, 0, "settings", "reset", "project")
		runProject(t, 0, "settings", "reset", "providers")
		runProject(t, 0, "memory", "add", "Use native plants")
		runProject(t, 0, "sync", "--to", "claude", "--claude-topics=false", "--apply")
		if !strings.Contains(portableStart(t, "claude", startEvent), "Use native plants") {
			t.Fatal("startup delivery failed")
		}
		runProject(t, 0, "settings", "set", "project", "garden="+repo)
		const prompt = "For this repo, always include test results."
		if got := submitPrompt(t, "claude", repo, prompt); got != "" {
			t.Fatal("sync reactivated capture", got)
		}
		runProject(t, 0, "settings", "set", "providers", "claude")
		if !strings.Contains(submitPrompt(t, "claude", repo, prompt), "private suggestion") {
			t.Fatal("explicit project provider did not resume capture")
		}
	})
	for name, active := range map[string]bool{"enabled": true, "disabled": false} {
		t.Run(name, func(t *testing.T) {
			home, repo := switchHome(t)
			runRefresh(t)
			runProject(t, 0, "switch", "claude", "--capture", "--apply")
			tools, flag := "claude", "--claude-topics=false"
			if !active {
				runProject(t, 0, "settings", "set", "providers", "codex")
				tools, flag = "codex", "--claude-topics"
			}
			runProject(t, 0, "sync", "--to", tools, flag, "--apply")
			const prompt = "For this repo, always include test results."
			got := submitPrompt(t, "claude", repo, prompt)
			if strings.Contains(got, "private suggestion") != active {
				t.Fatalf("capture changed after topic selection: %q", got)
			}
			write(t, home, ".claude/projects/demo/memory/style.md", "Prefer native plants")
			runRefresh(t)
			if strings.Contains(portableStart(t, tools, startEvent), "Prefer native plants") == active {
				t.Fatal("topic import did not follow its own selection")
			}
		})
	}
}

func TestPrepareConnectionsTopicChoice(t *testing.T) {
	home := privateHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--claude-topics=false", "--apply")
	runProject(t, 0, "settings", "set", "providers", "codex,claude")
	write(t, home, ".claude/projects/demo/memory/style.md", "Exclude this topic")
	runRefresh(t)
	if strings.Contains(portableStart(t, "codex", startEvent), "Exclude this topic") {
		t.Fatal("changing project providers enabled a disabled topic source")
	}
}

func TestConnectionsImportOnly(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "sync", "--to", "none", "--apply")
	prefs := checkSyncProviders(t)
	if !slices.Equal(prefs.Portable.Providers, []string{"claude", "codex"}) {
		t.Fatal("lost import-only source", prefs.Portable.Providers)
	}
}

func TestStartProviders(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	const topic = ".claude/projects/garden/memory/style.md"
	write(t, home, topic, "Use native plants")
	tools := []string{"codex"}
	prefs := cli.InitialPreferences(checkSyncProviders(t), tools, true, true)
	plan, err := cli.PrepareProviderSync(t.Context(), prefs, switchStore, tools)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, topic, "Use native flowers")
	if _, err = cli.StartProviders(t.Context(), prefs, switchStore, &plan); err == nil {
		t.Fatal("accepted changed sources")
	}
	if _, err = os.Stat(prefs.Config.Root); !os.IsNotExist(err) {
		t.Fatal("wrote settings without approval", err)
	}
	setup, err := cli.StartProviders(t.Context(), prefs, switchStore, nil)
	if err != nil || setup.ConnectionError != nil || setup.Offline || setup.Report.New != 1 ||
		!slices.Equal(setup.Menu.Settings.Enabled(), tools) {
		t.Fatal("private refresh failed", setup.Report, setup.ConnectionError, err)
	}
	checkSyncProviders(t)
	if _, err = os.Stat(filepath.Join(home, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("private import installed a hook", err)
	}
}

func TestStartProvidersOffline(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	ctx := t.Context()
	const topic = ".claude/projects/garden/memory/style.md"
	write(t, home, topic, "First decision")
	tools := []string{"codex"}
	prefs := cli.InitialPreferences(checkSyncProviders(t), tools, true, true)
	writes := 0
	open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if !cfg.ReadOnly {
			writes++
			if writes == 1 {
				return unavailable(ctx, cfg)
			}
		}
		return switchStore(ctx, cfg)
	}
	plan, err := cli.PrepareProviderSync(ctx, prefs, open, tools)
	if err != nil {
		t.Fatal(err)
	}
	setup, err := cli.StartProviders(ctx, prefs, open, &plan)
	if err != nil || !setup.Offline || !slices.Equal(setup.Menu.Settings.Enabled(), tools) {
		t.Fatal("lost the offline overview", err)
	}
	if writes != 1 || !errors.Is(setup.ConnectionError, repository.ErrDatabaseUnavailable) ||
		!strings.Contains(setup.ConnectionError.Error(), "review") {
		t.Fatal("expected a new review after a failed refresh", writes, setup.ConnectionError)
	}
	if _, err = os.Stat(filepath.Join(home, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("installed a hook without importing the reviewed source", err)
	}
	saved := checkSyncProviders(t)
	write(t, home, topic, "Updated decision")
	topics := true
	next, err := cli.PrepareConnections(ctx, saved, open, tools, &topics)
	if err != nil {
		t.Fatal(err)
	}
	if err = next.Apply(ctx, open); err != nil {
		t.Fatal(err)
	}
	checkSyncProviders(t, "codex")
	if got := portableStart(t, "codex", startEvent); !strings.Contains(got, "Updated decision") {
		t.Fatal("new review did not import and deliver the current source")
	}
}

func TestConnectionsBusy(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	ctx := t.Context()
	tools := []string{"codex"}
	prefs := cli.InitialPreferences(checkSyncProviders(t), tools, false, true)
	plan, err := cli.PrepareProviderSync(ctx, prefs, switchStore, tools)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, "refresh.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err = cli.StartProviders(ctx, prefs, switchStore, &plan); err == nil ||
		!strings.Contains(err.Error(), "review setup again") {
		t.Fatal("continued setup during a competing refresh", err)
	}
	saved := checkSyncProviders(t)
	if !slices.Equal(saved.Enabled(), tools) {
		t.Fatal("lost the saved import choices")
	}
	next, err := cli.PrepareConnections(ctx, saved, switchStore, tools, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = next.Apply(ctx, switchStore); err == nil || !strings.Contains(err.Error(), "review connections again") {
		t.Fatal("connected during a competing refresh", err)
	}
	checkSyncProviders(t)
	if _, err = os.Stat(filepath.Join(home, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("installed a hook while busy", err)
	}
}

func TestConnectionsInstallFailure(t *testing.T) {
	t.Run("first", func(t *testing.T) { checkFailedInstall(t, true) })
	t.Run("replacement", func(t *testing.T) { checkFailedInstall(t, false) })
}

func checkFailedInstall(t *testing.T, first bool) {
	t.Helper()
	home := privateHome(t)
	t.Chdir(home)
	ctx := t.Context()
	tools := []string{"codex"}
	if !first {
		runProject(t, 0, "sync", "--to", "claude", "--apply")
	}
	write(t, home, ".claude/projects/garden/memory/style.md", "Keep this topic")
	const hook = ".codex/hooks.json"
	const changed = `{"existing":true}`
	writes := 0
	open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if !cfg.ReadOnly {
			writes++
			// Neither a previous recipient nor the proposed one may see the new import.
			checkSyncProviders(t)
			if writes == 2 {
				write(t, home, hook, changed)
			}
		}
		return switchStore(ctx, cfg)
	}
	topics := true
	var issue error
	if first {
		prefs := cli.InitialPreferences(checkSyncProviders(t), tools, topics, true)
		plan, err := cli.PrepareProviderSync(ctx, prefs, switchStore, tools)
		if err != nil {
			t.Fatal(err)
		}
		setup, err := cli.StartProviders(ctx, prefs, open, &plan)
		if err != nil || setup.Report.New != 1 {
			t.Fatal("lost first refresh", err, setup.Report)
		}
		issue = setup.ConnectionError
	} else {
		plan, err := cli.PrepareConnections(ctx, checkSyncProviders(t, "claude"), switchStore, tools, &topics)
		if err != nil {
			t.Fatal(err)
		}
		issue = plan.Apply(ctx, open)
	}
	if issue == nil || !strings.Contains(issue.Error(), "review provider files") {
		t.Fatal("installed over a modified hook", issue)
	}
	checkFile(t, filepath.Join(home, hook), changed)
	checkSyncProviders(t)
}

func TestConnectionsInterrupted(t *testing.T) {
	home := privateHome(t)
	runProject(t, 0, "memory", "add", "Old note")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	write(t, home, ".claude/projects/garden/memory/style.md", "New topic")
	prefs := checkSyncProviders(t, "codex")
	p, err := cli.PrepareConnections(t.Context(), prefs, switchStore, []string{"claude"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnly := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if cfg.ReadOnly {
			return switchStore(ctx, cfg)
		}
		return unavailable(ctx, cfg)
	}
	if p.Apply(t.Context(), readOnly) == nil {
		t.Fatal("connected without a writable store")
	}
	checkSyncProviders(t)
	runRefresh(t)
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("an interrupted replacement left the old recipient active")
	}
}

func TestConnectionsReplacement(t *testing.T) {
	home := privateHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	write(t, home, ".claude/projects/garden/memory/style.md", "New topic")
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	checkSyncProviders(t, "claude")
	if !strings.Contains(startWithStore(t, "claude", unavailable), "New topic") ||
		startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("replacement delivered to the wrong provider")
	}
}

func TestConnectionsReceiveOnly(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, ".cairn/settings.toml", "version = 1\nproviders = ['codex']\n")
	write(t, home, ".claude/projects/garden/memory/style.md", "Unapproved topic")
	runRefresh(t)
	prefs := checkSyncProviders(t)
	p, err := cli.PrepareProviderSync(t.Context(), prefs, switchStore, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs = checkSyncProviders(t, "claude", "codex")
	if slices.Contains(prefs.Portable.Providers, "claude") ||
		strings.Contains(portableStart(t, "codex", startEvent), "Unapproved topic") {
		t.Fatal("widened an existing receive-only connection")
	}
}

func TestProviderSyncRevocation(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Original note"))[0]
	n := privateVersion(t, id)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	_ = portableStart(t, "codex", startEvent)
	runProject(t, 0, "sync", "--to", "none")
	prefs := checkSyncProviders(t, "codex")
	if got := cli.MemoryDeliveries(t.Context(), prefs, []models.Memory{n})[id]; !slices.Equal(
		got.Active,
		[]string{"codex"},
	) {
		t.Fatal("preview revoked the active delivery", got)
	}
	runProject(t, 0, "sync", "--to", "none", "--apply")
	checkSyncProviders(t)
	if strings.TrimSpace(portableStart(t, "codex", startEvent)) != "{}" {
		t.Fatal("revoked hook still delivered memories")
	}
	next := strings.Fields(runProject(t, 0, "memory", "add", "Later note"))[0]
	later := privateVersion(t, next)
	runRefresh(t)
	checkFile(t, filepath.Join(home, ".cairn", n.Path), n.Content)
	if _, err := os.Stat(filepath.Join(home, ".cairn", later.Path)); !os.IsNotExist(err) {
		t.Fatal("revoked sync published a new note")
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs = checkSyncProviders(t, "codex")
	checkFile(t, filepath.Join(home, ".cairn", later.Path), later.Content)
	got := cli.MemoryDeliveries(t.Context(), prefs, []models.Memory{n})[id]
	if !slices.Equal(got.Ready, []string{"codex"}) || len(got.Active) != 0 {
		t.Fatal("reapproval inherited an old receipt", got)
	}
}

func TestProviderSyncMissingDatabase(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, ".claude/projects/garden/memory/topic.md", "Private topic")
	runProject(t, 0, "memory", "add", "Personal note")
	runProject(t, 0, "filters", "codex", "--source", "claude", "--apply")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	before := startWithStore(t, "codex", switchStore)
	if !strings.Contains(before, "Personal note") || strings.Contains(before, "Private topic") {
		t.Fatal(before)
	}
	database := prefs.Config.Database
	if err := os.Rename(database, database+".old"); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "none", "--apply")
	if _, err := os.Stat(database); !os.IsNotExist(err) {
		t.Fatal("stop created a new database")
	}
	runProject(t, 0, "memory", "add", "Replacement note")
	checkSyncProviders(t)
	runProject(t, 1, "filters", "codex", "--pause", "--apply")
	if got := startWithStore(t, "codex", unavailable); got != "{}" {
		t.Fatal("replacement inherited access", got)
	}
	if err := os.Rename(database, database+".new"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(database+".old", database); err != nil {
		t.Fatal(err)
	}
	checkSyncProviders(t)
	if got := startWithStore(t, "codex", switchStore); got != "{}" {
		t.Fatal("restoring the database revived access", got)
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	for _, open := range []cli.OpenStore{switchStore, unavailable} {
		got := startWithStore(t, "codex", open)
		if !strings.Contains(got, "Personal note") || strings.Contains(got, "Private topic") {
			t.Fatal("reconnecting lost the filter", got)
		}
	}
}

func TestProviderSyncDrift(t *testing.T) {
	switchHome(t)
	prefs := checkSyncProviders(t)
	p, err := cli.PrepareProviderSync(t.Context(), prefs, switchStore, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("stale approval replaced a newer decision")
	}
	checkSyncProviders(t, "codex")
}

func TestProviderSyncRestore(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Keep a copy"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if !strings.Contains(portableStart(t, "codex", startEvent), "Keep a copy") {
		t.Fatal("missing initial delivery")
	}
	checkRestore := func() {
		t.Helper()
		runRefresh(t)
		prefs := checkSyncProviders(t)
		n := privateVersion(t, id)
		got := cli.MemoryDeliveries(t.Context(), prefs, []models.Memory{n})[id]
		if got.Copy != cli.CopyCurrent || len(got.Active)+len(got.Ready) != 0 ||
			strings.TrimSpace(portableStart(t, "codex", startEvent)) != "{}" {
			t.Fatal("restored library inherited local approval or receipts", got)
		}
	}
	root, backup := filepath.Join(home, ".cairn"), filepath.Join(home, "backup")
	if err := os.Rename(root, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(root, os.DirFS(backup)); err != nil {
		t.Fatal(err)
	}
	checkRestore()
	fresh := privateHome(t)
	t.Chdir(fresh)
	for _, dir := range []string{".cairn", ".codex"} {
		if err := os.CopyFS(filepath.Join(fresh, dir), os.DirFS(filepath.Join(home, dir))); err != nil {
			t.Fatal(err)
		}
	}
	checkRestore()
}

func TestProviderSyncInvalidSettings(t *testing.T) {
	home, _ := switchHome(t)
	const claude = `{"permissions":{"allow":[]}}`
	const codex = `{"hooks":{"SessionStart":{}},"custom":"SYNTHETIC_PRIVATE"}`
	write(t, home, ".claude/settings.json", claude)
	write(t, home, ".codex/hooks.json", codex)
	runProject(t, 1, "sync", "--to", "claude,codex", "--apply")
	checkFile(t, filepath.Join(home, ".claude/settings.json"), claude)
	checkFile(t, filepath.Join(home, ".codex/hooks.json"), codex)
	checkSyncProviders(t)
}

func TestReviewMemorySharing(t *testing.T) {
	switchHome(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	review, err := cli.ReviewMemorySharing(cfg)
	if err != nil || review.Enabled {
		t.Fatal("expected a private save", err)
	}
	runProject(t, 0, "sync", "--to", "local", "--apply")
	db, err := testStore(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = review.SyncAfterSave(t.Context(), cfg, db); !errors.Is(err, cli.ErrSharingChanged) {
		t.Fatal("used the new portable destination", err)
	}
	local, err := cli.ReviewMemorySharing(cfg)
	if err != nil || !local.Enabled || local.Recipients != "" {
		t.Fatal("expected local sync", err)
	}
	runProject(t, 0, "sync")
	if err = local.SyncAfterSave(t.Context(), cfg, db); err != nil {
		t.Fatal(err)
	}
}

func TestSyncAfterSave(t *testing.T) {
	home := privateHome(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = filepath.Join(home, "inspect.sqlite")
	db, err := testStore(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = cli.SyncAfterSave(t.Context(), cfg, db); err != nil {
		t.Fatal("inspection database required publication", err)
	}
	write(t, home, ".cairn/settings.toml", "invalid")
	if err = cli.SyncAfterSave(t.Context(), cfg, db); err != nil {
		t.Fatal("inspection database depended on active sync settings", err)
	}
}

func TestSyncAfterSaveMissingFile(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Current decision"))[0]
	execute(t, testStore, 0, "sync", "--to", "local", "--apply")
	note := privateVersion(t, id)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := testStore(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = os.Rename(filepath.Join(cfg.Root, note.Path), filepath.Join(home, "kept.md")); err != nil {
		t.Fatal(err)
	}
	err = cli.SyncAfterSave(t.Context(), cfg, db, note)
	if err == nil {
		t.Fatal("published a missing file")
	}
	msg := err.Error()
	if !strings.Contains(msg, note.Path) || !strings.Contains(msg, "source unavailable") ||
		strings.Contains(msg, "move") || strings.Contains(msg, home) {
		t.Fatal("expected the missing portable file", err)
	}
}

func TestLocalSync(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "pond", "Protect the pond"))[0]
	note := privateVersion(t, id)
	runProject(t, 0, "memory", "add", "token=SYNTHETIC_PRIVATE")
	preview := runProject(t, 0, "sync", "--to", "local")
	if !strings.Contains(preview, "1 eligible") || !strings.Contains(preview, "1 skipped") ||
		strings.Contains(preview, "SYNTHETIC_PRIVATE") {
		t.Fatal(preview)
	}
	path := filepath.Join(home, ".cairn", note.Path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("preview copied a note")
	}
	runProject(t, 0, "sync", "--to", "local", "--apply")
	checkFile(t, path, note.Content)
	for _, file := range []string{".cairn/local", ".codex/hooks.json", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(home, file)); !os.IsNotExist(err) {
			t.Fatal("unexpected installation", file, err)
		}
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Updated decision")
	checkFile(t, path, "Updated decision")
	runProject(t, 0, "sync")
	if got := runProject(
		t,
		0,
		"module",
		"list",
	); !strings.Contains(
		got,
		"local · writable · 2 notes · 1 in .cairn · auto",
	) {
		t.Fatal(got)
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Updated decision") {
		t.Fatal("approved recipient missing")
	}
	runProject(t, 0, "sync", "--to", "local", "--apply")
	if got := startWithStore(t, "codex", unavailable); got != "{}" {
		t.Fatal("stopped recipient still received notes", got)
	}
	runProject(t, 0, "sync", "--to", "none", "--apply")
	checkSyncProviders(t)
	runProject(t, 0, "memory", "update", "--revision", "2", id, "Private draft")
	runProject(t, 0, "sync")
	checkFile(t, path, "Updated decision")
}

func TestProviderSyncMissingCheckout(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Local note")
	runProject(t, 0, "filters", "codex", "--source", "claude", "--apply")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	root := filepath.Join(home, ".cairn")
	before := startWithStore(t, "codex", switchStore)
	if !strings.Contains(before, "Local note") {
		t.Fatal(before)
	}
	for _, apply := range []bool{false, true} {
		if err := os.Rename(root, root+".offline"); err != nil {
			t.Fatal(err)
		}
		runProject(t, 1, "sync", "--to", "claude", "--apply")
		runProject(t, 1, "sync", "--to", "none", "--claude-topics", "--apply")
		preview := execute(t, unavailable, 0, "sync", "--to", "none")
		if !strings.Contains(preview, "Stop delivery to codex") {
			t.Fatal(preview)
		}
		if apply {
			runProject(t, 0, "sync", "--to", "none", "--apply")
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("recreated the missing checkout")
		}
		if err := os.Rename(root+".offline", root); err != nil {
			t.Fatal(err)
		}
		got := startWithStore(t, "codex", switchStore)
		if !apply && got != before || apply && got != "{}" {
			t.Fatal("unexpected delivery", got)
		}
	}
	prefs := checkSyncProviders(t)
	_, filters, _ := cli.SyncSettings(prefs)
	if filters["codex"].Allows("claude", "", "") {
		t.Fatal("lost saved filter")
	}
}

func TestSummaryWithNames(t *testing.T) {
	privateHome(t)
	prefs := checkSyncProviders(t)
	plan, err := cli.PrepareProviderSync(t.Context(), prefs, switchStore, []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	summary := plan.SummaryWithNames(func(tools []string) string {
		for i := range tools {
			tools[i] = strings.ToUpper(tools[i])
		}
		return strings.Join(tools, ", ")
	})
	for _, want := range []string{"Sync to CODEX", "CODEX ·", "~/.codex/hooks.json", "cairn agent portable codex"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("missing %q in %s", want, summary)
		}
	}
	if !strings.Contains(plan.Summary(), "Sync to codex") {
		t.Fatal("display name changed the provider identifier")
	}
}
