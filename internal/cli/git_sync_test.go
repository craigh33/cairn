package cli_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestGitSync(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	laptop := privateHome(t)
	desktop := t.TempDir()
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, laptop, "init", "--bare", "--template=", "-b", "main", remote)
	use := func(home string) {
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Chdir(home)
	}
	use(laptop)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Initial guidance"))[0]
	other := strings.Fields(runProject(t, 0, "memory", "add", "Keep this note"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	const preference = ".cairn/projects/garden/preferences.toml"
	const copyFile = "version=1\nproject='garden'\n[[rules]]\nsource='codex'\ntext='Local preference'"
	write(t, laptop, preference, copyFile)
	approvedSource(t, "repo", "sync", "enable", remote)
	checkFile(t, filepath.Join(laptop, preference), copyFile)
	use(desktop)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	checkSyncProviders(t)
	requireNoSetupFiles(t, desktop, preference)
	if n := privateVersion(t, id); n.Content != "Initial guidance" {
		t.Fatal("missing received note")
	}
	if _, err := os.Stat(filepath.Join(desktop, ".codex", "hooks.json")); !os.IsNotExist(err) {
		t.Fatal("activated agent on a fresh machine")
	}
	runProject(t, 0, "sync", "--to", "local", "--apply")
	runProject(t, 0, "memory", "update", "--revision", "1", other, "Desktop decision")
	use(laptop)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Laptop decision")
	runProject(t, 0, "sync")
	use(desktop)
	runProject(t, 0, "repo", "sync", "run")
	if n := privateVersion(t, id); n.Content != "Laptop decision" {
		t.Fatal("missed laptop change")
	}
	use(laptop)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := cli.SyncOverview(t.Context(), prefs, cli.GuardDelivery(testStore), true)
	if err != nil || r.GitIncoming != 1 || privateVersion(t, other).Content != "Desktop decision" {
		t.Fatal("independent changes lost", r, err)
	}
	if output := startWithStore(t, "codex", unavailable); !strings.Contains(output, "Desktop decision") {
		t.Fatal("received note unavailable offline", output)
	}

	use(desktop)
	runProject(t, 0, "repo", "sync", "run")
	if err = os.Rename(remote, remote+".offline"); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "memory", "retire", id)
	a := save(t, "--from", "codex", "--file", noteFile(t, desktop, "choice.md", "Desktop choice")).IDs[0]
	if got := runProject(t, 0, "sync", "--json"); !strings.Contains(got, "git_unavailable") {
		t.Fatal("missing retry status", got)
	}
	if err = os.Rename(remote+".offline", remote); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "run")
	use(laptop)
	b := save(t, "--from", "claude", "--file", noteFile(t, laptop, "choice.md", "Laptop choice")).IDs[0]
	runProject(t, 0, "sync")
	runProject(t, 0, "repo", "sync", "run")
	status := runProject(t, 0, "repo", "sync", "status", "--json")
	if !strings.Contains(status, "entry/"+a) || !strings.Contains(status, "entry/"+b) ||
		!strings.Contains(status, "path_conflicts") {
		t.Fatal("missing path conflict", status)
	}
	diff := runProject(t, 0, "repo", "sync", "review", "--diff", "entry/"+a)
	if !strings.Contains(diff, "Desktop choice") {
		t.Fatal("missing remote choice", diff)
	}
	runProject(t, 1, "repo", "sync", "review", "--remote", "entry/"+a)
	runProject(t, 1, "memory", "show", id)
	for _, open := range []cli.OpenStore{testStore, unavailable} {
		output := startWithStore(t, "codex", open)
		if strings.Contains(output, id) || !strings.Contains(output, "Desktop decision") ||
			strings.Contains(output, "Desktop choice") {
			t.Fatal("incorrect startup after retirement", output)
		}
	}
	approvedSource(t, "memory", "retire", b)
	runProject(t, 0, "repo", "sync", "run")
	if got := privateVersion(t, a); got.Content != "Desktop choice" {
		t.Fatal("missing note after conflict cleared")
	}
}

