package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

const reviewPath = "Work/Plan.md"

func reviewArgs(t *testing.T, id, choice string) []string {
	t.Helper()
	args := []string{"vault", "review", id, "--keep", choice}
	out := runProject(t, 0, args...)
	_, token, ok := strings.Cut(out, "--approve ")
	if !ok {
		t.Fatal(out)
	}
	return append(args, "--approve", strings.TrimSpace(token))
}

func vaultRecords(t *testing.T, opts ...string) []models.Memory {
	t.Helper()
	raw := runProject(t, 0, append([]string{"memory", "list", "--json"}, opts...)...)
	var notes []models.Memory
	if err := json.Unmarshal([]byte(raw), &notes); err != nil {
		t.Fatal(err)
	}
	return notes
}

func TestSyncReviewCommands(t *testing.T) {
	home, dir, n := publicationHome(t, "first")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, "private edit")
	write(t, dir, reviewPath, "vault edit")
	const topic = ".claude/projects/hill/memory/topic.md"
	write(t, home, topic, "remember this")
	if out := runProject(
		t,
		0,
		"sync",
	); !strings.Contains(out, "cairn vault review") ||
		strings.Contains(out, "cairn conflicts") {
		t.Fatal(out)
	}
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	if out := runProject(
		t,
		0,
		"sync",
	); !strings.Contains(out, "cairn vault review") ||
		!strings.Contains(out, "cairn conflicts") {
		t.Fatal(out)
	}
	if r := runRefresh(t); len(r.Conflicts) != 2 || r.VaultPending != 1 {
		t.Fatal(r)
	}
}

func TestConcurrentVaultReview(t *testing.T) {
	home, dir, n := publicationHome(t, "first")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, "private edit")
	write(t, dir, reviewPath, "vault edit")
	if r := runRefresh(t); r.VaultPending != 1 || len(r.Conflicts) != 1 {
		t.Fatal(r)
	}
	summary := runProject(t, 0, "vault", "review")
	if !strings.Contains(summary, "both changed") || strings.Contains(summary, "edit") ||
		strings.Contains(summary, home) {
		t.Fatal(summary)
	}
	diff := runProject(t, 0, "vault", "review", n.ID)
	if !strings.Contains(diff, "-private edit") || !strings.Contains(diff, "+vault edit") {
		t.Fatal(diff)
	}
	runProject(t, 0, "vault", "review", n.ID, "--keep", "defer")
	stale := reviewArgs(t, n.ID, cli.KeepLocal)
	write(t, dir, reviewPath, "concurrent edit")
	runProject(t, 1, stale...)
	name := filepath.Join(dir, reviewPath)
	checkFile(t, name, "concurrent edit")
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepLocal)...)
	checkFile(t, name, "private edit")
	if r := runRefresh(t); r.VaultPending != 0 || r.Updated != 0 {
		t.Fatal(r)
	}
	paths, err := filepath.Glob(filepath.Join(home, ".local/state/cairn/backups/*.bak"))
	if err != nil || len(paths) != 1 {
		t.Fatal("no recoverable backup", err)
	}
	saved, err := os.ReadFile(paths[0])
	if err != nil || string(saved) != "concurrent edit" {
		t.Fatal("wrong backup", err)
	}
	write(t, dir, reviewPath, string(saved))
	if r := runRefresh(t); r.Updated != 1 || vaultRecords(t)[0].Content != string(saved) {
		t.Fatal("failed to recover backup", r)
	}
}

func TestVaultKeepBoth(t *testing.T) {
	_, dir, n := publicationHome(t, "first")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, "private")
	write(t, dir, reviewPath, "vault")
	stale := reviewArgs(t, n.ID, cli.KeepVault)
	runProject(t, 0, "memory", "update", "--revision", "2", n.ID, "new local")
	runProject(t, 1, stale...)
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepBoth)...)
	checkFile(t, filepath.Join(dir, reviewPath), "vault")
	records := vaultRecords(t)
	if len(records) != 2 {
		t.Fatal("expected two copies")
	}
	for _, note := range records {
		if note.ID == n.ID && note.Content != "vault" ||
			note.ID != n.ID && (note.Content != "new local" || note.Source.Format != "snapshot") {
			t.Fatal("lost a revision")
		}
	}
	if r := runRefresh(t); r.Unchanged != 1 || r.VaultPending != 0 {
		t.Fatal(r)
	}
	write(t, dir, reviewPath, "later")
	args := reviewArgs(t, n.ID, cli.KeepVault)
	runProject(t, 0, "vault", "disconnect", "--apply")
	runProject(t, 1, args...)
	if r := runRefresh(t); r.VaultNotes != 0 {
		t.Fatal(r)
	}
}

func TestVaultDeleteAndRename(t *testing.T) {
	_, dir, n := publicationHome(t, "first")
	runProject(t, 0, "memory", "delete", "--revision", "1", n.ID)
	if r := runRefresh(t); r.VaultPending != 1 || len(vaultRecords(t)) != 0 {
		t.Fatal(r)
	}
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepVault)...)
	if got := vaultRecords(t); len(got) != 1 || got[0].ID != n.ID {
		t.Fatal("restore failed")
	}
	if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Moved.md")); err != nil {
		t.Fatal(err)
	}
	if r := runRefresh(t); r.VaultMissing != 1 || r.New != 0 {
		t.Fatal(r)
	}
	runProject(t, 1, "vault", "review", n.ID, "--keep", "local")
	runProject(t, 0, reviewArgs(t, n.ID, cli.StopTracking)...)
	checkFile(t, filepath.Join(dir, "Moved.md"), "first")
	if r := runRefresh(t); r.VaultMissing != 0 || len(vaultRecords(t)) != 1 {
		t.Fatal(r)
	}
}

