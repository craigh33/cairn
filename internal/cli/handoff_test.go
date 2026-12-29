package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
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
		ctx := t.Context()
		v, err := cli.ReadHandoff(ctx, testStore)
		if err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "agent", "wrap-up", v.Review, next)
		v, err = cli.ReadHandoff(ctx, testStore)
		if err != nil || v.Text != next || v.Branch != "feature/active" || v.Base != base || v.Stale ||
			v.Revision != 1 {
			t.Fatal(v, err)
		}
		raw := execute(t, testStore, 0, "agent", "session-start", "codex")
		if !strings.Contains(raw, "handoff is available") || strings.Contains(raw, "stale") ||
			strings.Contains(raw, next) || strings.Contains(raw, base) ||
			strings.Contains(raw, v.Branch) || strings.Contains(raw, home) {
			t.Fatal(raw)
		}
		sourceGit(t, repo, "checkout", "-b", "hotfix")
		if got := execute(t, testStore, 0, "agent", "session-start", "codex"); strings.Contains(got, "handoff") {
			t.Fatal(got)
		}
		v, err = cli.ReadHandoff(ctx, testStore)
		if err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "agent", "wrap-up", v.Review, "Run hotfix checks")
		sourceGit(t, repo, "checkout", "feature/active")
		sourceGit(t, repo, "commit", "--allow-empty", "-m", "change")
		v, err = cli.ReadHandoff(ctx, testStore)
		if err != nil || v.Text != next || !v.Stale || v.Base != base || v.Commit == base ||
			!strings.Contains(v.Warning, "commit changed") {
			t.Fatal(v, err)
		}
		execute(t, testStore, 0, "agent", "clear-handoff", v.Review)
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
	runProject(t, 1, "agent", "wrap-up", "0", "Wrong branch")
	hotfix, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", hotfix.Review, "Hotfix step")
	runProject(t, 1, "agent", "clear-handoff", "1")
	runProject(t, 1, "agent", "wrap-up", "1", "Wrong branch")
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

func TestHandoffReviewLabels(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	view, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "setup", "codex:startup", "--project", "orchard", "--apply")
	runProject(t, 0, "agent", "disconnect")
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "settings", "set", "project", "garden="+repo)
	runProject(t, 1, "agent", "wrap-up", view.Review, "Stale edit")
	runProject(t, 0, "setup", "codex:startup", "--apply")
	runProject(t, 1, "agent", "wrap-up", view.Review, "Stale edit")
	current, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || current.Key() != view.Key() {
		t.Fatal("lost branch handoff", err)
	}
	runProject(t, 0, "agent", "wrap-up", current.Review, "Fresh edit")
}

func TestHandoffTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX Git stub")
	}
	home, main := projectHome(t)
	repo := filepath.Join(home, "linked")
	sourceGit(t, main, "worktree", "add", "-b", "feature", repo)
	t.Chdir(repo)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	ctx := t.Context()
	before, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", before.Review, "Keep this step")
	sourceGit(t, repo, "branch", "other")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", git)
	bin := t.TempDir()
	t.Setenv("PROBES", filepath.Join(bin, "probes"))
	const script = `#!/bin/sh
case "$*" in
  *ls-files*)
    if [ "$CHECK" = switch ]; then
      "$REAL_GIT" symbolic-ref HEAD refs/heads/other || exit 1
    elif [ "$CHECK" = grant ] || [ "$CHECK" = slow ]; then
      : > "$PROBES.$CHECK"
    fi ;;
  *--absolute-git-dir*)
    if [ "$CHECK" = grant ] && [ -f "$PROBES.grant" ]; then
      printf x >> "$PROBES.grant"
      if [ "$(cat "$PROBES.grant")" = xx ]; then
        "$REAL_GIT" symbolic-ref HEAD refs/heads/other || exit 1
      fi
    elif [ "$CHECK" = slow ] && [ -f "$PROBES.slow" ]; then
      sleep 0.35
    fi ;;
  *--git-common-dir*)
    if [ "$CHECK" = reflog ] && [ "$(cat "$PROBES")" = xxx ]; then
      "$REAL_GIT" symbolic-ref HEAD refs/heads/other || exit 1
    fi ;;
  *symbolic-ref*)
    printf x >> "$PROBES"
    case "$CHECK:$(cat "$PROBES")" in
      once:x|startup:x|timeout:xx*) exec sleep 10 ;;
      edit:xx) echo changed > task.md ;;
      late:xxx) echo changed > task.md; exec sleep 10 ;;
      slow:xxx) sleep 0.55 ;;
    esac ;;
esac
exec "$REAL_GIT" "$@"
`
	if err = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin+":"+path)
	t.Setenv("CHECK", "once")
	view, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || view.Text != "Keep this step" {
		t.Fatal("transient branch timeout", err)
	}
	t.Setenv("CHECK", "timeout")
	write(t, bin, "probes", "")
	if _, err = cli.ReadHandoff(
		ctx,
		switchStore,
	); err == nil ||
		!strings.Contains(err.Error(), "branch check timed out") {
		t.Fatal("expected a timeout on final verification", err)
	}
	t.Setenv("CHECK", "startup")
	write(t, bin, "probes", "")
	if got := runProject(t, 0, "agent", "session-start", "codex"); strings.Contains(got, "handoff") {
		t.Fatal("offered an unverified handoff")
	}
	if probes, readErr := os.ReadFile(os.Getenv("PROBES")); readErr != nil || string(probes) != "x" {
		t.Fatal("startup retried the branch check", readErr)
	}
	for _, check := range []string{"edit", "late"} {
		t.Setenv("CHECK", check)
		write(t, bin, "probes", "")
		runProject(t, 1, "agent", "clear-handoff", view.Review)
		if err = os.Remove(filepath.Join(repo, "task.md")); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		check string
		args  []string
	}{
		{"switch", []string{"agent", "wrap-up", view.Review, "Wrong branch"}},
		{"grant", []string{"agent", "clear-handoff", view.Review}},
		{"reflog", []string{"agent", "clear-handoff", view.Review}},
	} {
		write(t, bin, "probes", "")
		t.Setenv("CHECK", tc.check)
		t.Setenv("PATH", bin+":"+path)
		runProject(t, 1, tc.args...)
		t.Setenv("PATH", path)
		if sourceGit(t, repo, "branch", "--show-current") != "other" {
			t.Fatal("expected a branch switch during", tc.check)
		}
		sourceGit(t, repo, "checkout", "feature")
	}
	saved, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || saved.Text != view.Text || saved.Revision != view.Revision {
		t.Fatal("changed the reviewed handoff", err)
	}
	t.Setenv("PATH", bin+":"+path)
	t.Setenv("CHECK", "slow")
	write(t, bin, "probes", "")
	runProject(t, 0, "agent", "clear-handoff", saved.Review)
}

func TestHandoffTargetDisconnect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX Git stub")
	}
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	generations, err := filepath.Glob(filepath.Join(home, ".local", "state", "cairn", "checkouts", "*.generation"))
	if err != nil || len(generations) != 1 {
		t.Fatal("missing checkout generation", err)
	}
	ctx := t.Context()
	view, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PROBES", filepath.Join(bin, "probes"))
	t.Setenv("REAL_GIT", git)
	t.Setenv("GENERATION", generations[0])
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	const script = `#!/bin/sh
case "$*" in
  *symbolic-ref*)
    printf x >> "$PROBES"
    if [ "$(cat "$PROBES")" = xxx ]; then
      printf %s 96032968-7473-40ac-8672-3c521389f48b > "$GENERATION"
    fi ;;
esac
exec "$REAL_GIT" "$@"
`
	if err = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "agent", "wrap-up", view.Review, "Stale step")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if after, readErr := cli.ReadHandoff(ctx, switchStore); readErr != nil || after.Revision != view.Revision {
		t.Fatal("changed handoff after disconnect", readErr)
	}
}

func TestHandoffSymlink(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	write(t, repo, "one", "first")
	write(t, repo, "two", "second")
	name := filepath.Join(repo, "guide")
	if err := os.Symlink("one", name); err != nil {
		t.Skip("requires symlinks")
	}
	sourceGit(t, repo, "add", "one", "two", "guide")
	sourceGit(t, repo, "commit", "-m", "guide")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	view, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Review == "" {
		t.Fatal(view.Warning, err)
	}
	runProject(t, 0, "agent", "wrap-up", view.Review, "Check the guide")
	view, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Review == "" || view.Stale {
		t.Fatal(view.Warning, err)
	}
	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink("two", name); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "agent", "clear-handoff", view.Review)
	next, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || next.Review == "" || !next.Stale || next.Text != "Check the guide" {
		t.Fatal(next.Warning, err)
	}
	runProject(t, 0, "agent", "clear-handoff", next.Review)
}