func TestGitSyncExpiry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	a := strings.Fields(runProject(t, 0, "memory", "add", "First decision"))[0]
	b := strings.Fields(runProject(t, 0, "memory", "add", "Second decision"))[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	other := privateHome(t)
	t.Chdir(other)
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	const deadline = "2099-04-28T18:59:00Z"
	published := make(map[string]string)
	for _, id := range []string{a, b} {
		runProject(t, 0, "memory", "update", "--revision", "1", id, "Other "+id)
		approvedSource(t, "memory", "expiry", id, "--at", deadline)
		published[id] = privateVersion(t, id).Expiry.Generation
	}
	approvedSource(t, "repo", "sync", "review")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(home)
	for _, id := range []string{a, b} {
		runProject(t, 0, "memory", "update", "--revision", "1", id, "Home "+id)
		approvedSource(t, "memory", "expiry", id, "--at", "2099-04-28T19:59:00+01:00")
	}
	old := privateVersion(t, b)
	key, err := json.Marshal([]any{old.ID, old.Scope, old.Source, old.Expiry})
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, fmt.Sprintf(".local/state/cairn/expiry/%x.ended", sha256.Sum256(key)), "expired\n")
	got := runProject(t, 0, "repo", "sync", "run", "--json")
	var status cli.GitStatus
	if json.Unmarshal([]byte(got), &status) != nil || len(status.Pending) != 2 {
		t.Fatal("missing expiry review", got)
	}
	approved := reviewedSource(t, "repo", "sync", "review", "--local", "entry/"+a, "--remote", "entry/"+b)
	lock := noteFile(t, remote, "refs/heads/cairn.lock", "busy")
	runProject(t, 1, approved...)
	if err = os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "sync", "run")
	if archived := runProject(t, 0, "memory", "archive"); !strings.Contains(archived, b) {
		t.Fatal("lost observed expiry", archived)
	}
	for _, profile := range []string{home, other} {
		t.Setenv("HOME", profile)
		t.Setenv("USERPROFILE", profile)
		t.Chdir(profile)
		got = runProject(t, 0, "repo", "sync", "run", "--json")
		status = cli.GitStatus{}
		if json.Unmarshal([]byte(got), &status) != nil || len(status.Pending) != 0 || status.Retry {
			t.Fatal("expiry still pending", got)
		}
		for id, content := range map[string]string{a: "Home " + a, b: "Other " + b} {
			n := privateVersion(t, id)
			if n.Content != content || n.Revision != 4 || n.Expiry == nil || n.Expiry.At != deadline ||
				n.Expiry.Generation != published[id] {
				t.Fatal("incorrect expiry resolution", n)
			}
		}
	}
}

func TestGitStateCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	laptop := privateHome(t)
	t.Chdir(laptop)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, laptop, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	t.Chdir(privateHome(t))
	runProject(t, 0, "sync", "--to", "local", "--apply")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Incoming note"))[0]
	approvedSource(t, "repo", "sync", "enable", remote)

	t.Setenv("HOME", laptop)
	t.Setenv("USERPROFILE", laptop)
	t.Chdir(laptop)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	var disconnect error
	open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		db, err := testStore(ctx, cfg)
		if err != nil {
			return nil, err
		}
		db.BeforeWrite = func(ctx context.Context, _ ...string) (repository.WriteGuard, error) {
			wait, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
			defer cancel()
			disconnect = cli.DisconnectGitSync(wait, prefs)
			return repository.WriteGuard{}, nil
		}
		return db, nil
	}
	state, err := cli.RunGitSync(t.Context(), prefs, open)
	if !errors.Is(disconnect, context.DeadlineExceeded) || err != nil || state.Retry || !state.Enabled {
		t.Fatal("disconnect interrupted the local refresh", disconnect, err, state)
	}
	if err = cli.DisconnectGitSync(t.Context(), prefs); err != nil || privateVersion(t, id).Content != "Incoming note" {
		t.Fatal("failed to disconnect after the refresh", err)
	}
}

func TestRefreshGitLibrary(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	laptop := privateHome(t)
	t.Chdir(laptop)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, laptop, "init", "--bare", "--template=", "-b", "main", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Initial decision"))[0]
	runProject(t, 0, "memory", "add", "Other decision")
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	desktop := privateHome(t)
	t.Chdir(desktop)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Private edit")
	t.Setenv("HOME", laptop)
	t.Setenv("USERPROFILE", laptop)
	t.Chdir(laptop)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Published edit")
	runProject(t, 0, "repo", "sync", "run")
	t.Setenv("HOME", desktop)
	t.Setenv("USERPROFILE", desktop)
	t.Chdir(desktop)
	report := runRefresh(t)
	if report.GitIncoming != 1 || report.Unchanged != 1 || len(report.Conflicts) != 1 || report.Conflicts[0] != id {
		t.Fatal("missing conflict on receipt", report)
	}
	if privateVersion(t, id).Content != "Private edit" {
		t.Fatal("overwrote private edit")
	}
}

