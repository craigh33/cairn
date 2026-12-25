package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/service"
)

func TestProjectHandoff(t *testing.T) {
	switchHome(t)
	runRefresh(t)
	runProject(t, 1, "agent", "handoff")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	for _, invalid := range []string{"", "password=unsafe", "a\nb", strings.Repeat("a", 2049)} {
		runProject(t, 1, "agent", "wrap-up", "0", invalid)
	}
	const first = "Finish migration tests"
	if out := runProject(
		t,
		0,
		"agent",
		"wrap-up",
		"0",
		first,
	); strings.Contains(out, first) ||
		!strings.Contains(out, `"revision":1`) {
		t.Fatal(out)
	}
	if out := runProject(t, 0, "agent", "wrap-up", "1", first); !strings.Contains(out, "unchanged") {
		t.Fatal(out)
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if out := runProject(
		t,
		0,
		"agent",
		"handoff",
	); !strings.Contains(out, first) ||
		!strings.Contains(out, "unassigned") {
		t.Fatal(out)
	}
	if out := runProject(t, 0, "agent", "search", "migration"); strings.Contains(out, first) {
		t.Fatal("temporary progress became a note")
	}
	runProject(t, 1, "agent", "wrap-up", "0", "stale")
	runProject(t, 0, "agent", "wrap-up", "1", "Start integration tests")
	runProject(t, 1, "agent", "clear-handoff", "1")
	if out := runProject(
		t,
		0,
		"agent",
		"handoff",
	); strings.Contains(out, first) ||
		!strings.Contains(out, "integration") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "clear-handoff", "2")
	if out := runProject(
		t,
		0,
		"agent",
		"handoff",
	); !strings.Contains(out, `"revision":3`) ||
		!strings.Contains(out, "empty") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, "agent", "handoff")
}

func TestReadHandoff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	historyDrivers(t, func(t *testing.T, home string) {
		repo := filepath.Join(home, "garden")
		sourceGit(t, home, "init", "--template=", "-b", "feature/active", repo)
		sourceGit(t, repo, "commit", "--allow-empty", "-m", "base")
		t.Chdir(repo)
		write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex','claude']\n")
		execute(t, testStore, 0, "switch", "codex", "--on-start", "--apply")
		base := sourceGit(t, repo, "rev-parse", "HEAD")
		write(t, repo, "private.txt", "dirty")
		const next = "Run feature checks"
		execute(t, testStore, 0, "agent", "wrap-up", "0", next)
		ctx := t.Context()
		v, err := cli.ReadHandoff(ctx, testStore)
		if err != nil || v.Text != next || v.Branch != "feature/active" || v.Base != base || v.Warning != "" ||
			v.Revision != 1 {
			t.Fatal(v, err)
		}
		raw := execute(t, testStore, 0, "agent", "session-start", "codex")
		if !strings.Contains(raw, "handoff is available") || strings.Contains(raw, "stale") ||
			strings.Contains(raw, next) || strings.Contains(raw, base) ||
			strings.Contains(raw, v.Branch) || strings.Contains(raw, home) {
			t.Fatal(raw)
		}
		write(t, repo, "private.txt", "again")
		raw = execute(t, testStore, 0, "agent", "session-start", "codex")
		if !strings.Contains(raw, "stale") || strings.Contains(raw, "private.txt") || strings.Contains(raw, next) {
			t.Fatal(raw)
		}
		sourceGit(t, repo, "checkout", "-b", "hotfix")
		if got := execute(t, testStore, 0, "agent", "session-start", "codex"); strings.Contains(got, "handoff") {
			t.Fatal(got)
		}
		execute(t, testStore, 0, "agent", "wrap-up", "0", "Run hotfix checks")
		sourceGit(t, repo, "checkout", "feature/active")
		sourceGit(t, repo, "commit", "--allow-empty", "-m", "change")
		v, err = cli.ReadHandoff(ctx, testStore)
		if err != nil || v.Text != next || !v.Stale || v.Base != base || v.Commit == base ||
			!strings.Contains(v.Warning, "commit changed") {
			t.Fatal(v, err)
		}
		execute(t, testStore, 0, "agent", "clear-handoff", "1")
		execute(t, testStore, 1, "agent", "wrap-up", "1", "Stale draft")
		sourceGit(t, repo, "checkout", "hotfix")
		got := execute(t, testStore, 0, "agent", "handoff")
		if !strings.Contains(got, "Run hotfix checks") || strings.Contains(got, next) {
			t.Fatal(got)
		}
	})
}

