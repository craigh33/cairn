package cli_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func adoptPersonal(t *testing.T) (cli.Workspace, string) {
	t.Helper()
	home := detectionHome(t)
	t.Chdir(home)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	write(t, home, adoptionClaude, "Check the docs.")
	w := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	a := findAdoption(t, w, 1)
	ids := []string{a.Items[0].ID}
	plan, err := a.Prepare(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if err = a.RecordMatches(t.Context(), ids); err != nil {
		t.Fatal(err)
	}
	return w, home
}

func managedItem(t *testing.T, w cli.Workspace) models.Artifact {
	t.Helper()
	items, err := w.Inventory(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatal("inventory", err)
	}
	return items[0]
}

func pending(t *testing.T, w cli.Workspace, want int) cli.Updates {
	t.Helper()
	plan, err := w.Pending(t.Context())
	if err != nil || len(plan.Files()) != want {
		t.Fatalf("wanted %d changes, got %v · %v", want, err, plan.Notices)
	}
	return plan
}

func TestManagedDestinations(t *testing.T) {
	w, home := adoptPersonal(t)
	if pending(t, w, 0).NeedsApproval() {
		t.Fatal("missing adoption baseline")
	}
	item := managedItem(t, w)
	plan, err := w.ChangeConfiguration(t.Context(), item, []string{"claude", "codex"}, []byte("Test with examples."))
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(); err != nil {
		t.Fatal(err)
	}
	updates := pending(t, w, 2)
	if _, err = os.Stat(filepath.Join(home, ".codex")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	if err = updates.Apply(); err != nil {
		t.Fatal(err)
	}
	if pending(t, w, 0).NeedsApproval() {
		t.Fatal("repeat update")
	}
	for _, name := range []string{adoptionClaude, ".codex/AGENTS.md"} {
		if data, readErr := os.ReadFile(
			filepath.Join(home, name),
		); readErr != nil ||
			string(data) != "Test with examples." {
			t.Fatal("missing guidance", name)
		}
	}
	item = managedItem(t, w)
	plan, err = w.ChangeConfiguration(t.Context(), item, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if len(cli.Destinations(managedItem(t, w))) != 0 {
		t.Fatal("did not detach")
	}
	if _, err = os.Stat(filepath.Join(home, adoptionClaude)); err != nil {
		t.Fatal("detach removed provider file")
	}
}

func TestManagedExternalChanges(t *testing.T) {
	w, home := adoptPersonal(t)
	item := managedItem(t, w)
	write(t, w.Root, item.Path, "New canonical guidance.")
	changed := pending(t, w, 1)
	write(t, w.Root, item.Path, "Even newer guidance.")
	if err := changed.Apply(); err == nil {
		t.Fatal("applied stale content")
	}
	changed = pending(t, w, 1)
	write(t, home, adoptionClaude, "External edit")
	if err := changed.Apply(); err == nil {
		t.Fatal("overwrote external change")
	}
	if len(pending(t, w, 0).Notices) != 1 {
		t.Fatal("missing warning")
	}
	if err := os.Remove(filepath.Join(home, adoptionClaude)); err != nil {
		t.Fatal(err)
	}
	if len(pending(t, w, 0).Notices) != 1 {
		t.Fatal("recreated deleted file")
	}
}

func TestManagedSecondMachine(t *testing.T) {
	w, _ := adoptPersonal(t)
	home := detectionHome(t)
	next := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	if err := os.CopyFS(next.Root, os.DirFS(w.Root)); err != nil {
		t.Fatal(err)
	}
	plan := pending(t, next, 1)
	write(t, home, adoptionClaude, "Unrelated instructions")
	if err := plan.Apply(); err == nil {
		t.Fatal("ignored existing file")
	}
	if warnings := pending(t, next, 0).Notices; len(warnings) != 1 || !strings.Contains(warnings[0], "baseline") {
		t.Fatal(warnings)
	}
	write(t, home, adoptionClaude, "Check the docs.")
	matches := pending(t, next, 0)
	if !matches.NeedsApproval() {
		t.Fatal("inherited trust from dotfiles")
	}
	if err := matches.Apply(); err != nil {
		t.Fatal(err)
	}
	write(t, next.Root, managedItem(t, next).Path, "Canonical update.")
	plan = pending(t, next, 1)
	write(t, next.Root, "settings.toml", "version=1\nproviders=['codex']\n")
	if err := plan.Apply(); err == nil {
		t.Fatal("updated a disabled provider")
	}
	if warnings := pending(t, next, 0).Notices; len(warnings) != 1 || !strings.Contains(warnings[0], "disabled") {
		t.Fatal(warnings)
	}
}

func TestManagedCheckout(t *testing.T) {
	home, repo := switchHome(t)
	projectSkill(t, repo, ".claude/skills", "check", "")
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--apply")
	item := managedItem(t, cli.Workspace{Root: filepath.Join(home, ".cairn")})
	write(t, home, ".cairn/"+item.Path+"/notes.md", "Changed")
	write(t, repo, ".claude/skills/check/notes.md", "Changed")
	opts := cli.SwitchOptions{Tool: "codex"}
	plan, err := cli.PrepareSwitch(t.Context(), opts, switchStore)
	if err != nil || len(plan.Skills) != 1 {
		t.Fatal(plan.Notices, err)
	}
	if err = os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "fixture")
	if plan.Apply() == nil {
		t.Fatal("approved files for a different checkout")
	}
	plan, err = cli.PrepareSwitch(t.Context(), opts, switchStore)
	if err != nil || len(plan.Skills) != 0 || !strings.Contains(plan.Summary(), "baseline") {
		t.Fatal(plan.Notices, err)
	}
}

func TestPendingLegacyReceipt(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "settings", "set", "project", "garden="+repo)
	w := cli.Workspace{Root: filepath.Join(home, ".cairn"), Repo: repo, Project: "garden"}
	const original = "Build first."
	write(t, repo, "CLAUDE.md", original)
	a := findAdoption(t, w, 1)
	plan, err := a.Prepare(t.Context(), []string{a.Items[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(); err != nil {
		t.Fatal(err)
	}
	item := managedItem(t, w)
	key := strings.Join([]string{w.Root, repo, w.Project, item.ID, "claude", "CLAUDE.md"}, "\x00")
	receipt := fmt.Sprintf(".local/state/cairn/managed/%x.sha256", sha256.Sum256([]byte(key)))
	write(t, home, receipt, fmt.Sprintf("%x", sha256.Sum256([]byte(original))))
	write(t, w.Root, item.Path, "Run the tests.")
	review := pending(t, w, 0)
	if !review.NeedsApproval() || !strings.Contains(strings.Join(review.Matches, " "), "0.4") {
		t.Fatal("missing checkout review", review.Notices)
	}
	write(t, repo, "CLAUDE.md", "Local edit")
	if review.Apply() == nil || pending(t, w, 0).NeedsApproval() {
		t.Fatal("approved a changed file")
	}
	write(t, repo, "CLAUDE.md", original)
	if err = os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "fixture")
	if review.Apply() == nil {
		t.Fatal("approved a replaced checkout")
	}
	if err = pending(t, w, 0).Apply(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filepath.Join(repo, "CLAUDE.md"), original)
	if err = pending(t, w, 1).Apply(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filepath.Join(repo, "CLAUDE.md"), "Run the tests.")
	write(t, repo, "CLAUDE.md", original)
	if pending(t, w, 0).NeedsApproval() {
		t.Fatal("reused a legacy receipt after checkout approval")
	}
}
