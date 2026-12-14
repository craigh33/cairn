package cli_test

import (
	"bytes"
	"os"
	"os/exec"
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
	t.Setenv("HOMEBREW_PREFIX", home)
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

func TestInstallHelp(t *testing.T) {
	t.Parallel()
	help := install(t, 0, "--help")
	if !strings.Contains(help, "Manual downloads only") || !strings.Contains(help, "Homebrew") {
		t.Fatal(help)
	}
}

func makeKeg(t *testing.T, name string) (string, string, string) {
	t.Helper()
	prefix := t.TempDir()
	bin := filepath.Join(prefix, "bin")
	keg := filepath.Join(prefix, "Cellar", name, "1.2.3", "bin")
	for _, dir := range []string{bin, keg} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(keg, "cairn"), []byte("managed"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(keg, "cairn"), filepath.Join(bin, "cairn")); err != nil {
		t.Fatal(err)
	}
	return prefix, bin, keg
}

func TestManagedInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew uses Unix symlinks")
	}
	for _, name := range []string{"cairn", "cairn-rc"} {
		t.Run(name, func(t *testing.T) {
			prefix, bin, keg := makeKeg(t, name)
			t.Setenv("HOMEBREW_PREFIX", "")
			t.Setenv("PATH", bin)
			dst := filepath.Join(prefix, "other")
			var output bytes.Buffer
			command := cli.Command("test", &output, &output, nil, nil)
			command.SetArgs([]string{"install", "--dir", dst, "--replace"})
			if command.ExecuteContext(t.Context()) == nil ||
				!strings.Contains(output.String(), "brew upgrade craigh33/cairn/"+name) {
				t.Fatal(output.String())
			}
			t.Setenv("PATH", "")
			t.Setenv("HOMEBREW_PREFIX", prefix)
			install(t, 1, "--dir", dst)
			if _, err := os.Stat(dst); !os.IsNotExist(err) {
				t.Fatal("created destination")
			}
			t.Setenv("HOMEBREW_PREFIX", "")
			install(t, 1, "--dir", keg, "--replace")
			install(t, 0, "--dir", dst)
		})
	}
}

// Re-execute this test binary through a Homebrew-style link with an empty
// PATH so only the running executable can identify the installation.
func TestInstallFromKeg(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew uses Unix symlinks")
	}
	if os.Getenv("CAIRN_TEST_KEG") == "1" {
		install(t, 1, "--dir", filepath.Join(t.TempDir(), "manual"), "--replace")
		return
	}
	_, bin, keg := makeKeg(t, "cairn-rc")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(keg, "cairn"), data, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(bin, "cairn"), "-test.run=^TestInstallFromKeg$")
	cmd.Env = []string{"CAIRN_TEST_KEG=1", "HOME=" + t.TempDir()}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