func TestHandoffReview(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	var current cli.BranchHandoff
	raw := runProject(t, 0, "agent", "handoff")
	if err := json.Unmarshal([]byte(raw), &current); err != nil || current.Review == "" {
		t.Fatal(raw, err)
	}
	write(t, repo, "task.md", "new work")
	runProject(t, 1, "agent", "wrap-up", current.Review, "Stale first step")
	raw = runProject(t, 0, "agent", "handoff")
	if err := json.Unmarshal([]byte(raw), &current); err != nil || current.Revision != 0 {
		t.Fatal(raw, err)
	}
	runProject(t, 0, "agent", "wrap-up", current.Review, "Main step")
	runProject(t, 1, "agent", "clear-handoff", current.Review)
	raw = runProject(t, 0, "agent", "handoff")
	if err := json.Unmarshal([]byte(raw), &current); err != nil {
		t.Fatal(err)
	}
	write(t, repo, "task.md", "changed work")
	runProject(t, 1, "agent", "clear-handoff", current.Review)
	runProject(t, 1, "agent", "wrap-up", current.Review, "Stale edit")
	write(t, repo, "task.md", "new work")
	sourceGit(t, repo, "checkout", "-b", "hotfix")
	runProject(t, 0, "agent", "wrap-up", "0", "Hotfix step")
	runProject(t, 1, "agent", "clear-handoff", current.Review)
	runProject(t, 1, "agent", "wrap-up", current.Review, "Wrong branch")
	if got := runProject(t, 0, "agent", "handoff"); !strings.Contains(got, "Hotfix step") {
		t.Fatal(got)
	}
	sourceGit(t, repo, "checkout", "main")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "advance")
	runProject(t, 1, "agent", "clear-handoff", current.Review)
	raw = runProject(t, 0, "agent", "handoff")
	if err := json.Unmarshal([]byte(raw), &current); err != nil || !strings.Contains(raw, "Main step") {
		t.Fatal(raw, err)
	}
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	runProject(t, 1, "agent", "clear-handoff", current.Review)
	runProject(t, 1, "agent", "wrap-up", current.Review, "Stale edit")
	var renewed cli.BranchHandoff
	raw = runProject(t, 0, "agent", "handoff")
	if err := json.Unmarshal([]byte(raw), &renewed); err != nil || renewed.Text != "Main step" ||
		renewed.Revision != current.Revision || renewed.Review == current.Review {
		t.Fatal(raw, err)
	}
	runProject(t, 0, "agent", "clear-handoff", renewed.Review)
}

