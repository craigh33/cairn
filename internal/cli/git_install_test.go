package cli_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/cli"
)

func TestPrepareInstall(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Team guidance")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "next release")
	next := sourceGit(t, repo, "rev-parse", "HEAD")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	const id = "team/rules/shared"
	for _, name := range []string{"enabled", "disabled"} {
		remote := filepath.Join(t.TempDir(), "dotfiles.git")
		sourceGit(t, repo, "init", "--bare", "--template=", "-b", "main", remote)
		var laptop string
		for _, machine := range []string{"laptop", "desktop"} {
			home := privateHome(t)
			t.Chdir(home)
			runProject(t, 0, "sync", "--to", "local", "--apply")
			approvedSource(t, append(add, first)...)
			if machine == "laptop" {
				laptop = home
				approvedSource(t, "module", "correct", id, "--text", "My correction")
			}
			if name == "disabled" {
				approvedSource(t, "module", "disable", "team/rules")
			}
			approvedSource(t, "repo", "sync", "enable", remote)
		}
		approvedSource(t, append(add, next)...)
		note := strings.Fields(runProject(t, 0, "memory", "add", "Unrelated note"))[0]
		runProject(t, 0, "sync")
		approvedSource(t, "repo", "sync", "review")

		t.Setenv("HOME", laptop)
		t.Setenv("USERPROFILE", laptop)
		t.Chdir(laptop)
		_, err := cli.PrepareGitSync(t.Context(), testStore, backup.Binding{})
		if err == nil || !strings.Contains(err.Error(), "cairn source add") ||
			!strings.Contains(err.Error(), next) {
			t.Fatal("expected local pin review instructions", err)
		}
		runProject(t, 0, "repo", "sync", "run")
		if got := privateVersion(t, note).Content; got != "Unrelated note" {
			t.Fatal(got)
		}
		approvedSource(t, append(add, next)...)
		runProject(t, 0, "repo", "sync", "run")
		if name == "disabled" {
			if got := runProject(t, 0, "module", "list"); !strings.Contains(got, "team/rules · disabled") {
				t.Fatal(got)
			}
		} else if got := runProject(t, 0, "memory", "show", id); !strings.Contains(got, "My correction") {
			t.Fatal(got)
		}
	}
}

func TestPrepareInstallDisable(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Team guidance")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "next release")
	next := sourceGit(t, repo, "rev-parse", "HEAD")
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, repo, "init", "--bare", "--template=", "-b", "main", remote)
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	const id = "team/rules/shared"
	laptop := privateHome(t)
	t.Chdir(laptop)
	approvedSource(t, append(add, first)...)
	approvedSource(t, "module", "correct", id, "--text", "My correction")
	approvedSource(t, "repo", "sync", "enable", remote)

	t.Chdir(privateHome(t))
	approvedSource(t, append(add, first)...)
	approvedSource(t, "repo", "sync", "enable", remote)
	approvedSource(t, append(add, next)...)
	approvedSource(t, "module", "disable", "team/rules")
	approvedSource(t, "repo", "sync", "review")

	t.Setenv("HOME", laptop)
	t.Setenv("USERPROFILE", laptop)
	t.Chdir(laptop)
	_, err := cli.PrepareGitSync(t.Context(), testStore, backup.Binding{})
	if err == nil || !strings.Contains(err.Error(), "cairn module disable team/rules") ||
		!strings.Contains(err.Error(), next) {
		t.Fatal("expected disable and pin review instructions", err)
	}
	approvedSource(t, "module", "disable", "team/rules")
	approvedSource(t, append(add, next)...)
	if got := runProject(t, 0, "repo", "sync", "run"); strings.Contains(got, "module/team") {
		t.Fatal(got)
	}
	if got := runProject(t, 0, "module", "list"); !strings.Contains(got, "team/rules · disabled") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "enable", "team/rules")
	if got := runProject(t, 0, "memory", "show", id); !strings.Contains(got, "My correction") {
		t.Fatal(got)
	}
}

