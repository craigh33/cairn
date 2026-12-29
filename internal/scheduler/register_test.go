package scheduler_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/scheduler"
)

type timer struct {
	home, bin, opt, linked, path string
}

func homebrew(t *testing.T, name string) timer {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("Homebrew uses Unix symlinks")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	prefix := filepath.Join(home, "Local & 100%")
	cellar := filepath.Join(prefix, "Cellar", name)
	keg := filepath.Join(cellar, "0.7.0-rc.19")
	bin := filepath.Join(keg, "bin", "cairn")
	opt := filepath.Join(prefix, "opt", name)
	linked := filepath.Join(prefix, "bin", "cairn")
	for _, dir := range []string{filepath.Dir(bin), filepath.Dir(opt), filepath.Dir(linked)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(exe, bin); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(keg, opt); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, linked); err != nil {
		t.Fatal(err)
	}
	const agent = `#!/bin/sh
echo "$1" >> "$HOME/calls"
case "$1" in
  print) test ! -f "$HOME/unknown" || exit 1; test ! -s "$HOME/stopped" || exit 113 ;;
  bootout) test ! -f "$HOME/busy" || exit 1; echo yes > "$HOME/stopped" ;;
  bootstrap) test ! -f "$HOME/reject" || exit 1; : > "$HOME/stopped" ;;
esac
`
	for _, command := range []string{"launchctl", "systemctl"} {
		if err := os.WriteFile(filepath.Join(home, command), []byte(agent), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := filepath.Join(cellar, "0.6.0", "bin", "cairn")
	legacy, err := scheduler.Units(runtime.GOOS, old)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range legacy {
		path := filepath.Join(home, file.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return timer{home, bin, opt, linked, filepath.Join(home, legacy[0].Path)}
}

func (s timer) run(t *testing.T, path, action, wantError string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), path, "-test.run=^TestRegister$")
	cmd.Dir = filepath.Dir(s.bin)
	cmd.Env = []string{"CAIRN_TEST_TIMER=" + action, "HOME=" + s.home, "PATH=" + s.home}
	if output, err := cmd.CombinedOutput(); (err == nil) != (wantError == "") ||
		!bytes.Contains(output, []byte(wantError)) {
		t.Fatalf("%v: %s", err, output)
	}
}

func TestRegister(t *testing.T) {
	t.Parallel()
	action := os.Getenv("CAIRN_TEST_TIMER")
	if os.Getenv("HOME") != os.Getenv("PATH") {
		action = ""
	}
	if action == "repair" {
		p, err := scheduler.Prepare(os.Getenv("HOME"), "local", "enable", time.Hour, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err = p.Apply(t.Context(), scheduler.Register, nil, time.Now); err != nil {
			t.Fatal(err)
		}
		return
	}
	if action != "" {
		if action == "disable-after-upgrade" {
			if err := os.Remove("cairn"); err != nil {
				t.Fatal(err)
			}
		}
		if err := scheduler.Register(t.Context(), action == "enable"); err != nil {
			t.Fatal(err)
		}
		return
	}
	s := homebrew(t, "cairn-rc")
	s.run(t, s.bin, "enable", "")
	expected, err := scheduler.Units(runtime.GOOS, filepath.Join(s.opt, "bin", "cairn"))
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(s.path); err != nil || !bytes.Equal(raw, expected[0].Data) {
		t.Fatal("timer depends on a specific keg", err)
	}
	s.run(t, s.linked, "enable", "")
	log, err := os.ReadFile(filepath.Join(s.home, "calls"))
	if err != nil || runtime.GOOS == "darwin" && string(log) != "print\nbootout\nbootstrap\nprint\n" {
		t.Fatal("expected just one reload", string(log), err)
	}
}

func TestRegisterWriteFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" || os.Geteuid() == 0 {
		t.Skip("needs an unprivileged LaunchAgent directory")
	}
	s := homebrew(t, "cairn")
	dir := filepath.Dir(s.path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	s.run(t, s.linked, "enable", "cannot create temporary file")
	if _, err := os.Stat(filepath.Join(s.home, "stopped")); !os.IsNotExist(err) {
		t.Fatal("stopped the working agent before saving its replacement", err)
	}
}

func TestRegisterRetry(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("LaunchAgents are macOS only")
	}
	s := homebrew(t, "cairn")
	old, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	busy := filepath.Join(s.home, "busy")
	if err := os.WriteFile(busy, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.linked, "enable", "cannot change the user LaunchAgent")
	if got, err := os.ReadFile(s.path); err != nil || !bytes.Equal(got, old) {
		t.Fatal("lost the original job after a failed unload", err)
	}
	if err := os.Remove(busy); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.linked, "enable", "")
	log, err := os.ReadFile(filepath.Join(s.home, "calls"))
	if err != nil || string(log) != "print\nbootout\nprint\nbootout\nbootstrap\n" {
		t.Fatal("retry did not start the replacement", string(log), err)
	}
}

