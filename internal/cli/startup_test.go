package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

// Run successful handoff writes and startup checks without charging Git process
// startup to their deadlines. Timeout and cancellation tests use the real clock.
func handoffCommand(t *testing.T, open cli.OpenStore, args ...string) string {
	t.Helper()
	var out string
	synctest.Test(t, func(t *testing.T) {
		out = execute(t, open, 0, append([]string{"agent"}, args...)...)
	})
	return out
}

func TestRefreshOnStart(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runRefresh(t)
	preview := runProject(t, 0, "switch", "codex", "--on-start")
	if !strings.Contains(preview, "cairn agent session-start codex") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(repo, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("preview created hook")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if out := runProject(t, 0, "switch", "codex", "--on-start"); !strings.Contains(out, "No eligible changes") {
		t.Fatal(out)
	}
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Untrusted progress")
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	base := ".claude/projects/" + key + "/memory/"
	write(t, home, base+"current.md", "Migration uses cedar")
	write(t, home, ".claude/projects/other/memory/unrelated.md", "Migration uses oak")
	if out := runProject(t, 0, "agent", "session-start", "claude"); out != "" {
		t.Fatal("startup approval crossed agents")
	}
	if out := runProject(t, 0, "agent", "search", "migration"); strings.Contains(out, "cedar") {
		t.Fatal("unapproved refresh")
	}
	out := handoffCommand(t, switchStore, "session-start", "codex")
	if strings.Contains(out, "cedar") || strings.Contains(out, "Untrusted") ||
		!strings.Contains(out, "handoff is available") || strings.Count(out, "cairn agent search") != 1 {
		t.Fatal(out)
	}
	if out = runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, "cedar") {
		t.Fatal(out)
	}
	if r := runRefresh(t); r.New != 1 || r.Unchanged != 1 {
		t.Fatal("refreshed outside the project", r)
	}
	write(t, home, base+"current.md", "Migration uses pine")
	runProject(t, 0, "agent", "session-start", "codex")
	if out = runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, "pine") {
		t.Fatal(out)
	}
	write(t, home, base+"sensitive.md", "token=excluded")
	if out = runProject(
		t,
		0,
		"agent",
		"session-start",
		"codex",
	); !strings.Contains(out, "incomplete") ||
		strings.Contains(out, "excluded") {
		t.Fatal(out)
	}
	write(t, repo, "sub/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(repo, "sub"))
	if out = runProject(t, 0, "agent", "session-start", "codex"); out != "" {
		t.Fatal("nested repo received a notice")
	}
	runProject(t, 1, "agent", "handoff")
	t.Chdir(repo)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if out = runProject(t, 0, "agent", "session-start", "codex"); out != "" {
		t.Fatal("startup re-enabled silently")
	}
}

func TestRetainedHooks(t *testing.T) {
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	args := []string{"handoff", "reminders", "codex", "on"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	for _, choice := range []string{"claude:startup", "codex:capture"} {
		if preview := runProject(t, 0, "setup", choice); !strings.Contains(preview, "cairn agent session-end codex") {
			t.Fatal(preview)
		}
	}
	args[3] = "off"
	_, code, _ = strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	if preview := runProject(t, 0, "setup", "claude:startup"); strings.Contains(preview, "session-end") {
		t.Fatal(preview)
	}
}

func TestExistingProjectHook(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	const name = ".claude/settings.local.json"
	const original = `{"permissions": {"allow": []}}`
	write(t, repo, name, original)
	runProject(t, 1, "switch", "claude", "--on-start", "--apply")
	if raw, err := os.ReadFile(filepath.Join(repo, name)); err != nil || string(raw) != original {
		t.Fatal("overwrote settings", err)
	}
	runProject(t, 1, "agent", "handoff")
}

func TestHandoffNotice(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Private progress")
	if err := os.Symlink(home, filepath.Join(repo, "outside")); err != nil {
		t.Skip("requires symlinks")
	}
	out := handoffCommand(t, switchStore, "session-start", "codex")
	if !strings.Contains(out, "handoff is available") || !strings.Contains(out, "comparison unavailable") ||
		strings.Contains(out, "Private progress") || strings.Contains(out, "outside") || strings.Contains(out, home) {
		t.Fatal(out)
	}
	sourceGit(t, repo, "checkout", "--detach", "HEAD")
	if out = handoffCommand(t, switchStore, "session-start", "codex"); strings.Contains(out, "handoff") {
		t.Fatal(out)
	}
}

func TestSessionRespectsDeletedTopic(t *testing.T) {
	home, repo := switchHome(t)
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	path := ".claude/projects/" + key + "/memory/choice.md"
	write(t, home, path, "Use cedar")
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	var result struct {
		Notes []struct {
			ID string `json:"id"`
		} `json:"notes"`
	}
	search := runProject(t, 0, "agent", "search", "cedar")
	if json.Unmarshal([]byte(search), &result) != nil || len(result.Notes) != 1 {
		t.Fatal("expected one project memory")
	}
	if err := os.Remove(filepath.Join(home, path)); err != nil {
		t.Fatal(err)
	}
	offline := stalledSession(t, switchStore)
	if !strings.Contains(offline, "cairn agent search") || strings.Contains(offline, "cedar") {
		t.Fatal("offline source hid an eligible private copy or exposed its contents", offline)
	}
	runProject(t, 0, "memory", "delete", "--revision", "1", result.Notes[0].ID)
	deleted := stalledSession(t, switchStore)
	if !strings.Contains(deleted, "incomplete") || strings.Contains(deleted, "cairn agent search") {
		t.Fatal("a deleted private copy triggered a search hint after timeout", deleted)
	}
	write(t, home, path, "Use cedar")
	if out := runProject(t, 0, "agent", "session-start", "codex"); strings.TrimSpace(out) != "{}" {
		t.Fatal("an unchanged deleted topic triggered a notice", out)
	}
	write(t, home, path, "Use oak")
	if out := runProject(t, 0, "agent", "session-start", "codex"); !strings.Contains(out, "incomplete") {
		t.Fatal("source change requires review", out)
	}
	if out := runProject(t, 0, "agent", "search", "oak"); strings.Contains(out, "Use oak") {
		t.Fatal("startup restored a deleted topic")
	}
}

func TestSessionRespectsDeletedNote(t *testing.T) {
	home, _ := switchHome(t)
	root, moved := filepath.Join(home, ".cairn"), filepath.Join(home, "moved")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Use cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "memory", "delete", "--revision", "1", id)
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", moved)
	runProject(t, 0, "switch", "codex", "--project", "garden", "--on-start", "--apply")
	if out := runProject(t, 0, "agent", "session-start", "codex"); strings.TrimSpace(out) != "{}" {
		t.Fatal("deleted note triggered a startup notice", out)
	}
	write(t, moved, "projects/garden/notes/"+id+".md", "Use oak")
	out := runProject(t, 0, "agent", "session-start", "codex")
	if !strings.Contains(out, "incomplete") || strings.Contains(out, "cairn agent search") {
		t.Fatal("expected a review notice without a search hint", out)
	}
	runProject(t, 1, "memory", "show", id)
}