func TestHandoffSubmodule(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	view, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", view.Review, "Run checks")
	lib := filepath.Join(home, "library")
	sourceGit(t, home, "init", "--template=", "-b", "main", lib)
	write(t, lib, "hello.txt", "hello")
	sourceGit(t, lib, "add", "hello.txt")
	sourceGit(t, lib, "commit", "-m", "source")
	sourceGit(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", lib, "deps")
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "dependency")
	if got := sourceGit(t, repo, "status", "--porcelain"); got != "" {
		t.Fatal(got)
	}
	view, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Review == "" || view.Text != "Run checks" {
		t.Fatal(view, err)
	}
	runProject(t, 0, "agent", "wrap-up", view.Review, "Check dependency")
	view, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Stale || view.Review == "" {
		t.Fatal(view, err)
	}
	write(t, repo, "deps/hello.txt", "other")
	runProject(t, 1, "agent", "clear-handoff", view.Review)
	sourceGit(t, repo, "-C", "deps", "restore", "hello.txt")
	sourceGit(t, repo, "submodule", "deinit", "--", "deps")
	empty, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || empty.Review == "" || empty.Review == view.Review || empty.Text != "Check dependency" {
		t.Fatal(empty, err)
	}
	write(t, repo, "deps/extra", "local file")
	blocked, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || !strings.Contains(blocked.Warning, "submodule \"deps\"") ||
		blocked.Review != "" || blocked.CanSave || blocked.Text != empty.Text {
		t.Fatal(blocked, err)
	}
	runProject(t, 1, "agent", "clear-handoff", empty.Review)
	if err = os.Remove(filepath.Join(repo, "deps", "extra")); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "clear-handoff", empty.Review)
}

func TestHandoffTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX Git stub")
	}
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", git)
	bin := t.TempDir()
	const script = `#!/bin/sh
case "$*" in
  *ls-files*)
    case "$CHECK" in
      slow) sleep 0.35 ;;
      timeout) exec sleep 10 ;;
      unavailable) exit 1 ;;
    esac ;;
esac
exec "$REAL_GIT" "$@"
`
	if err = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CHECK", "slow")
	view, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Review == "" || !view.CanSave || strings.Contains(view.Warning, "worktree") {
		t.Fatal(view, err)
	}
	t.Setenv("CHECK", "")
	runProject(t, 0, "agent", "wrap-up", view.Review, "First step")
	view, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHECK", "slow")
	if raw := runProject(t, 0, "agent", "session-start", "codex"); !strings.Contains(raw, "unavailable") {
		t.Fatal("startup retried the comparison", raw)
	}
	runProject(t, 0, "agent", "wrap-up", view.Review, "Second step")
	view, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || view.Text != "Second step" {
		t.Fatal(view, err)
	}
	write(t, repo, "change", "edit")
	runProject(t, 1, "agent", "wrap-up", view.Review, "Stale step")
	if err = os.Remove(filepath.Join(repo, "change")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHECK", "unavailable")
	blocked, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || !strings.Contains(blocked.Warning, "worktree comparison unavailable") ||
		!blocked.Uncertain || blocked.CanSave || blocked.Review != "" ||
		blocked.Stale || blocked.Text != "Second step" || blocked.Revision != view.Revision {
		t.Fatal(blocked, err)
	}
	if _, err = blocked.Prepare(cli.HandoffDraft{Next: "Unexpected"}); err == nil {
		t.Fatal("prepared a draft without a comparison")
	}
	if _, err = blocked.PrepareClear(); err == nil {
		t.Fatal("prepared a deletion without a comparison")
	}
	change, err := view.PrepareClear()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHECK", "timeout")
	if _, err = change.Apply(
		t.Context(),
		switchStore,
	); err == nil ||
		!strings.Contains(err.Error(), "worktree check timed out") {
		t.Fatal("expected a timeout", err)
	}
	t.Setenv("CHECK", "slow")
	runProject(t, 0, "agent", "clear-handoff", view.Review)
}

