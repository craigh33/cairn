package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func projectHome(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	repo := filepath.Join(home, "garden")
	sourceGit(t, home, "init", "--template=", "-b", "main", repo)
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "base")
	sourceGit(t, repo, "remote", "add", "origin", "https://example.invalid/team/garden.git")
	t.Chdir(repo)
	return home, repo
}

func TestProjectBinding(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	plan, err := cli.PrepareProjectBinding(t.Context(), "bind", "garden")
	if err != nil || plan.Bound || !plan.Portable || !strings.Contains(plan.Summary(), "No new agent access") {
		t.Fatal(plan, err)
	}
	requireNoSetupFiles(t, home, ".cairn/cairn.json", ".local")
	if err = plan.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := projectStatus(t); got.Project != "garden" || got.Access {
		t.Fatal(got)
	}
	runProject(t, 0, "setup", "codex:capture", "--apply")
	runProject(t, 0, "agent", "wrap-up", "0", "Private handoff")
	runProject(t, 0, "memory", "add", "--project", "garden", "Portable decision")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	root := filepath.Join(home, ".cairn")
	content, err := os.ReadFile(filepath.Join(root, "cairn.json"))
	if err != nil || strings.Contains(string(content), home) || strings.Contains(string(content), "example.invalid") ||
		strings.Contains(string(content), "Private handoff") {
		t.Fatal("leaked a private value", err)
	}
	t.Run("clone", func(t *testing.T) {
		next, dir := projectHome(t)
		sourceGit(t, dir, "remote", "set-url", "origin", "git@example.invalid:team/garden")
		if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(root)); err != nil {
			t.Fatal(err)
		}
		runRefresh(t)
		checkProjectMatch(t, dir)
		got := runProject(t, 0, "agent", "search", "Portable")
		if !strings.Contains(got, "Portable decision") {
			t.Fatal(got)
		}
	})
	t.Run("worktree", func(t *testing.T) {
		linked := filepath.Join(home, "linked")
		sourceGit(t, repo, "worktree", "add", "--detach", linked)
		t.Chdir(linked)
		checkProjectMatch(t, linked)
	})
	if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "Portable decision") {
		t.Fatal("binding changed all-project startup", got)
	}
}

func checkProjectMatch(t *testing.T, dir string) {
	t.Helper()
	state, err := cli.PrepareProjectBinding(t.Context(), "status", "")
	if err != nil || state.Bound || state.Suggested != "garden" || len(state.Matches) != 1 {
		t.Fatal(state, err)
	}
	requireGrantOff(t, dir)
	approvedSource(t, "project", "bind")
	state, err = cli.PrepareProjectBinding(t.Context(), "status", "")
	if err != nil || !state.Bound || state.Project != "garden" || state.Suggested != "" {
		t.Fatal(state, err)
	}
	requireGrantOff(t, dir)
	requireNoSetupFiles(t, dir, ".agents", ".codex")
	runProject(t, 0, "setup", "codex:memory", "--apply")
	if got := runProject(t, 0, "agent", "handoff"); strings.Contains(got, "Private handoff") {
		t.Fatal("handoff followed the association")
	}
	if got := projectStatus(
		t,
	); !got.Access || got.Project != "garden" || got.Agents[0].Startup ||
		got.Agents[0].Capture {
		t.Fatal(got)
	}
}

func TestProjectReapproval(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "setup", "codex:capture", "--apply")
	runProject(t, 0, "agent", "wrap-up", "0", "Private handoff")
	cancelled, err := cli.PrepareProjectBinding(t.Context(), "undo", "")
	if err != nil || !projectStatus(t).Access {
		t.Fatal("preview disabled access", err)
	}
	if err = os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, repo, "init", "--template=", "-b", "main", ".")
	sourceGit(t, repo, "remote", "add", "origin", "git@example.invalid:team/garden")
	if cancelled.Apply(t.Context()) == nil {
		t.Fatal("applied an old choice to a replacement repository")
	}
	match, err := cli.PrepareProjectBinding(t.Context(), "status", "")
	if err != nil || match.Bound || match.Suggested != "garden" {
		t.Fatal("inherited a binding from replaced Git metadata", err)
	}
	requireGrantOff(t, repo)
	approvedSource(t, "project", "bind")
	runProject(t, 0, "setup", "codex:memory", "--apply")
	if got := projectStatus(t); !got.Access || got.Agents[0].Startup || got.Agents[0].Capture {
		t.Fatal(got)
	}
	if got := runProject(t, 0, "agent", "handoff"); strings.Contains(got, "Private handoff") {
		t.Fatal("replacement repository inherited the previous handoff")
	}
	sourceGit(t, repo, "remote", "remove", "origin")
	approvedSource(t, "project", "undo")
	requireGrantOff(t, repo)
}