func TestGitPlan(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	laptop := privateHome(t)
	t.Chdir(laptop)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, laptop, "init", "--bare", "--template=", "-b", "main", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Initial decision"))[0]
	runProject(t, 0, "memory", "add", "Desktop decision")
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Local disagreement")
	desktop := privateHome(t)
	t.Chdir(desktop)
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Remote disagreement")
	runProject(t, 0, "repo", "sync", "run")
	t.Setenv("HOME", laptop)
	t.Setenv("USERPROFILE", laptop)
	t.Chdir(laptop)
	var status cli.GitStatus
	got := runProject(t, 0, "repo", "sync", "run", "--json")
	if json.Unmarshal([]byte(got), &status) != nil || len(status.Pending) != 1 || status.Pending[0] != "entry/"+id {
		t.Fatal("missing Git conflict", got)
	}
	if privateVersion(t, id).Content != "Local disagreement" {
		t.Fatal("overwrote a divergent note")
	}
	diff := runProject(t, 0, "repo", "sync", "review", "--diff", "entry/"+id)
	if !strings.Contains(diff, "-Local disagreement") || !strings.Contains(diff, "+Remote disagreement") ||
		strings.Contains(diff, laptop) ||
		strings.Contains(diff, "Desktop decision") {
		t.Fatal("incorrect portable review", diff)
	}
	runProject(t, 1, "repo", "sync", "review", "--diff", "entry/"+id, "--json")
	runProject(t, 1, "repo", "sync", "review", "--local", "entry/"+id, "--remote", "entry/"+id)
	args := reviewedSource(t, "repo", "sync", "review", "--remote", "entry/"+id)
	lock := noteFile(t, remote, "refs/heads/cairn.lock", "busy")
	runProject(t, 1, args...)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	got = runProject(t, 0, "repo", "sync", "run", "--json")
	status = cli.GitStatus{}
	if json.Unmarshal([]byte(got), &status) != nil || status.Retry || len(status.Pending) > 0 {
		t.Fatal("retry lost the reviewed conflict choice", got)
	}
	if n := privateVersion(t, id); n.Content != "Remote disagreement" || n.Revision != 3 {
		t.Fatal("reviewed choice not installed", n.Revision)
	}
	local, err := os.ReadFile(filepath.Join(laptop, ".cairn", "cairn.json"))
	if err != nil || sourceGit(t, remote, "show", "cairn:.cairn/cairn.json") != strings.TrimSpace(string(local)) {
		t.Fatal("retry did not publish the reviewed revision", err)
	}
}

func TestPrepareGitSync(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	home := privateHome(t)
	t.Chdir(home)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Original note"))[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "repo", "sync", "disconnect")
	approvedSource(t, "memory", "retire", id)
	root := filepath.Join(home, ".cairn")
	write(t, root, "personal/notes/"+id+".md", "Original note")
	write(t, root, "cairn.json", sourceGit(t, remote, "show", "cairn:.cairn/cairn.json"))
	got := runProject(t, 0, "repo", "sync", "enable", remote, "--json")
	var preview cli.GitPlan
	if json.Unmarshal([]byte(got), &preview) != nil || len(preview.Pending) != 1 || preview.Pending[0] != "entry/"+id ||
		len(preview.Outgoing)+len(preview.Incoming) > 0 {
		t.Fatal("agreed to resurrect a retired memory", got)
	}
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 1, "repo", "sync", "review", "--remote", "entry/"+id)
	runProject(t, 1, "memory", "show", id)
	runProject(t, 0, "repo", "sync", "disconnect")
	t.Setenv("CAIRN_ROOT", filepath.Join(home, "other"))
	runProject(t, 0, "sync")
	other := filepath.Join(t.TempDir(), "other.git")
	sourceGit(t, home, "init", "--bare", "--template=", "-b", "main", other)
	got = runProject(t, 0, "repo", "sync", "enable", other, "--json")
	if strings.Contains(got, id) {
		t.Fatal("unrelated retirement appeared in Git review", got)
	}
}

