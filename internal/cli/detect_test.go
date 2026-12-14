package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/discovery"
)

func detectionHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, key := range []string{"PATH", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "CAIRN_ROOT"} {
		t.Setenv(key, "")
	}
	return home
}

func runDetect(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, nil, nil)
	cmd.SetArgs(append([]string{"detect"}, args...))
	if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag); code != want {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	for _, s := range []string{os.Getenv("HOME"), "SYNTHETIC_PRIVATE"} {
		if strings.Contains(out.String()+diag.String(), s) {
			t.Fatal("leaked private value")
		}
	}
	return out.String()
}

func detected(t *testing.T, args ...string) []discovery.Provider {
	t.Helper()
	var data []discovery.Provider
	if err := json.Unmarshal([]byte(runDetect(t, 0, append(args, "--json")...)), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDetectCleanHome(t *testing.T) {
	home := detectionHome(t)
	got := detected(t)
	if len(got) != 5 {
		t.Fatal(got)
	}
	for _, p := range got {
		if p.Scope != "personal" || p.Status != "not detected" || p.Memory != "reviewed Markdown" {
			t.Fatal(p)
		}
	}
	if !got[2].NeedsProject {
		t.Fatal("personal Cursor scan offered")
	}
	if !strings.Contains(runDetect(t, 0), "requires project") {
		t.Fatal("missing capability hints")
	}
	runDetect(t, 2, "--repo", home)
	runDetect(t, 2, "--personal", "--repo", home, "--project", "demo")
	if entries, err := os.ReadDir(home); err != nil || len(entries) > 0 {
		t.Fatalf("detect wrote local state: %v", err)
	}
}

func TestDetectSavedScopeAndOverrides(t *testing.T) {
	home := detectionHome(t)
	repo := filepath.Join(home, "demo")
	write(t, repo, ".claude/rules/test.md", "SYNTHETIC_PRIVATE")
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex','claude']\n")
	write(t, home, ".local/state/cairn/profile.toml", "version=1\nproject='demo'\nrepository='"+repo+"'\n")
	write(t, home, "custom/memories_v2/AGENTS.md", "SYNTHETIC_PRIVATE")
	write(t, home, ".claude/CLAUDE.md", "SYNTHETIC_PRIVATE")
	t.Setenv("CODEX_HOME", filepath.Join(home, "custom"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "empty"))
	got := detected(t)
	if len(got) != 2 || got[0].Tool != "codex" || got[0].Configured || !got[1].Configured || got[0].Scope != "project" {
		t.Fatal(got)
	}
	personal := detected(t, "--personal")
	if !personal[0].Configured || personal[1].Configured || personal[1].Scope != "personal" {
		t.Fatal(personal)
	}
	runDetect(t, 1, "--repo", filepath.Join(home, "custom", "memories_v2"), "--project", "demo")
}

func TestDetectDoesNotExecute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	home := detectionHome(t)
	bin := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(bin, "claude"),
		[]byte("#!/bin/sh\n: > \"$HOME/ran\"\nexit 99\n"),
		0o700,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if got := detected(t); !got[0].Installed || got[0].Configured {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(home, "ran")); !os.IsNotExist(err) {
		t.Fatal("executable started")
	}
	t.Setenv("PATH", "")
	if got := detected(t); got[0].Installed {
		t.Fatal("stale PATH detection")
	}
}