func TestHandoffChange(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	runProject(t, 0, "agent", "wrap-up", "0", "Old step")
	ctx := t.Context()
	v, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Prepare(cli.HandoffDraft{Decision: "Keep current"}); err == nil {
		t.Fatal("accepted blank next step")
	}
	draft := cli.HandoffDraft{Decision: "Keep current", Remaining: "Check state", Next: "Run tests"}
	change, err := v.Prepare(draft)
	if err != nil || !strings.Contains(change.Summary(), draft.Next) {
		t.Fatal(change.Summary(), err)
	}
	if got := runProject(t, 0, "agent", "handoff"); !strings.Contains(got, "Old step") {
		t.Fatal("preview replaced a handoff")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if change.Apply(cancelled, switchStore) == nil {
		t.Fatal("applied cancelled change")
	}
	write(t, repo, "drift", "changed")
	if change.Apply(ctx, switchStore) == nil {
		t.Fatal("applied after a tree change")
	}
	if err = os.Remove(filepath.Join(repo, "drift")); err != nil {
		t.Fatal(err)
	}
	interrupted := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		sourceGit(t, repo, "checkout", "-b", "replacement")
		return switchStore(ctx, cfg)
	}
	if change.Apply(ctx, interrupted) == nil {
		t.Fatal("applied on another branch")
	}
	sourceGit(t, repo, "checkout", "main")
	if err = change.Apply(ctx, switchStore); err != nil {
		t.Fatal(err)
	}
	if change.Apply(ctx, switchStore) == nil {
		t.Fatal("reused stale review")
	}
	got := runProject(t, 0, "agent", "handoff")
	for _, part := range []string{draft.Decision, draft.Remaining, draft.Next} {
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	v, err = cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	removal, err := v.PrepareClear()
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "disconnect")
	if removal.Apply(ctx, switchStore) == nil {
		t.Fatal("cleared a disconnected handoff")
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if key, keyErr := cli.HandoffKey(ctx); keyErr != nil || key != v.Key() {
		t.Fatal("handoff key changed after reconnect", keyErr)
	}
	if removal.Apply(ctx, switchStore) == nil {
		t.Fatal("reused a review after reconnect")
	}
}

func TestReadLegacyHandoff(t *testing.T) {
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	t.Run("without Git", func(t *testing.T) {
		t.Setenv("PATH", "")
		runProject(t, 0, "agent", "wrap-up", "0", "Unassigned progress")
	})
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "recall", "*.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing approval", err)
	}
	access, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db, err := switchStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = db.SaveHandoff(ctx, string(access), service.Handoff{Revision: 1, Text: "Earlier progress"}); err != nil {
		t.Fatal(err)
	}
	legacy := "recall/" + filepath.Base(files[0])
	if err = db.SaveHandoff(ctx, legacy, service.Handoff{Revision: 1, Text: "Original progress"}); err != nil {
		t.Fatal(err)
	}
	v, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || v.Text != "" || !v.HasLegacy || v.Revision != 0 {
		t.Fatal(v, err)
	}
	original, err := v.ReadLegacyHandoff(ctx, switchStore)
	if err != nil || !strings.Contains(original, "Earlier progress") ||
		!strings.Contains(original, "Original progress") ||
		!strings.Contains(original, "Unassigned progress") {
		t.Fatal(original, err)
	}
	if strings.Contains(runProject(t, 0, "agent", "session-start", "codex"), "handoff") ||
		strings.Contains(runProject(t, 0, "agent", "handoff"), "progress") {
		t.Fatal("disclosed an unassigned handoff")
	}
	runProject(t, 0, "agent", "disconnect")
	if text, readErr := v.ReadLegacyHandoff(ctx, switchStore); readErr == nil || text != "" {
		t.Fatal("legacy review after disconnect")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if text, readErr := v.ReadLegacyHandoff(ctx, switchStore); readErr == nil || text != "" {
		t.Fatal("reused a legacy review after reconnect")
	}
	v, err = cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	if text, readErr := v.ReadLegacyHandoff(ctx, switchStore); readErr != nil || text != original {
		t.Fatal(text, readErr)
	}
}

func TestHandoffKey(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	runProject(t, 0, "agent", "wrap-up", "0", "Private step")
	ctx := t.Context()
	key, err := cli.HandoffKey(ctx)
	if err != nil || key == "" {
		t.Fatal(err)
	}
	sourceGit(t, repo, "branch", "-m", "renamed")
	if next, keyErr := cli.HandoffKey(ctx); keyErr != nil || next == key || next == "" {
		t.Fatal("reused branch key", keyErr)
	}
	if got := runProject(t, 0, "agent", "handoff"); strings.Contains(got, "Private step") {
		t.Fatal("followed a rename")
	}
	sourceGit(t, repo, "checkout", "--detach", "HEAD")
	if _, err = cli.HandoffKey(ctx); err == nil {
		t.Fatal("key for detached HEAD")
	}
	runProject(t, 1, "agent", "wrap-up", "0", "Detached")
	if got := runProject(
		t,
		0,
		"agent",
		"handoff",
	); !strings.Contains(got, "unavailable") ||
		strings.Contains(got, "Private step") {
		t.Fatal(got)
	}
	t.Setenv("PATH", "")
	if got := runProject(t, 0, "agent", "session-start", "codex"); strings.Contains(got, "handoff") {
		t.Fatal(got)
	}
	if got := runProject(
		t,
		0,
		"agent",
		"handoff",
	); !strings.Contains(got, "unassigned") ||
		strings.Contains(got, "Private step") {
		t.Fatal(got)
	}
}
