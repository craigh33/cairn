package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestBindRestored(t *testing.T) {
	for _, tc := range []struct {
		name      string
		selection []string
		selected  int
	}{
		{"both", nil, 2},
		{"original", []string{"--note", reviewPath}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, dir, n := publicationHome(t, "first")
			if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Archive.md")); err != nil {
				t.Fatal(err)
			}
			move := []string{"vault", "review", n.ID, "--moved-to", "Archive.md"}
			_, token, _ := strings.Cut(runProject(t, 0, move...), "--approve ")
			runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
			write(t, dir, reviewPath, "second")

			connect := []string{"vault", "connect", dir, "--apply"}
			runProject(t, 0, append(connect, tc.selection...)...)
			runProject(t, 0, "vault", "review")
			if r := runRefresh(t); r.Unchanged != tc.selected || r.VaultPending != 0 {
				t.Fatal(r)
			}
			archive := privateVersion(t, n.ID)
			if archive.Extensions["native.path"] != "Archive.md" || archive.Content != "first" ||
				archive.Revision != 2 {
				t.Fatal("archive replaced")
			}
			if out := runProject(t, 0, "memory", "list"); !strings.Contains(out, "second") {
				t.Fatal("missing replacement")
			}

			runProject(t, 0, "vault", "disconnect", "--apply")
			runProject(t, 0, connect...)
			if r := runRefresh(t); r.Unchanged != 2 || r.VaultPending != 0 || len(vaultRecords(t)) != 2 {
				t.Fatal(r)
			}
		})
	}
}

func TestMatchRestored(t *testing.T) {
	_, dir, n := publicationHome(t, "first")
	if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Archive.md")); err != nil {
		t.Fatal(err)
	}
	move := []string{"vault", "review", n.ID, "--moved-to", "Archive.md"}
	_, token, _ := strings.Cut(runProject(t, 0, move...), "--approve ")
	runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
	runProject(t, 0, "vault", "disconnect", "--apply")
	write(t, dir, "Archive.md", "offline edit")
	runProject(t, 0, "vault", "connect", dir, "--apply")
	notes := vaultRecords(t)
	if len(notes) != 1 || notes[0].ID != n.ID || notes[0].Revision != 3 || notes[0].Content != "offline edit" {
		t.Fatal("lost the relinked identity")
	}
	if r := runRefresh(t); r.Unchanged != 1 || r.VaultPending != 0 {
		t.Fatal(r)
	}

	runProject(t, 0, "vault", "disconnect", "--apply")
	runProject(t, 0, "memory", "update", "--revision", "3", n.ID, "private edit")
	write(t, dir, "Archive.md", "another edit")
	runProject(t, 0, "vault", "connect", dir, "--apply")
	if out := runProject(t, 0, "vault", "review", n.ID); !strings.Contains(out, "both changed") {
		t.Fatal(out)
	}
	if notes = vaultRecords(t); len(notes) != 1 || notes[0].Content != "private edit" {
		t.Fatal("private version changed")
	}
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepVault)...)
	if r := runRefresh(t); r.Unchanged != 1 || r.VaultPending != 0 {
		t.Fatal(r)
	}
}

func TestMatchRestoredVaults(t *testing.T) {
	home, _, first := publicationHome(t, "first vault")
	runProject(t, 0, "vault", "disconnect", "--apply")
	dir := filepath.Join(home, "Other vault")
	write(t, dir, reviewPath, "second vault")
	connect := []string{"vault", "connect", dir, "--apply"}
	runProject(t, 0, connect...)
	var archived string
	for _, n := range vaultRecords(t) {
		if n.Content == "second vault" {
			archived = n.ID
		}
	}
	if archived == "" {
		t.Fatal("lost the second vault's note")
	}
	if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Archive.md")); err != nil {
		t.Fatal(err)
	}
	move := []string{"vault", "review", archived, "--moved-to", "Archive.md"}
	_, token, _ := strings.Cut(runProject(t, 0, move...), "--approve ")
	runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
	write(t, dir, reviewPath, "replacement")
	runProject(t, 0, connect...)
	var replacement string
	for _, n := range vaultRecords(t) {
		if n.Content == "replacement" {
			replacement = n.ID
		}
	}
	if replacement == "" {
		t.Fatal("missing replacement")
	}
	runProject(t, 0, "vault", "disconnect", "--apply")
	write(t, dir, reviewPath, "offline edit")
	runProject(t, 0, connect...)
	if r := runRefresh(t); r.Unchanged != 2 || r.VaultPending != 0 || len(vaultRecords(t)) != 3 {
		t.Fatal(r)
	}
	if privateVersion(t, first.ID).Content != "first vault" || privateVersion(t, archived).Content != "second vault" ||
		privateVersion(t, replacement).Content != "offline edit" {
		t.Fatal("edit applied to the wrong note")
	}

	runProject(t, 0, "vault", "disconnect", "--apply")
	runProject(t, 0, "memory", "push", first.ID)
	runProject(t, 1, connect...)
}

