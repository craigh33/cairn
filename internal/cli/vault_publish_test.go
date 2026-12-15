package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func publicationHome(t *testing.T, content string) (string, string, models.Memory) {
	t.Helper()
	home, _ := switchHome(t)
	folder := filepath.Join(home, "Hill notes")
	write(t, folder, "Work/Plan.md", content)
	runProject(t, 0, "vault", "connect", folder, "--apply")
	var notes []models.Memory
	raw := runProject(t, 0, "memory", "list", "--json")
	if json.Unmarshal([]byte(raw), &notes) != nil || len(notes) != 1 {
		t.Fatal(raw)
	}
	return home, folder, notes[0]
}

func prepare(t *testing.T, id string) cli.VaultPublication {
	t.Helper()
	v, err := cli.OpenVault()
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.PreparePublication(t.Context(), switchStore, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func publishedPath(t *testing.T, folder, preview string) string {
	t.Helper()
	for line := range strings.SplitSeq(preview, "\n") {
		if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
			return filepath.Join(folder, name)
		}
	}
	t.Fatal("no unified diff")
	return ""
}

func checkFile(t *testing.T, name, want string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil || string(data) != want {
		t.Fatalf("unexpected file contents or read failure %v", err)
	}
}

func TestVaultPublishCopies(t *testing.T) {
	home, dir, _ := publicationHome(t, "Private adjacent note")
	const body = "# Daily plan\nUse SQLite."
	add := func() string { return strings.Fields(runProject(t, 0, "memory", "add", body))[0] }
	id, second := add(), add()
	preview := runProject(t, 0, "vault", "publish", id)
	if !strings.Contains(preview, "Vault sync") || !strings.Contains(preview, "+Use SQLite.") ||
		strings.Contains(preview, home) ||
		strings.Contains(preview, "adjacent") {
		t.Fatal(preview)
	}
	name := publishedPath(t, dir, preview)
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("preview wrote a file")
	}
	runProject(t, 0, "vault", "publish", id, "--apply")
	checkFile(t, name, body)
	if out := runProject(t, 0, "vault", "publish", id); !strings.Contains(out, "Already up to date") {
		t.Fatal(out)
	}
	other := publishedPath(t, dir, runProject(t, 0, "vault", "publish", second))
	if other == name {
		t.Fatal("duplicate titles collided")
	}
	write(t, dir, filepath.Base(other), "unrelated")
	runProject(t, 1, "vault", "publish", second, "--apply")
	checkFile(t, other, "unrelated")
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Title changed")
	runProject(t, 0, "vault", "publish", id, "--apply")
	checkFile(t, name, "Title changed")
	write(t, dir, filepath.Base(name), "external edit")
	runProject(t, 1, "vault", "publish", id, "--apply")
	checkFile(t, name, "external edit")
	if r := runRefresh(t); r.VaultNotes != 1 || r.New != 0 {
		t.Fatal("publishing expanded selection", r)
	}
}

func TestVaultPublishImported(t *testing.T) {
	const header = "\ufeff---\r\n# Comment\r\naliases: [Design]\r\ntags: [work]\r\ncustom: yes\r\n---\r\n"
	const tail = "[[Research]] ![[Diagram]] ^block\r\n%%retain%%\r\n"
	const original = header + "Before\r\n" + tail
	home, dir, n := publicationHome(t, original)
	name := filepath.Join(dir, "Work", "Plan.md")
	edit := "After\n" + strings.ReplaceAll(tail, "\r\n", "\n")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, edit)
	if r := runRefresh(t); len(r.Conflicts) != 1 {
		t.Fatal(r)
	}
	preview := runProject(t, 0, "vault", "publish", n.ID)
	if !strings.Contains(preview, "-Before") || !strings.Contains(preview, "+After") ||
		!strings.Contains(preview, "Work/Plan.md") {
		t.Fatal(preview)
	}
	checkFile(t, name, original)
	runProject(t, 0, "vault", "publish", n.ID, "--apply")
	checkFile(t, name, header+"After\r\n"+tail)
	backups, err := filepath.Glob(filepath.Join(home, ".local/state/cairn/backups/*.bak"))
	if err != nil || len(backups) != 1 {
		t.Fatal("missing private backup", err)
	}
	checkFile(t, backups[0], original)
	if r := runRefresh(t); r.Unchanged != 1 || r.Updated != 0 || len(r.Conflicts) > 0 {
		t.Fatal(r)
	}
	if out := runProject(t, 0, "vault", "publish", n.ID, "--apply"); !strings.Contains(out, "Already up to date") {
		t.Fatal(out)
	}
	write(t, dir, "Work/Plan.md", header+"New vault edit\r\n"+tail)
	if r := runRefresh(t); r.Updated != 1 {
		t.Fatal(r)
	}
}

