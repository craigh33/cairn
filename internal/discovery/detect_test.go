package discovery_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/internal/discovery"
)

func detect(t *testing.T, l discovery.Locations, tools ...string) []discovery.Provider {
	t.Helper()
	result, err := l.Detect(t.Context(), tools)
	if err != nil || len(result) != len(tools) {
		t.Fatalf("detection: %v %v", result, err)
	}
	for i, p := range result {
		if tools[i] != p.Tool {
			t.Fatalf("unexpected provider: %v", p)
		}
	}
	return result
}

func TestSharedMarkers(t *testing.T) {
	t.Setenv("PATH", "")
	l := discovery.Locations{Home: t.TempDir(), Repo: t.TempDir()}
	if err := os.WriteFile(filepath.Join(l.Repo, "AGENTS.md"), []byte("synthetic"), 0o000); err != nil {
		t.Fatal(err)
	}
	providers := detect(t, l, "claude", "codex", "cursor", "kiro", "antigravity")
	for _, p := range providers {
		if p.Configured || p.Installed || !p.Shared || p.Status != "shared" || p.Scope != "project" {
			t.Fatalf("ambiguous shared marker: %+v", p)
		}
	}
	if providers[0].Memory != "Claude topics" || providers[1].Rules || providers[2].NeedsProject {
		t.Fatal("incorrect project capabilities")
	}
}

func TestMarkersAndLinks(t *testing.T) {
	t.Setenv("PATH", "")
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".claude"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, ".kiro"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(home, ".agents")); err != nil {
		t.Skip("cannot create symbolic links")
	}
	providers := detect(t, discovery.Locations{Home: home}, "claude", "codex", "kiro")
	if providers[0].Status != "unavailable" || providers[1].Status != "unavailable" ||
		providers[2].Status != "configured" {
		t.Fatal(providers)
	}
}

func TestMarkerAccessDenied(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	home := t.TempDir()
	locked := filepath.Join(home, "locked")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, 0o700); err != nil {
			t.Error(err)
		}
	})
	inaccessible := filepath.Join(locked, "profile")
	if _, err := os.Lstat(inaccessible); !os.IsPermission(err) {
		t.Skip("permission checks bypassed")
	}
	t.Setenv("PATH", "")
	results := detect(t, discovery.Locations{Home: home, ClaudeHome: inaccessible}, "claude", "kiro")
	if results[0].Status != "access denied" || results[1].Status != "not detected" {
		t.Fatal(results)
	}
}

func TestCancelledDetection(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	results, err := (discovery.Locations{}).Detect(ctx, []string{"claude"})
	if !errors.Is(err, context.Canceled) || len(results) != 0 {
		t.Fatal(results, err)
	}
}