func TestGitInstall(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	desktop := privateHome(t)
	folder := filepath.Join(desktop, "team")
	if err := os.CopyFS(folder, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(desktop)
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, desktop, "init", "--bare", "--template=", "-b", "main", remote)
	runProject(t, 0, "memory", "add", "Keep this note")
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	approvedSource(t, "source", "add", folder, "--module", "go-standards", "--skills", "--to", "claude,cursor")
	approvedSource(t, "repo", "sync", "enable", remote)
	skill := filepath.Join(desktop, ".claude/skills/check-migrations/SKILL.md")
	const note = "team/go-standards/decision"
	if _, err := os.Stat(skill); err != nil || !strings.Contains(startWithStore(t, "claude", unavailable), note) {
		t.Fatal("module did not activate", err)
	}
	if err := os.Rename(folder, folder+".offline"); err != nil {
		t.Fatal(err)
	}
	laptop := privateHome(t)
	t.Chdir(laptop)
	runProject(t, 0, "sync")
	approvedSource(t, "repo", "sync", "enable", remote)
	manifest := filepath.Join(laptop, ".cairn", "cairn.json")
	enabled, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	disabled := bytes.Replace(enabled, []byte(`"enabled": true`), []byte(`"enabled": false`), 1)
	if bytes.Equal(enabled, disabled) {
		t.Fatal("module missing")
	}
	for _, change := range [][]byte{disabled, enabled} {
		t.Setenv("HOME", laptop)
		t.Setenv("USERPROFILE", laptop)
		t.Chdir(laptop)
		if err = os.WriteFile(manifest, change, 0o600); err != nil {
			t.Fatal(err)
		}
		approvedSource(t, "repo", "sync", "review")
		t.Setenv("HOME", desktop)
		t.Setenv("USERPROFILE", desktop)
		t.Chdir(desktop)
		approvedSource(t, "repo", "sync", "review")
		if _, err = os.Stat(skill); !os.IsNotExist(err) {
			t.Fatal("kept previously managed skill", err)
		}
		for _, open := range []cli.OpenStore{testStore, unavailable} {
			output := startWithStore(t, "claude", open)
			if strings.Contains(output, note) || !strings.Contains(output, "Keep this note") {
				t.Fatal("unexpected module delivery", output)
			}
		}
	}
}

func TestGitInstallRetry(t *testing.T) {
	repo, pin := pinnedCatalogue(t, "Team guidance")
	remote := filepath.Join(t.TempDir(), "dotfiles.git")
	sourceGit(t, repo, "init", "--bare", "--template=", "-b", "main", remote)
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref", pin}
	desktop := privateHome(t)
	t.Chdir(desktop)
	approvedSource(t, add...)
	approvedSource(t, "module", "correct", "team/rules/shared", "--text", "My correction")
	approvedSource(t, "repo", "sync", "enable", remote)

	t.Chdir(privateHome(t))
	approvedSource(t, add...)
	approvedSource(t, "repo", "sync", "enable", remote)
	approvedSource(t, "module", "disable", "team/rules")
	approvedSource(t, "repo", "sync", "review")

	t.Setenv("HOME", desktop)
	t.Setenv("USERPROFILE", desktop)
	t.Chdir(desktop)
	manifest := filepath.Join(desktop, ".cairn", "cairn.json")
	original, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%x-%x.bak", sha256.Sum256([]byte("cairn.json")), sha256.Sum256(original))
	for _, block := range []string{".cairn/.cairn-preferences.lock", ".local/state/cairn/backups/" + name} {
		args := reviewedSource(t, "repo", "sync", "review")
		if err = os.Mkdir(block, 0o700); err != nil {
			t.Fatal(err)
		}
		runProject(t, 1, args...)
		if err = os.Remove(block); err != nil {
			t.Fatal(err)
		}
		checkFile(t, manifest, string(original))
		if got := runProject(t, 0, "memory", "show", "team/rules/shared"); !strings.Contains(got, "My correction") {
			t.Fatal("failed installation lost local approval", got)
		}
	}
	approvedSource(t, "repo", "sync", "review")
	if got := runProject(t, 0, "module", "list"); !strings.Contains(got, "team/rules · disabled") {
		t.Fatal(got)
	}
}
