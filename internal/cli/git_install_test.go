package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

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
