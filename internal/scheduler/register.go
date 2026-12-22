package scheduler

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	label          = "io.github.craigh33.cairn.sync"
	timer          = "cairn-sync.timer"
	installTimeout = 20 * time.Second
)

// Register changes the current user's native timer. Only an explicit enable
// or disable calls this function. The timer never embeds database credentials.
func Register(ctx context.Context, enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("cannot identify home for user schedule")
	}
	bin, err := os.Executable()
	if err != nil || !filepath.IsAbs(bin) || strings.ContainsAny(bin, "\x00\r\n\"") {
		return errors.New("cannot determine the installed Cairn command")
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	if runtime.GOOS == "windows" {
		return windowsTask(ctx, home, bin, enabled)
	}
	files, err := Units(runtime.GOOS, bin)
	if err != nil {
		return err
	}
	if err = checkFiles(home, files, enabled); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		err = launchAgent(ctx, filepath.Join(home, files[0].Path), enabled)
	} else {
		err = systemTimer(ctx, enabled)
	}
	if err != nil {
		return err
	}
	if !enabled {
		return removeFiles(home, files)
	}
	return nil
}

// Units returns the per-user scheduler files without installing or starting a timer.
func Units(platform, bin string) ([]models.File, error) {
	if !filepath.IsAbs(bin) || strings.ContainsAny(bin, "\x00\r\n\"") {
		return nil, errors.New("invalid schedule executable")
	}
	switch platform {
	case "darwin":
		var escaped bytes.Buffer
		if err := xml.EscapeText(&escaped, []byte(bin)); err != nil {
			return nil, err
		}
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array><string>%s</string><string>schedule</string><string>tick</string></array>
<key>StartInterval</key><integer>60</integer>
<key>ProcessType</key><string>Background</string>
</dict></plist>
`, label, escaped.String())
		return []models.File{{Path: "Library/LaunchAgents/" + label + ".plist", Data: []byte(plist)}}, nil
	case "linux":
		const userUnits = ".config/systemd/user/"
		exe := strings.NewReplacer("%", "%%", "$", "$$", "\\", "\\\\").Replace(bin)
		service := "[Service]\nType=oneshot\nExecStart=\"" + exe + "\" schedule tick\n"
		interval := "[Timer]\nOnStartupSec=1min\nOnUnitActiveSec=1min\nAccuracySec=1s\n\n[Install]\nWantedBy=timers.target\n"
		return []models.File{
			{Path: userUnits + "cairn-sync.service", Data: []byte(service)},
			{Path: userUnits + timer, Data: []byte(interval)},
		}, nil
	default:
		return nil, errors.New("no user timer on this platform, use cairn sync")
	}
}

func checkFiles(home string, files []models.File, enabled bool) error {
	plan := filesystem.NewPlan(home)
	for _, f := range files {
		raw, ok, err := plan.Read(f.Path)
		if err != nil || (ok && !bytes.Equal(raw, f.Data)) {
			return errors.New("custom or changed schedule file, review it before continuing")
		}
		if enabled && !ok {
			if err = plan.Add(f, nil); err != nil {
				return err
			}
		}
	}
	return plan.Apply("")
}

func removeFiles(home string, files []models.File) error {
	root, err := os.OpenRoot(home)
	if err != nil {
		return errors.New("cannot open schedule folder")
	}
	defer root.Close()
	for _, f := range files {
		raw, ok, e := filesystem.NewPlan(home).Read(f.Path)
		if e != nil || ok && (!bytes.Equal(raw, f.Data) || root.Remove(f.Path) != nil) {
			return errors.New("schedule disabled, check the remaining timer files")
		}
	}
	return nil
}

func launchAgent(ctx context.Context, path string, enabled bool) error {
	domain := "gui/" + strconv.Itoa(os.Getuid())
	//nolint:gosec // The target contains only the numeric user ID and fixed Cairn label.
	running := exec.CommandContext(ctx, "launchctl", "print", domain+"/"+label).Run() == nil
	if enabled == running {
		return nil
	}
	args := []string{"bootstrap", domain, path}
	if !enabled {
		args = []string{"bootout", domain + "/" + label}
	}
	if exec.CommandContext(ctx, "launchctl", args...).Run() != nil {
		return errors.New("cannot change the user LaunchAgent, check the login session and retry")
	}
	return nil
}

func systemTimer(ctx context.Context, enabled bool) error {
	verb := "disable"
	if enabled {
		verb = enable
	}
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", verb, "--now", timer}} {
		if exec.CommandContext(ctx, "systemctl", args...).Run() != nil {
			return errors.New("cannot change the systemd user timer, check the user session and retry")
		}
	}
	return nil
}

func windowsTask(ctx context.Context, home, bin string, enabled bool) error {
	name := "Cairn-" + models.StableID("timer", models.Scope{}, home+"\x00"+bin)
	exists := exec.CommandContext(ctx, "schtasks.exe", "/Query", "/TN", name).Run() == nil
	if exists == enabled {
		return nil
	}
	args := []string{"/Delete", "/TN", name, "/F"}
	if enabled {
		args = []string{
			"/Create",
			"/SC",
			"MINUTE",
			"/MO",
			"1",
			"/IT",
			"/TN",
			name,
			"/TR",
			"\"" + bin + "\" schedule tick",
		}
	}
	if exec.CommandContext(ctx, "schtasks.exe", args...).Run() != nil {
		return errors.New("cannot change the current user's scheduled task")
	}
	return nil
}
