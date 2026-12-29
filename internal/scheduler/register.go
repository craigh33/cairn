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
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	darwin          = "darwin"
	label           = "io.github.craigh33.cairn.sync"
	timer           = "cairn-sync.timer"
	serviceNotFound = 113
	installTimeout  = 20 * time.Second
)

var errAgentInactive = errors.New("cannot start the user LaunchAgent")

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
	// Use Homebrew’s formula link so the timer survives removal of the old keg.
	resolved, err := filepath.EvalSymlinks(bin)
	switch {
	case !enabled && errors.Is(err, os.ErrNotExist):
		// An upgrade can remove the running executable while the menu is open.
		resolved = bin
	case err != nil:
		return errors.New("cannot resolve the installed Cairn command")
	}
	keg := filepath.Dir(filepath.Dir(resolved))
	formula := filepath.Base(filepath.Dir(keg))
	cellar := filepath.Dir(filepath.Dir(keg))
	var previous string
	if filepath.Base(cellar) == "Cellar" && slices.Contains([]string{"cairn", "cairn-rc"}, formula) &&
		resolved == filepath.Join(keg, "bin", "cairn") {
		prefix := filepath.Dir(cellar)
		bin = filepath.Join(prefix, "opt", formula, "bin", "cairn")
		if target, e := filepath.EvalSymlinks(bin); enabled && (e != nil || target != resolved) {
			return errors.New("check the Homebrew opt link for this formula before enabling the schedule")
		}
		previous = "/Cellar/" + formula + "/[0-9][a-zA-Z0-9_.+-]*/bin/cairn"
		if linked, e := filepath.EvalSymlinks(filepath.Join(prefix, "bin", "cairn")); e == nil && linked == resolved {
			previous += "|/bin/cairn"
		}
	}
	files, err := Units(runtime.GOOS, bin)
	if err != nil {
		return err
	}
	unloaded, err := checkFiles(ctx, home, files, enabled, formula, previous)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case darwin:
		err = launchAgent(ctx, filepath.Join(home, files[0].Path), enabled, unloaded)
	default:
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
	case darwin:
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

func checkFiles(
	ctx context.Context,
	home string,
	files []models.File,
	enabled bool,
	formula, previous string,
) (bool, error) {
	var legacy *regexp.Regexp
	if previous != "" {
		// Only the executable path may differ from a previously generated job.
		current := "/opt/" + formula + "/bin/cairn"
		data := string(files[0].Data)
		pos := strings.LastIndex(data, current)
		prefix := regexp.QuoteMeta(data[:pos])
		suffix := regexp.QuoteMeta(data[pos+len(current):])
		legacy = regexp.MustCompile(`\A` + prefix + "(?:" + previous + ")" + suffix + `\z`)
	}
	plan := filesystem.NewPlan(home)
	for i, f := range files {
		raw, ok, err := plan.Read(f.Path)
		changed := ok && !bytes.Equal(raw, f.Data)
		if err != nil || changed && (i != 0 || legacy == nil || !legacy.Match(raw)) {
			return false, errors.New("custom or changed schedule file, review it before continuing")
		}
		if !enabled {
			files[i].Data = raw
			continue
		}
		if err = plan.Add(f, raw); err != nil {
			return false, err
		}
	}
	job := files[0]
	prior, replace := plan.Baseline(job.Path)
	if !replace {
		return false, plan.Apply("")
	}
	backup, err := os.MkdirTemp("", "cairn-timer-*")
	if err != nil {
		return false, errors.New("cannot prepare the schedule upgrade")
	}
	defer os.RemoveAll(backup)
	if err = plan.Apply(backup); err != nil || runtime.GOOS != darwin {
		return false, err
	}
	if err = launchAgent(ctx, filepath.Join(home, job.Path), false, false); err == nil {
		return true, nil
	}
	// Keep the on-disk job in sync with the running agent so retry reloads it.
	restore := filesystem.NewPlan(home)
	if e := restore.Add(models.File{Path: job.Path, Data: prior}, job.Data); e != nil {
		return false, errors.Join(err, e)
	}
	return false, errors.Join(err, restore.Apply(backup))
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

func launchAgent(ctx context.Context, path string, enabled, unloaded bool) error {
	domain := "gui/" + strconv.Itoa(os.Getuid())
	if !unloaded {
		//nolint:gosec // The target contains only the numeric user ID and fixed Cairn label.
		err := exec.CommandContext(ctx, "launchctl", "print", domain+"/"+label).Run()
		if exit, ok := errors.AsType[*exec.ExitError](err); err != nil && (!ok || exit.ExitCode() != serviceNotFound) {
			return errors.New("cannot check the user LaunchAgent, check the login session and retry")
		}
		if enabled == (err == nil) {
			return nil
		}
	}
	args := []string{"bootstrap", domain, path}
	if !enabled {
		args = []string{"bootout", domain + "/" + label}
	}
	if exec.CommandContext(ctx, "launchctl", args...).Run() != nil {
		if enabled {
			return errAgentInactive
		}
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
