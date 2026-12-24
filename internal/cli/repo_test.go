package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestRepoBackup(t *testing.T) {
	home := privateHome(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	remote := filepath.Join(t.TempDir(), "bare")
	init := exec.CommandContext(t.Context(), "git", "init", "--bare", "--template=", remote)
	init.Dir = home
	init.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	}
	if err := init.Run(); err != nil {
		t.Fatal(err)
	}
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	note := privateVersion(t, id)
	runProject(t, 1, "repo", "set", remote, "--branch", "main")
	runProject(t, 1, "repo", "set", "https://fake:SECRET@example.org/repo")
	runProject(t, 0, "repo", "set", remote, "--branch", "working")
	preview := runProject(t, 0, "repo", "push", "--dry-run", "--json")
	var p cli.RepoPush
	if err := json.Unmarshal(
		[]byte(preview),
		&p,
	); err != nil || p.Approval == "" || p.Route != "direct" || p.Source != "~/.cairn" ||
		strings.Contains(preview, home) || strings.Contains(preview, remote) ||
		strings.Contains(preview, note.Content) {
		t.Fatal(preview, err)
	}
	runProject(t, 1, "repo", "push", "--approve", "wrong")
	result := runProject(t, 0, "repo", "push", "--approve", p.Approval)
	if !strings.Contains(result, "Working branch working") || !strings.Contains(result, note.Path) ||
		!strings.Contains(result, "Direct Git backup · ~/.cairn") {
		t.Fatal(result)
	}
	again := runProject(t, 0, "repo", "push")
	if !strings.Contains(again, "No changes") {
		t.Fatal(again)
	}
	target := filepath.Join(t.TempDir(), "restore")
	preview = runProject(t, 0, "repo", "restore", target, "--json")
	var revision struct {
		Commit string `json:"commit"`
	}
	err := json.Unmarshal([]byte(preview), &revision)
	if err != nil || revision.Commit == "" || strings.Contains(preview, note.Content) ||
		strings.Contains(preview, home) || strings.Contains(preview, remote) {
		t.Fatal("invalid restore preview", err)
	}
	summary := runProject(t, 0, "repo", "restore", target)
	if !strings.Contains(summary, "--apply --commit "+revision.Commit) {
		t.Fatal(summary)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview wrote restored files")
	}
	second := strings.Fields(runProject(t, 0, "memory", "add", "Remember fir"))[0]
	runProject(t, 0, "memory", "push", second)
	preview = runProject(t, 0, "repo", "push", "--dry-run", "--json")
	if err := json.Unmarshal([]byte(preview), &p); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "push", "--approve", p.Approval)
	runProject(t, 1, "repo", "restore", target, "--apply", "--commit", revision.Commit)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("moved branch wrote restored files")
	}
	preview = runProject(t, 0, "repo", "restore", target, "--json")
	if err := json.Unmarshal([]byte(preview), &revision); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "restore", target, "--apply", "--commit", revision.Commit)
	checkFile(t, filepath.Join(target, note.Path), note.Content)
	checkFile(t, filepath.Join(target, privateVersion(t, second).Path), "Remember fir")
	if _, err := os.Stat(filepath.Join(target, "repo.json")); !os.IsNotExist(err) {
		t.Fatal("restored a private binding")
	}
}
