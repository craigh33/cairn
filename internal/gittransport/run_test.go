package gittransport_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/gittransport"
)

func TestIsolatedGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	dir := t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "different")
	t.Setenv("GIT_DIR", elsewhere)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "user.name")
	t.Setenv("GIT_CONFIG_VALUE_0", "SYNTHETIC_PRIVATE")
	if _, err := gittransport.Run(t.Context(), dir, "file", nil, "init", "--bare", "--template=", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(elsewhere); !os.IsNotExist(err) {
		t.Fatal("used inherited repository")
	}
	if raw, err := gittransport.Run(
		t.Context(),
		dir,
		"file",
		nil,
		"config",
		"--get",
		"user.name",
	); err == nil ||
		len(raw) != 0 {
		t.Fatal("used inherited Git config")
	}
	if _, err := gittransport.Run(t.Context(), dir, "ext", nil, "version"); err == nil {
		t.Fatal("accepted unsafe transport")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := gittransport.Run(ctx, dir, "file", nil, "version"); err == nil {
		t.Fatal("ignored cancellation")
	}
}