func TestHandoffSave(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	args := []string{"handoff", "reminders", "codex", "on"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	event, err := json.Marshal(map[string]string{"cwd": repo, "hook_event_name": "SessionEnd"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var output bytes.Buffer
	cmd := cli.Command("test", &output, &output, nil, nil)
	cmd.SetArgs([]string{"agent", "session-end", "codex"})
	cmd.SetIn(bytes.NewReader(event))
	if err = cmd.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}
	prefs, err := config.ReadSettings("")
	if err != nil || !cli.HandoffReminder(ctx, prefs) {
		t.Fatal("missing reminder", err)
	}
	view, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, "handoff-reminder.lock")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"saved", "cleared"} {
		v, readErr := cli.ReadHandoff(ctx, switchStore)
		if readErr != nil {
			t.Fatal(readErr)
		}
		change := []string{"agent", "clear-handoff", v.Review}
		if want == "saved" {
			change = []string{"agent", "wrap-up", v.Review, "Next step"}
		}
		raw := runProject(t, 0, change...)
		var got cli.BranchHandoff
		if err = json.Unmarshal([]byte(raw), &got); err != nil || got.Status != want ||
			got.Revision != v.Revision+1 || !strings.Contains(got.Warning, "Dismiss reminder") {
			t.Fatal(got, err)
		}
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	if !cli.HandoffReminder(ctx, prefs) || cli.DismissHandoffReminder(ctx, prefs, view) != nil ||
		cli.HandoffReminder(ctx, prefs) {
		t.Fatal("could not dismiss reminder independently")
	}
	v, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || v.Revision != 2 || v.Text != "" {
		t.Fatal(v, err)
	}
}

func TestHandoffChange(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	before, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", before.Review, "Old step")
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
	if _, err = change.Apply(cancelled, switchStore); err == nil {
		t.Fatal("applied cancelled change")
	}
	write(t, repo, "drift", "changed")
	if _, err = change.Apply(ctx, switchStore); err == nil {
		t.Fatal("applied after a tree change")
	}
	if err = os.Remove(filepath.Join(repo, "drift")); err != nil {
		t.Fatal(err)
	}
	interrupted := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		sourceGit(t, repo, "checkout", "-b", "replacement")
		return switchStore(ctx, cfg)
	}
	if _, err = change.Apply(ctx, interrupted); err == nil {
		t.Fatal("applied on another branch")
	}
	sourceGit(t, repo, "checkout", "main")
	if _, err = change.Apply(ctx, switchStore); err != nil {
		t.Fatal(err)
	}
	if _, err = change.Apply(ctx, switchStore); err == nil {
		t.Fatal("reused stale review")
	}
	got := runProject(t, 0, "agent", "handoff")
	if !strings.Contains(got, draft.Decision) || !strings.Contains(got, draft.Remaining) ||
		!strings.Contains(got, draft.Next) {
		t.Fatal(got)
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
	if _, err = removal.Apply(ctx, switchStore); err == nil {
		t.Fatal("cleared a disconnected handoff")
	}
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if key, keyErr := cli.HandoffKey(ctx); keyErr != nil || key != v.Key() {
		t.Fatal("handoff key changed after reconnect", keyErr)
	}
	if _, err = removal.Apply(ctx, switchStore); err == nil {
		t.Fatal("reused a review after reconnect")
	}
}

func TestEarlierHandoffRead(t *testing.T) {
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
	if err != nil || v.Text != "" || len(v.Earlier) != 3 || v.Revision != 0 {
		t.Fatal(v, err)
	}
	for i, want := range []string{"Earlier progress", "Original progress", "Unassigned progress"} {
		if got, readErr := v.Earlier[i].Read(ctx, switchStore); readErr != nil || got != want {
			t.Fatal(got, readErr)
		}
	}
	if strings.Contains(runProject(t, 0, "agent", "session-start", "codex"), "handoff") ||
		strings.Contains(runProject(t, 0, "agent", "handoff"), "progress") {
		t.Fatal("disclosed an unassigned handoff")
	}
	runProject(t, 0, "agent", "disconnect")
	if text, readErr := v.Earlier[0].Read(ctx, switchStore); readErr == nil || text != "" {
		t.Fatal("legacy review after disconnect")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if text, readErr := v.Earlier[0].Read(ctx, switchStore); readErr == nil || text != "" {
		t.Fatal("reused a legacy review after reconnect")
	}
	if v.Earlier[0].Clear(ctx, switchStore) == nil {
		t.Fatal("cleared earlier handoff after reconnect")
	}
}

func TestEarlierHandoffClear(t *testing.T) {
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	ctx := t.Context()
	t.Run("unassigned", func(t *testing.T) {
		t.Setenv("PATH", "")
		runProject(t, 0, "agent", "wrap-up", "0", "Unassigned progress")
	})
	v, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || len(v.Earlier) != 1 {
		t.Fatal(v, err)
	}
	runProject(t, 0, "agent", "wrap-up", v.Review, "Current branch")
	t.Run("changed", func(t *testing.T) {
		t.Setenv("PATH", "")
		runProject(t, 0, "agent", "wrap-up", "1", "Changed progress")
	})
	if v.Earlier[0].Clear(ctx, switchStore) == nil {
		t.Fatal("cleared a newer revision")
	}
	v, err = cli.ReadHandoff(ctx, switchStore)
	if err != nil || len(v.Earlier) != 1 {
		t.Fatal(v, err)
	}
	if text, readErr := v.Earlier[0].Read(ctx, switchStore); readErr != nil || text != "Changed progress" {
		t.Fatal(text, readErr)
	}
	if err = v.Earlier[0].Clear(ctx, switchStore); err != nil {
		t.Fatal(err)
	}
	v, err = cli.ReadHandoff(ctx, switchStore)
	if err != nil || len(v.Earlier) != 0 || v.Text != "Current branch" || v.Revision != 1 {
		t.Fatal(v, err)
	}
}

func TestBranchHandoff(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	sourceGit(t, repo, "checkout", "-b", "feature")
	ctx := t.Context()
	v, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", v.Review, "Private progress")
	prior, err := cli.ReadHandoff(ctx, switchStore)
	if err != nil || prior.Stale {
		t.Fatal(prior, err)
	}
	sourceGit(t, repo, "branch", "-m", "renamed")
	sourceGit(t, repo, "checkout", "-b", "feature")
	v, err = cli.ReadHandoff(ctx, switchStore)
	if err != nil || v.Text != prior.Text || v.Commit != prior.Commit || v.Warning == "" {
		t.Fatal(v, err)
	}
	if !prior.Uncertain && !v.Uncertain {
		if !v.Stale || v.Review == prior.Review || !strings.Contains(v.Warning, "reused") {
			t.Fatal(v)
		}
		runProject(t, 1, "agent", "clear-handoff", prior.Review)
	}
	raw := runProject(t, 0, "agent", "session-start", "codex")
	if strings.Contains(raw, v.Text) || !strings.Contains(raw, "stale") && !strings.Contains(raw, "unavailable") {
		t.Fatal(raw)
	}
	runProject(t, 0, "agent", "clear-handoff", v.Review)
}

func TestBranchHandoffWithoutReflog(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	sourceGit(t, repo, "config", "core.logAllRefUpdates", "false")
	sourceGit(t, repo, "checkout", "-b", "no-log")
	v, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", v.Review, "Check first")
	v, err = cli.ReadHandoff(t.Context(), switchStore)
	if err != nil || !v.Uncertain || !strings.Contains(v.Warning, "recreated") || v.Text != "Check first" {
		t.Fatal(v, err)
	}
	runProject(t, 0, "agent", "clear-handoff", v.Review)
}

func TestHandoffKey(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	before, err := cli.ReadHandoff(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "wrap-up", before.Review, "Private step")
	ctx := t.Context()
	key, err := cli.HandoffKey(ctx)
	if err != nil || key == "" {
		t.Fatal(err)
	}
	expired, cancel := context.WithTimeout(ctx, 0)
	cancel()
	if _, err = cli.HandoffKey(expired); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("ignored the checkout lookup deadline", err)
	}
	write(t, repo, "private.txt", "new work")
	raw := runProject(t, 0, "agent", "session-start", "codex")
	if !strings.Contains(raw, "stale") || strings.Contains(raw, "private.txt") ||
		strings.Contains(raw, "Private step") {
		t.Fatal(raw)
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
