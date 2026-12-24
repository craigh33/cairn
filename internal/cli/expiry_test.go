package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func TestMemoryExpiries(t *testing.T) {
	path := os.Getenv("PATH")
	home, repo := switchHome(t)
	t.Setenv("PATH", path)
	write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
	sourceGit(t, repo, "init", "--template=")
	sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "initial")
	sourceGit(t, repo, "checkout", "-q", "-b", "feature/hedge")
	sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "hedge")
	tip := sourceGit(t, repo, "rev-parse", "HEAD")
	sourceGit(t, repo, "checkout", "-q", "main")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Wait for hedge"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	args := []string{"memory", "expiry", id, "--branch", "feature/hedge", "--target", "main"}
	runProject(t, 0, reviewedSource(t, args...)...)
	notes := []models.Memory{privateVersion(t, id)}
	if current := cli.MemoryExpiries(t.Context(), prefs, notes)[id]; current.Withheld || current.Unresolved {
		t.Fatal(current)
	}
	sourceGit(t, repo, "branch", "-D", "feature/hedge")
	missing := cli.MemoryExpiries(t.Context(), prefs, notes)[id]
	if missing.Expired || !missing.Unresolved || missing.Withheld {
		t.Fatal("branch deletion is not proof", missing)
	}
	runProject(t, 1, args...)
	t.Chdir(home)
	original := repo + "-original"
	if err := os.Rename(repo, original); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, home, "clone", "--local", original, repo)
	sourceGit(t, repo, "branch", "feature/hedge")
	if other := cli.MemoryExpiries(t.Context(), prefs, notes)[id]; other.Expired || !other.Unresolved ||
		!other.Withheld {
		t.Fatal("accepted a different checkout", other)
	}
	if err := os.Rename(repo, filepath.Join(home, "other")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, repo); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, repo, "branch", "feature/hedge", tip)
	sourceGit(t, repo, "merge", "--no-ff", "feature/hedge", "-m", "done")
	if !cli.MemoryExpiries(t.Context(), prefs, notes)[id].Expired {
		t.Fatal("verified merge did not expire the note")
	}
	stale := reviewedSource(t, "memory", "expiry", id, "--reactivate")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	runProject(t, 1, stale...)
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("a deleted note was delivered")
	}
}