func TestVaultReconnectPortable(t *testing.T) {
	first, _ := switchHome(t)
	dir := filepath.Join(first, "Hill")
	write(t, dir, reviewPath, "Migrating cedar")
	runRefresh(t)
	runProject(t, 0, "vault", "connect", dir, "--here", "--agents", "--apply")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	opts := []string{"--project", prefs.Machine.Project}
	notes := vaultRecords(t, opts...)
	if len(notes) != 1 {
		t.Fatal("expected a project note")
	}
	id := notes[0].ID
	runProject(t, 0, "memory", "push", id)
	second := detectionHome(t)
	write(t, second, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(second, "garden"))
	if err := os.CopyFS(filepath.Join(second, ".cairn"), os.DirFS(filepath.Join(first, ".cairn"))); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(second, "Personal", "different")
	write(t, other, reviewPath, "Migrating cedar")
	if r := runRefresh(t); r.VaultNotes != 0 || r.New != 1 {
		t.Fatal(r)
	}
	runProject(t, 0, "switch", "claude", "--with-memory", "--project", prefs.Machine.Project, "--apply")
	runProject(t, 0, "vault", "connect", other, "--here", "--apply")
	if out := runProject(t, 0, "agent", "search", "cedar"); strings.Contains(out, "cedar") {
		t.Fatal("grant travelled with checkout")
	}
	if got := vaultRecords(t, opts...); len(got) != 1 || got[0].ID != id {
		t.Fatal("duplicate after reconnect")
	}
	write(t, other, reviewPath, "Revised cedar")
	if r := runRefresh(t); r.Updated != 1 || r.New != 0 {
		t.Fatal(r)
	}
	if r := runRefresh(t); r.Updated != 0 || len(r.Conflicts) != 0 {
		t.Fatal("feedback loop", r)
	}
	runProject(t, 0, "vault", "connect", other, "--here", "--agents", "--apply")
	if out := runProject(t, 0, "agent", "search", "cedar"); !strings.Contains(out, "Revised cedar") {
		t.Fatal(out)
	}
}

func TestVaultMove(t *testing.T) {
	home, dir, n := publicationHome(t, "first")
	runProject(t, 0, "memory", "push", n.ID)
	if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Moved.md")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "Another/Moved.md", "another copy")
	runProject(t, 1, "vault", "review", n.ID, "--moved-to", "../Moved.md")
	args := []string{"vault", "review", n.ID, "--moved-to", "Moved.md"}
	approve := func() []string {
		out := runProject(t, 0, args...)
		_, token, ok := strings.Cut(out, "--approve ")
		if !ok || !strings.Contains(out, "Relink Work/Plan.md to Moved.md") {
			t.Fatal(out)
		}
		return append(args, "--approve", strings.TrimSpace(token))
	}
	stale := approve()
	write(t, dir, "Moved.md", "changed")
	runProject(t, 1, stale...)
	runProject(t, 0, approve()...)
	if r := runRefresh(t); r.VaultMissing != 0 || r.Unchanged != 2 || r.New != 0 || len(r.Conflicts) > 0 {
		t.Fatal(r)
	}
	got := vaultRecords(t)
	if len(got) != 2 {
		t.Fatal("missing private snapshot")
	}
	for _, note := range got {
		if note.ID == n.ID && (note.Content != "changed" || note.Extensions["native.path"] != "Moved.md") {
			t.Fatal("incorrect relink")
		}
	}
	runProject(t, 0, "vault", "disconnect", "--apply")
	runProject(t, 0, "vault", "connect", dir, "--note", "Moved.md", "--apply")
	if len(vaultRecords(t)) != 2 {
		t.Fatal("duplicate after reconnecting moved note")
	}

	// An edit from a second machine still needs review at the old path.
	root := filepath.Join(home, ".cairn")
	other := machine(t)
	other(0, "pull", "--root", root, n.ID)
	other(0, "update", "--revision", "1", n.ID, "edited elsewhere")
	other(0, "push", "--root", root, n.ID)
	if r := runRefresh(t); len(r.Conflicts) != 1 || r.VaultPending != 0 {
		t.Fatal(r)
	}
	if m := pendingMemory(t); m.ID != n.ID || !m.Blocked || privateVersion(t, n.ID).Content != "changed" {
		t.Fatal("conflicting export replaced moved note")
	}
}

func TestDivergentRestoreNeedsReview(t *testing.T) {
	first, _, n := publicationHome(t, "portable")
	runProject(t, 0, "memory", "push", n.ID)
	second := detectionHome(t)
	t.Chdir(second)
	if err := os.CopyFS(filepath.Join(second, ".cairn"), os.DirFS(filepath.Join(first, ".cairn"))); err != nil {
		t.Fatal(err)
	}
	runRefresh(t)
	other := filepath.Join(second, "Different")
	write(t, other, reviewPath, "vault edit")
	runProject(t, 0, "vault", "connect", other, "--apply")
	if r := runRefresh(t); r.VaultPending != 1 || r.New != 0 {
		t.Fatal(r)
	}
	got := vaultRecords(t)
	if len(got) != 1 || got[0].ID != n.ID || got[0].Content != "portable" {
		t.Fatal("guessed at divergent versions")
	}
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepVault)...)
	if r := runRefresh(t); len(r.Conflicts) != 0 || r.New != 0 || r.Updated != 0 {
		t.Fatal(r)
	}
}
