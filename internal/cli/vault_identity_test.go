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