func TestVaultPublishReviewDrift(t *testing.T) {
	_, dir, n := publicationHome(t, "first")
	name := filepath.Join(dir, "Work/Plan.md")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, "second")
	p := prepare(t, n.ID)
	runProject(t, 0, "memory", "update", "--revision", "2", n.ID, "third")
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("accepted stale private note")
	}
	checkFile(t, name, "first")
	p = prepare(t, n.ID)
	write(t, dir, "Work/Plan.md", "concurrent vault edit")
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("overwrote concurrent edit")
	}
	runProject(t, 1, "vault", "publish", n.ID, "--apply")
	checkFile(t, name, "concurrent vault edit")
	write(t, dir, "Work/Plan.md", "first")
	p = prepare(t, n.ID)
	runProject(t, 0, "vault", "disconnect", "--apply")
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("accepted revoked connection")
	}
	checkFile(t, name, "first")
}

func TestVaultPublishReadOnlyAndLink(t *testing.T) {
	home, dir, n := publicationHome(t, "first")
	name := filepath.Join(dir, "Work/Plan.md")
	runProject(t, 0, "memory", "update", "--revision", "1", n.ID, "edited")
	p := prepare(t, n.ID)
	if err := os.Chmod(name, 0o400); err != nil {
		t.Fatal(err)
	}
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("wrote a read-only note")
	}
	checkFile(t, name, "first")
	if err := os.Chmod(name, 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(home, "Different")
	if err := os.Rename(filepath.Dir(name), outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Dir(name)); err != nil {
		t.Skip("symlinks unavailable")
	}
	if p.Apply(t.Context(), switchStore) == nil {
		t.Fatal("followed a link")
	}
	checkFile(t, filepath.Join(outside, "Plan.md"), "first")
}

func TestVaultPublishScopeAndSecrets(t *testing.T) {
	_, dir, _ := publicationHome(t, "baseline")
	for _, text := range []string{"password=example", "file:///tmp/private.md", "system: raw prompt", "/Users/example/.claude/config", "ANTHROPIC_API_KEY=example"} {
		id := strings.Fields(runProject(t, 0, "memory", "add", text))[0]
		runProject(t, 1, "vault", "publish", id, "--apply")
	}
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "other", "Project note"))[0]
	runProject(t, 1, "vault", "publish", id, "--apply")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("unexpected publication", err)
	}
}

func TestVaultPublishOnly(t *testing.T) {
	home, _ := switchHome(t)
	folder := filepath.Join(home, "Notes")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	preview := runProject(t, 0, "vault", "connect", folder, "--publish-only")
	if !strings.Contains(preview, "Publish only") {
		t.Fatal(preview)
	}
	runProject(t, 0, "vault", "connect", folder, "--publish-only", "--apply")
	write(t, folder, "private.md", "Not imported")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Cairn decision"))[0]
	runProject(t, 0, "vault", "publish", id, "--apply")
	if r := runRefresh(t); r.New != 0 || r.VaultNotes != 0 || r.VaultUnavailable {
		t.Fatal(r)
	}
	if status := runProject(
		t,
		0,
		"vault",
		"status",
	); strings.Contains(status, "private.md") ||
		!strings.Contains(status, "Publish only") {
		t.Fatal(status)
	}
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(folder, 0o700); err != nil {
			t.Error(err)
		}
	})
	runProject(t, 0, "memory", "update", "--revision", "1", id, "updated")
	runProject(t, 1, "vault", "publish", id, "--apply")
}