func TestRegisterRestart(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("LaunchAgents are macOS only")
	}
	s := homebrew(t, "cairn")
	now := time.Now()
	p, err := scheduler.Prepare(s.home, "local", "enable", time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), func(context.Context, bool) error { return nil }, nil, time.Now); err != nil {
		t.Fatal(err)
	}
	reject := filepath.Join(s.home, "reject")
	if err = os.WriteFile(reject, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.linked, "repair", "cairn schedule enable --every 1h0m0s")
	p, err = scheduler.Prepare(s.home, "local", "status", 0, now)
	if err != nil || p.Status().Enabled || !p.Status().Next.IsZero() ||
		!strings.Contains(p.Summary(), "schedule enable --every 1h0m0s") {
		t.Fatal(p.Status(), err)
	}
	if _, err = scheduler.Prepare(s.home, "local", "resume", 0, now); err == nil {
		t.Fatal("resumed an unloaded job")
	}
	if err = os.Remove(reject); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.linked, "repair", "")
	p, err = scheduler.Prepare(s.home, "local", "status", 0, now)
	if err != nil || !p.Status().Enabled || p.Status().Next.IsZero() || p.Status().Every != time.Hour ||
		strings.Contains(p.Summary(), "schedule enable") {
		t.Fatal(p.Status(), err)
	}
	log, err := os.ReadFile(filepath.Join(s.home, "calls"))
	if err != nil || string(log) != "print\nbootout\nbootstrap\nprint\nbootstrap\n" {
		t.Fatal("failed to restart", string(log), err)
	}
}

func TestRegisterStatus(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("LaunchAgents are macOS only")
	}
	s := homebrew(t, "cairn")
	s.run(t, s.linked, "repair", "")
	before, err := scheduler.Prepare(s.home, "local", "status", 0, time.Now())
	if err != nil || !before.Status().Enabled {
		t.Fatal(before.Status(), err)
	}
	for _, file := range []string{"unknown", "reject"} {
		if err = os.WriteFile(filepath.Join(s.home, file), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.run(t, s.linked, "repair", "LaunchAgent")
	after, err := scheduler.Prepare(s.home, "local", "status", 0, time.Now())
	if err != nil || after.Status() != before.Status() {
		t.Fatal("changed the schedule after an inconclusive status check", after.Status(), err)
	}
	log, err := os.ReadFile(filepath.Join(s.home, "calls"))
	if err != nil || !bytes.HasSuffix(log, []byte("bootstrap\nprint\n")) {
		t.Fatal("attempted to replace an unverified job", string(log), err)
	}
}

func TestRegisterUpgrade(t *testing.T) {
	t.Parallel()
	s := homebrew(t, "cairn")
	s.run(t, s.bin, "disable-after-upgrade", "")
	if _, err := os.Stat(s.path); !os.IsNotExist(err) {
		t.Fatal("left the job installed after the running executable disappeared", err)
	}
}

func TestRegisterDisable(t *testing.T) {
	t.Parallel()
	s := homebrew(t, "cairn")
	s.run(t, s.linked, "disable", "")
	if _, err := os.Stat(s.path); !os.IsNotExist(err) {
		t.Fatal("left the old job in place", err)
	}
}

func TestRegisterChanged(t *testing.T) {
	t.Parallel()
	s := homebrew(t, "cairn")
	raw, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, ' ')
	if err := os.WriteFile(s.path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.linked, "enable", "custom or changed schedule file")
	s.run(t, s.linked, "disable", "custom or changed schedule file")
	if got, err := os.ReadFile(s.path); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("changed a custom timer", err)
	}
}

func TestRegisterOpt(t *testing.T) {
	t.Parallel()
	s := homebrew(t, "cairn-rc")
	if err := os.Remove(s.opt); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(filepath.Dir(s.linked)), s.opt); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.linked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.linked, []byte("other formula"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.run(t, s.bin, "enable", "check the Homebrew opt link")
	if _, err := os.Stat(filepath.Join(s.home, "calls")); !os.IsNotExist(err) {
		t.Fatal("tried to activate a different binary", err)
	}
}

func TestLaunchAgent(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	exe := filepath.Join(home, "A & B", "cairn")
	files, err := scheduler.Units("darwin", exe)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	f := files[0]
	if !bytes.Contains(f.Data, []byte("A &amp; B")) ||
		!bytes.Contains(f.Data, []byte("<string>schedule</string><string>tick</string>")) ||
		!bytes.Contains(f.Data, []byte("<integer>60</integer>")) {
		t.Fatal("incorrect launchd settings")
	}
	if runtime.GOOS != "darwin" {
		return
	}
	plist := filepath.Join(home, f.Path)
	if err = os.MkdirAll(filepath.Dir(plist), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(plist, f.Data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "/usr/bin/plutil", "-lint", plist)
	cmd.Env = []string{"HOME=" + home}
	if output, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(string(output), e)
	}
}

func TestSystemTimer(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "100% test", "cairn")
	files, err := scheduler.Units("linux", exe)
	if err != nil || len(files) != 2 || !bytes.Contains(files[0].Data, []byte("100%% test")) ||
		!bytes.Contains(files[0].Data, []byte("schedule tick")) ||
		!bytes.Contains(files[1].Data, []byte("OnUnitActiveSec=1min")) {
		t.Fatal("incorrect systemd settings", err)
	}
	if _, err = scheduler.Units("linux", exe+"\nExecStart=test"); err == nil {
		t.Fatal("accepted unsafe executable")
	}
}
