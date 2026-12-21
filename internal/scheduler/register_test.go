package scheduler_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/internal/scheduler"
)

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