func TestProjectChoice(t *testing.T) {
	home, repo := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	runProject(t, 0, "setup", "codex:memory", "--project", "previous", "--apply")
	approvedSource(t, "project", "skip")
	if !projectStatus(t).Access {
		t.Fatal("skipping revoked an unrelated approval")
	}
	approvedSource(t, "project", "undo")
	if !projectStatus(t).Access {
		t.Fatal("undoing a skip revoked an unrelated approval")
	}
	sourceGit(t, repo, "remote", "remove", "origin")
	runProject(t, 1, "project", "bind")
	approvedSource(t, "project", "bind", "manual")
	if state := projectStatus(t); state.Access || state.Project != "manual" {
		t.Fatal(state)
	}
	if got := runProject(t, 0, "project", "undo"); !strings.Contains(got, "Resume existing access for previous") {
		t.Fatal(got)
	}
	approvedSource(t, "project", "undo")
	if !projectStatus(t).Access {
		t.Fatal("undoing a manual selection changed unrelated access")
	}
	approvedSource(t, "project", "separate")
	if state := projectStatus(t); state.Project == "previous" || state.Access {
		t.Fatal(state)
	}
}

func TestProjectRemotes(t *testing.T) {
	home, repo := projectHome(t)
	stale := reviewedSource(t, "project", "bind", "garden")
	sourceGit(t, repo, "remote", "set-url", "origin", "https://example.invalid/fork/garden")
	execute(t, testStore, 1, stale...)
	requireNoSetupFiles(t, home, ".cairn/cairn.json", ".local")
	approvedSource(t, "project", "bind", "fork")
	moved := filepath.Join(home, "moved")
	t.Chdir(home)
	if err := os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	t.Chdir(moved)
	ctx := t.Context()
	if state, err := cli.PrepareProjectBinding(
		ctx,
		"status",
		"",
	); err != nil || state.Bound ||
		state.Suggested != "fork" {
		t.Fatal(state, err)
	}
	sourceGit(t, moved, "remote", "set-url", "origin", "https://example.invalid/team/garden")
	if state, err := cli.PrepareProjectBinding(
		ctx,
		"bind",
		"fork",
	); err != nil || state.Portable ||
		state.Suggested != "" {
		t.Fatal(state, err)
	}
	sourceGit(t, moved, "remote", "add", "upstream", "https://example.invalid/fork/garden")
	if state, err := cli.PrepareProjectBinding(
		ctx,
		"status",
		"",
	); err != nil || state.Suggested != "" ||
		len(state.Matches) != 1 {
		t.Fatal(state, err)
	}
	sourceGit(t, moved, "remote", "set-url", "origin", "https://user:SYNTHETIC_PRIVATE@example.invalid/team/garden")
	if got := runProject(
		t,
		0,
		"project",
		"bind",
		"manual",
		"--json",
	); strings.Contains(got, "SYNTHETIC_PRIVATE") || strings.Contains(got, home) ||
		strings.Contains(got, "example.invalid") {
		t.Fatal("Git URL or checkout path leaked")
	}
}

func TestProjectSetup(t *testing.T) {
	home, _ := projectHome(t)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	approvedSource(t, "project", "bind", "garden")
	runProject(t, 0, "setup", "codex:memory", "--project", "another")
	if got := projectStatus(t); got.Access || got.Project != "garden" {
		t.Fatal(got)
	}
	runProject(t, 0, "setup", "codex:memory", "--project", "another", "--apply")
	if got := projectStatus(t); !got.Access || got.Project != "another" {
		t.Fatal(got)
	}
	state, err := cli.PrepareProjectBinding(t.Context(), "status", "")
	if err != nil || !state.Bound || state.Portable || state.Project != "another" ||
		len(state.Matches) != 1 || state.Matches[0] != "garden" {
		t.Fatal(state, err)
	}
}

func TestProjectAmbiguity(t *testing.T) {
	home, _ := projectHome(t)
	approvedSource(t, "project", "bind", "first")
	approvedSource(t, "project", "undo")
	root := filepath.Join(home, ".cairn")
	raw, err := os.ReadFile(filepath.Join(root, "cairn.json"))
	var m models.Manifest
	if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Projects) != 1 {
		t.Fatal("missing first identity", err)
	}
	m.Projects = append(m.Projects, models.ProjectIdentity{Project: "second", Remote: m.Projects[0].Remote})
	raw, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "cairn.json", string(raw))
	status, err := cli.PrepareProjectBinding(t.Context(), "status", "")
	if err != nil || status.Suggested != "" || len(status.Matches) != 2 {
		t.Fatal(status, err)
	}
	runProject(t, 1, "project", "bind")
	approvedSource(t, "project", "bind", "second")
	if got := projectStatus(t).Project; got != "second" {
		t.Fatal(got)
	}
}