func TestSessionRevocationDuringRefresh(t *testing.T) {
	for _, change := range []string{"disconnect", "disable provider", "switch database", "disconnect during timeout"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			runRefresh(t)
			runProject(t, 0, "switch", "codex", "--capture", "--apply")
			submitPrompt(t, "codex", repo, "For this repo, always run tests.")
			runProject(t, 0, "preferences", "approve", suggestions(t).Items[0].ID, "1", "codex")
			runProject(t, 0, "agent", "remember", "Private project decision")
			handoffCommand(t, switchStore, "wrap-up", "0", "Private handoff")
			revoke := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
				switch change {
				case "disconnect", "disconnect during timeout":
					runProject(t, 0, "agent", "disconnect")
				case "disable provider":
					runProject(t, 0, "settings", "set", "providers", "claude")
				case "switch database":
					t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
				}
				return switchStore(ctx, cfg)
			}
			var out string
			if change == "disconnect during timeout" {
				out = stalledSession(t, revoke)
			} else {
				out = execute(t, revoke, 0, "agent", "session-start", "codex")
			}
			if strings.TrimSpace(out) != "{}" {
				t.Fatal("sent context after revocation", out)
			}
		})
	}
}

func stalledSession(t *testing.T, open cli.OpenStore) string {
	t.Helper()
	var out string
	synctest.Test(t, func(t *testing.T) {
		slowStore := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) != 2*time.Second {
				t.Fatal("expected a two-second startup deadline")
			}
			db, err := open(ctx, cfg)
			if err != nil {
				return nil, err
			}
			// Hold the only connection beyond the scan deadline, then let the
			// fresh reads proceed inside the command's two-second deadline.
			conn, err := db.DB.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(1600*time.Millisecond, func() {
				if err := conn.Close(); err != nil {
					t.Error(err)
				}
			})
			return db, nil
		}
		out = execute(t, slowStore, 0, "agent", "session-start", "codex")
	})
	return out
}

func TestSessionRefreshInterrupted(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	rules := suggestions(t)
	runProject(t, 0, "preferences", "approve", rules.Items[0].ID, "1", "codex")
	previous, readErr := cli.ReadHandoff(t.Context(), switchStore)
	if readErr != nil {
		t.Fatal(readErr)
	}
	handoffCommand(t, switchStore, "wrap-up", previous.Review, "Private progress")
	runProject(t, 0, "memory", "add", "Private personal decision")
	runProject(t, 0, "memory", "add", "--project", "other", "Private unrelated decision")
	runProject(t, 0, "memory", "add", "--project", rules.Project, "token=excluded")
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	write(t, home, ".claude/projects/"+key+"/memory/current.md", "Private cedar decision")
	empty := stalledSession(t, switchStore)
	if !strings.Contains(empty, "incomplete") || strings.Contains(empty, "cairn agent search") ||
		strings.Contains(empty, "Private") || strings.Contains(empty, "excluded") {
		t.Fatal(empty)
	}
	runProject(t, 0, "agent", "remember", "Private project decision")
	out := stalledSession(t, switchStore)
	if strings.Contains(out, "Private") || strings.Contains(out, "excluded") {
		t.Fatal("startup exposed private text", out)
	}
	for _, want := range []string{"incomplete", "cairn agent search", "handoff is available", "always run tests"} {
		if !strings.Contains(out, want) {
			t.Fatal(out)
		}
	}
	if r := runRefresh(t); r.New != 1 || r.Skipped != 0 {
		t.Fatal("full sync did not recover the interrupted import", r)
	}
	if r := runRefresh(t); r.New != 0 || r.Unchanged != 1 {
		t.Fatal("repeat sync changed the recovered note", r)
	}
	if got := runProject(t, 0, "agent", "search", "cedar"); !strings.Contains(got, "Private cedar decision") {
		t.Fatal(got)
	}
}
