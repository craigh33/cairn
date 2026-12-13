package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func install(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, diagnostic bytes.Buffer
	cmd := cli.Command("test", &out, &diagnostic, nil, nil)
	cmd.SetArgs(append([]string{"install"}, args...))
	if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diagnostic); code != want {
		t.Fatalf("install status %d, expected %d: %s", code, want, diagnostic.String())
	}
	return out.String()
}

func TestUserInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("PATH", "")
	path := filepath.Join(home, ".local", "bin", "cairn")
	if runtime.GOOS == "windows" {
		path = filepath.Join(home, "Programs", "Cairn", "cairn.exe")
	}
	if msg := install(t, 0); !strings.Contains(msg, path) || !strings.Contains(msg, "PATH") {
		t.Fatal(msg)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("unexpected mode: %v", info.Mode())
	}
	install(t, 0)
	again, err := os.Stat(path)
	if err != nil || !os.SameFile(info, again) {
		t.Fatal("repeat install changed binary")
	}
	if _, err = os.Stat(filepath.Join(home, ".cairn")); !os.IsNotExist(err) {
		t.Fatal("install created library")
	}
}

func TestInstallCollision(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	name := "cairn"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("other program"), 0o700); err != nil {
		t.Fatal(err)
	}
	install(t, 1, "--dir", dir)
	install(t, 1, "--dir", dir, "--replace")
	if data, err := os.ReadFile(path); err != nil || string(data) != "other program" {
		t.Fatal("changed unrelated file")
	}
	if runtime.GOOS != "windows" {
		dst := t.TempDir()
		if err := os.Symlink(path, filepath.Join(dst, name)); err != nil {
			t.Fatal(err)
		}
		install(t, 1, "--dir", dst, "--replace")
	}
}
