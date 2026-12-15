package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestRefreshOnStart(t *testing.T) {
	home, repo := switchHome(t)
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
	runProject(t, 0, "agent", "wrap-up", "0", "Untrusted progress")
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
	out := runProject(t, 0, "agent", "session-start", "codex")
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
	runProject(t, 0, "memory", "delete", "--revision", "1", result.Notes[0].ID)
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

func TestSessionRevocationDuringRefresh(t *testing.T) {
	for _, change := range []string{"disconnect", "disable provider", "switch database"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			runRefresh(t)
			runProject(t, 0, "switch", "codex", "--capture", "--apply")
			submitPrompt(t, "codex", repo, "For this repo, always run tests.")
			runProject(t, 0, "preferences", "approve", suggestions(t).Items[0].ID, "1", "codex")
			runProject(t, 0, "agent", "remember", "Private project decision")
			runProject(t, 0, "agent", "wrap-up", "0", "Private handoff")
			revoke := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
				switch change {
				case "disconnect":
					runProject(t, 0, "agent", "disconnect")
				case "disable provider":
					runProject(t, 0, "settings", "set", "providers", "claude")
				case "switch database":
					t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
				}
				return switchStore(ctx, cfg)
			}
			out := execute(t, revoke, 0, "agent", "session-start", "codex")
			if strings.TrimSpace(out) != "{}" {
				t.Fatal("sent context after revocation", out)
			}
		})
	}
}

func TestSessionRefreshInterrupted(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	runProject(t, 0, "preferences", "approve", suggestions(t).Items[0].ID, "1", "codex")
	runProject(t, 0, "agent", "wrap-up", "0", "Private progress")
	// Interrupt comparison after the library read without relying on wall-clock timing.
	interrupt := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		db, err := switchStore(ctx, cfg)
		if err != nil {
			return nil, err
		}
		if _, err = db.DB.ExecContext(ctx, `INSERT INTO cairn_memory_history
 (channel,checkout,id,version,deleted,accepted,payload)
 VALUES('claude','fixture','broken',1,1,'','invalid') ON CONFLICT DO NOTHING`); err != nil {
			t.Fatal(err)
		}
		return db, nil
	}
	empty := execute(t, interrupt, 0, "agent", "session-start", "codex")
	if !strings.Contains(empty, "incomplete") || strings.Contains(empty, "cairn agent search") {
		t.Fatal(empty)
	}
	runProject(t, 0, "agent", "remember", "Private project decision")
	out := execute(t, interrupt, 0, "agent", "session-start", "codex")
	for _, want := range []string{"incomplete", "cairn agent search", "handoff is available", "always run tests"} {
		if !strings.Contains(out, want) || strings.Contains(out, "Private") {
			t.Fatal(out)
		}
	}
}