func TestGitPlanSummary(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	laptop := privateHome(t)
	repo := filepath.Join(laptop, "garden")
	write(t, repo, ".git/HEAD", "fixture")
	t.Chdir(repo)
	runProject(t, 0, "settings", "set", "providers", "codex")
	runProject(t, 0, "setup", "codex:capture", "--project", "garden", "--apply")
	args := []string{"handoff", "reminders", "codex", "on"}
	_, code, _ := strings.Cut(runProject(t, 0, args...), "--approve ")
	runProject(t, 0, append(args, "--approve", strings.TrimSpace(code))...)
	runProject(t, 0, "settings", "set", "providers", "none")
	runProject(t, 0, "sync")
	if projectStatus(t).Access {
		t.Fatal("expected paused access")
	}
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, laptop, "init", "--bare", "--template=", "-b", "main", remote)
	approvedSource(t, "repo", "sync", "enable", remote)

	t.Chdir(privateHome(t))
	runProject(t, 0, "settings", "set", "providers", "none")
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	runProject(t, 0, "settings", "set", "providers", "codex,claude")
	approvedSource(t, "repo", "sync", "review")

	t.Setenv("HOME", laptop)
	t.Setenv("USERPROFILE", laptop)
	t.Chdir(laptop)
	preview := runProject(t, 0, "repo", "sync", "review")
	if !strings.Contains(preview, "project access, startup, capture and session-end reminders can resume for codex") ||
		!strings.Contains(preview, "Import Claude Code project topics") ||
		!strings.Contains(preview, "config export DIR --all") {
		t.Fatal(preview)
	}
	t.Chdir(repo)
	if projectStatus(t).Access {
		t.Fatal("preview resumed access")
	}
	approvedSource(t, "repo", "sync", "review")
	status := projectStatus(t)
	if !status.Access || len(status.Agents) == 0 || !status.Agents[0].Capture || !status.Agents[0].Reminder {
		t.Fatal(status)
	}
}

func TestGitPlanDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	desktop := privateHome(t)
	t.Chdir(desktop)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, desktop, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	laptop := privateHome(t)
	t.Chdir(laptop)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	const manifest = `{"version":2,"entries":[{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":1,"updated":"2026-12-12T00:00:00Z"}],"plugins":[{"id":"team","repo":"local:team","modules":[{"id":"one","enabled":true,"providers":["codex"]}]}]}`
	write(t, laptop, ".cairn/cairn.json", manifest)
	write(t, laptop, ".cairn/settings.toml", "version = 1\ntheme = 'ocean'\n")
	const skill = "---\nname: cedar\ndescription: Cedar guide\n---\nGuide"
	write(t, laptop, ".cairn/personal/skills/cedar/SKILL.md", skill)
	write(t, laptop, ".cairn/personal/skills/cedar/asset.dat", "private binary\x00payload")
	write(t, laptop, ".cairn/personal/skills/cedar/marker", "")
	got := runProject(t, 0, "repo", "sync", "run", "--json")
	if !strings.Contains(got, "entry/cedar") || !strings.Contains(got, "module/team") ||
		!strings.Contains(got, "settings") {
		t.Fatal("published without review", got)
	}
	approvedSource(t, "repo", "sync", "review")
	t.Setenv("HOME", desktop)
	t.Setenv("USERPROFILE", desktop)
	t.Chdir(desktop)
	got = runProject(t, 0, "repo", "sync", "run", "--json")
	if !strings.Contains(got, "entry/cedar") || !strings.Contains(got, "module/team") ||
		!strings.Contains(got, "settings") {
		t.Fatal("received without review", got)
	}
	if _, err := os.Stat(filepath.Join(desktop, ".cairn", "personal", "skills", "cedar")); !os.IsNotExist(err) {
		t.Fatal("unapproved skill installed")
	}
	diff := runProject(t, 0, "repo", "sync", "review", "--diff", "entry/cedar")
	if !strings.Contains(diff, "Cedar guide") || !strings.Contains(diff, "binary file omitted") ||
		!strings.Contains(diff, "marker · empty file on remote only") ||
		strings.Contains(diff, "private binary") ||
		strings.Contains(diff, "local:team") {
		t.Fatal("incorrect skill review", diff)
	}
	approvedSource(t, "repo", "sync", "review")
	prefs := checkSyncProviders(t)
	if prefs.Portable.Theme != "ocean" {
		t.Fatal("settings not received")
	}
	checkFile(t, filepath.Join(desktop, ".cairn", "personal", "skills", "cedar", "SKILL.md"), skill)
	write(t, desktop, ".cairn/personal/skills/cedar/extra", "")
	diff = runProject(t, 0, "repo", "sync", "review", "--diff", "entry/cedar")
	if !strings.Contains(diff, "extra · empty file on local only") || strings.Contains(diff, "asset.dat") ||
		strings.Contains(diff, "marker") {
		t.Fatal("incorrect asset review", diff)
	}
	if _, err := os.Stat(filepath.Join(desktop, ".codex", "hooks.json")); !os.IsNotExist(err) {
		t.Fatal("module reference granted access")
	}
}