func TestBindRestoredRelink(t *testing.T) {
	home, dir, first := publicationHome(t, "Apricot")
	archive := filepath.Join(dir, "Archive.md")
	write(t, dir, "Archive.md", "Banana")
	connect := []string{"vault", "connect", dir, "--apply"}
	runProject(t, 0, connect...)
	var other string
	for _, n := range vaultRecords(t) {
		if n.Content == "Banana" {
			other = n.ID
		}
	}
	if other == "" {
		t.Fatal("missing original destination")
	}
	runProject(t, 0, append(connect, "--note", reviewPath)...)
	if err := os.Rename(archive, filepath.Join(home, "previous.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, reviewPath), archive); err != nil {
		t.Fatal(err)
	}
	move := []string{"vault", "review", first.ID, "--moved-to", "Archive.md"}
	_, token, _ := strings.Cut(runProject(t, 0, move...), "--approve ")
	runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
	runProject(t, 0, "vault", "disconnect", "--apply")
	write(t, dir, "Archive.md", "Apricot updated")
	runProject(t, 0, connect...)
	if n := privateVersion(t, first.ID); n.Revision != 3 || n.Content != "Apricot updated" {
		t.Fatal("lost the reviewed relink")
	}
	if n := privateVersion(t, other); n.Revision != 1 || n.Content != "Banana" {
		t.Fatal("changed the prior occupant")
	}

	// Moving the relinked copy again releases its former destination.
	if err := os.Rename(archive, filepath.Join(dir, "Moved.md")); err != nil {
		t.Fatal(err)
	}
	move = []string{"vault", "review", first.ID, "--moved-to", "Moved.md"}
	_, token, _ = strings.Cut(runProject(t, 0, move...), "--approve ")
	runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
	runProject(t, 0, "vault", "disconnect", "--apply")
	write(t, dir, "Archive.md", "Banana updated")
	runProject(t, 0, connect...)
	if privateVersion(t, other).Content != "Banana updated" || len(vaultRecords(t)) != 2 {
		t.Fatal("stale link after a second move")
	}
}

func TestBindRestoredDeletion(t *testing.T) {
	home, dir, n := publicationHome(t, "first")
	if err := os.Rename(filepath.Join(dir, reviewPath), filepath.Join(dir, "Archive.md")); err != nil {
		t.Fatal(err)
	}
	move := []string{"vault", "review", n.ID, "--moved-to", "Archive.md"}
	_, token, _ := strings.Cut(runProject(t, 0, move...), "--approve ")
	runProject(t, 0, append(move, "--approve", strings.TrimSpace(token))...)
	runProject(t, 0, "memory", "delete", "--revision", "2", n.ID)
	runProject(t, 0, "vault", "disconnect", "--apply")
	profile, err := os.ReadFile(filepath.Join(home, ".local/state/cairn/obsidian.toml"))
	if err != nil || strings.Contains(string(profile), "Archive.md") || strings.Contains(string(profile), dir) {
		t.Fatal("retained a folder or path after disconnect", err)
	}
	write(t, dir, reviewPath, "replacement")
	runProject(t, 0, "vault", "connect", dir, "--apply")
	got := vaultRecords(t)
	if len(got) != 1 || got[0].Content != "replacement" || got[0].ID == n.ID {
		t.Fatal("reused the deleted identity")
	}
	if r := runRefresh(t); r.VaultConflicts != 1 || r.New != 0 || len(vaultRecords(t)) != 1 {
		t.Fatal("restored a deleted private copy", r)
	}
	if out := runProject(t, 0, "vault", "review", n.ID); !strings.Contains(out, "private copy absent") {
		t.Fatal(out)
	}
	runProject(t, 0, reviewArgs(t, n.ID, cli.KeepVault)...)
	if len(vaultRecords(t)) != 2 || privateVersion(t, n.ID).Content != "first" ||
		privateVersion(t, got[0].ID).Content != "replacement" {
		t.Fatal("explicit restore changed an identity")
	}
}
