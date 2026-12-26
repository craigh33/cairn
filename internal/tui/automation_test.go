package tui_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/filesystem"
)

func TestAutomationSchedule(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('b')
	s.show("Backup & automation")
	s.press('s')
	s.show("Background sync · Off")
	s.press(tea.KeyEsc)
	s.press('t')
	s.press(tea.KeyEnter)
	s.show("Every 15m")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn/schedule.json")); !os.IsNotExist(err) {
		t.Fatal("cancel registered a timer")
	}
	s.press('n')
	s.show("Sync now?")
	s.complete(s.press('y'))
	s.show("Sync finished")
	s.press('s')
	s.show("Last success")
	s.press(tea.KeyEsc)
	lock, err := filesystem.TryLock(filepath.Join(home, ".local/state/cairn"), "refresh.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	s.press('n')
	s.complete(s.press('y'))
	s.show("Refresh already running")
	s.press(tea.KeyEsc)
	s.show("Overview")
}

func TestAutomationExport(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.model.Init())
	s.press('b')
	s.complete(s.press('e'))
	s.show("[ ] Portable settings")
	s.press('a')
	s.show("[x] Portable settings")
	s.press('x')
	s.show("[ ] Portable settings")
	s.press(' ')
	s.show("[x] Portable settings")
	for _, confirm := range []bool{false, true} {
		s.press(tea.KeyEnter)
		for _, r := range "copy" {
			s.press(r)
		}
		s.complete(s.press(tea.KeyEnter))
		s.show("Write new configuration?")
		s.show("settings.toml")
		if confirm {
			s.complete(s.press('y'))
			s.show("Configuration saved")
		} else {
			s.press(tea.KeyEsc)
			if _, err := os.Stat(filepath.Join(home, "copy")); !os.IsNotExist(err) {
				t.Fatal("cancel wrote a config")
			}
		}
	}
	for _, file := range []string{"settings.toml", "cairn.json"} {
		if _, err := os.Stat(filepath.Join(home, "copy", file)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAutomationBackup(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('b')
	s.press('g')
	for _, r := range "git@example.org:team/test.git" {
		s.press(r)
	}
	s.press(tea.KeyEnter)
	s.show("Base branch")
	s.press(tea.KeyEnter)
	s.show("Working branch")
	s.press(tea.KeyEnter)
	s.show("Nothing will be pushed")
	s.complete(s.press('y'))
	s.show("Git destination saved")
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn/repo.json")); err != nil {
		t.Fatal(err)
	}
}

func TestBackupAddress(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('b')
	s.show("Set direct Git destination")
	s.show("Set GitHub pull request destination")
	file := filepath.Join(home, ".local/state/cairn/repo.json")
	s.press('h')
	s.show("GitHub repository")
	for _, r := range "team/dotfiles" {
		s.press(r)
	}
	s.press(tea.KeyEnter)
	s.show("Base branch")
	s.press(tea.KeyEnter)
	s.show("Working branch")
	s.press(tea.KeyEnter)
	s.show("Save GitHub PR destination?")
	s.show("Nothing will be pushed")
	s.show("Base main · Working branch cairn · .cairn/")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("cancel saved a destination", err)
	}

	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	for _, value := range []string{"team/dotfiles", "-team", "-review"} {
		for _, r := range value {
			s.press(r)
		}
		s.press(tea.KeyEnter)
	}
	s.show("Base main-team · Working branch cairn-review · .cairn/")
	s.complete(s.press('y'))
	s.show("Choose Preview Git backup")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		backup.Binding

		GitHub string `json:"github"`
	}
	if err = json.Unmarshal(data, &b); err != nil || !b.Review || b.GitHub != "team/dotfiles" ||
		b.Remote != "" || b.Binding.Validate() == nil ||
		b.Base != "main-team" || b.Branch != "cairn-review" || b.Folder != ".cairn" {
		t.Fatal("wrong backup destination", b, err)
	}
	s.complete(s.press('u'))
	s.show("install GitHub CLI")
	s.show("Preview Git backup")
}

func TestReviewBackup(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	remote := filepath.Join(t.TempDir(), "backup.git")
	cmd := exec.CommandContext(t.Context(), git, "init", "--bare", "--template=", "-b", "main", remote)
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + filepath.Dir(git),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.model.Init())
	s.press('b')
	s.press('g')
	for _, r := range remote {
		s.press(r)
	}
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.complete(s.press('u'))
	s.show("Push directly to the working branch?")
	s.show(".cairn/cairn.json")
	s.press(tea.KeyEsc)
	if _, err = os.Stat(filepath.Join(remote, "refs/heads/cairn")); !os.IsNotExist(err) {
		t.Fatal("cancel pushed a backup", err)
	}
	s.complete(s.press('u'))
	s.complete(s.press('y'))
	s.show("Backup pushed")
	s.complete(s.press('u'))
	s.show("No changes.")
	s.press(tea.KeyEsc)
	s.show("Preview Git backup")
}

func TestRestoreBackup(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, home := fresh(t)
	t.Setenv("PATH", filepath.Dir(git))
	author := t.TempDir()
	remote := filepath.Join(t.TempDir(), "backup.git")
	const manifest = `{
  "version": 1,
  "entries": []
}
`
	fixture(t, author, ".cairn/cairn.json", manifest)
	fixture(t, author, "other.txt", "unrelated")
	env := []string{
		"PATH=" + filepath.Dir(git), "HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	for _, args := range [][]string{
		{"init", "--template=", "-b", "trunk"},
		{"add", "."},
		{"commit", "-m", "Merged backup"},
		{"checkout", "-b", "later"},
		{"commit", "--allow-empty", "-m", "Next commit"},
		{"clone", "--bare", "--template=", ".", remote},
	} {
		cmd := exec.CommandContext(t.Context(), git,
			append([]string{"-c", "user.name=Fixture", "-c", "user.email=test@example.invalid"}, args...)...)
		cmd.Dir, cmd.Env = author, env
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
	}
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 130, Height: 35})
	s.press('b')
	s.show("Restore Git backup")
	s.press('b')
	s.show("Check Git destination")
	s.press('g')
	for _, value := range []string{remote, "trunk", "working"} {
		s.model.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		s.model.Update(tea.PasteMsg{Content: value})
		s.press(tea.KeyEnter)
	}
	s.show("Base trunk · Working branch working")
	s.complete(s.press('y'))
	s.press('b')
	s.show("Working branch · working")
	s.show("Base branch · trunk")
	s.press(tea.KeyEnter)
	s.show("New or empty directory for working")
	s.model.Update(tea.PasteMsg{Content: "copy"})
	s.complete(s.press(tea.KeyEnter))
	s.show("working branch missing")
	s.show("Base branch · trunk")
	s.press(tea.KeyDown)
	dir := filepath.Join(home, "copy")
	for _, action := range []string{"cancel", "move", "restore"} {
		s.press(tea.KeyEnter)
		s.show("New or empty directory for trunk")
		s.model.Update(tea.PasteMsg{Content: "copy"})
		s.complete(s.press(tea.KeyEnter))
		s.show("Restore Git backup?")
		s.show("backup.git")
		s.show("Branch trunk (base) at")
		s.show("copy")
		s.show("cairn.json")
		s.show("› Cancel")
		switch action {
		case "cancel":
			s.press(tea.KeyEsc)
		case "move":
			cmd := exec.CommandContext(t.Context(), git, "-C", remote, "update-ref", "refs/heads/trunk", "later")
			cmd.Env = env
			if data, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(data))
			}
			s.complete(s.press('y'))
			s.show("backup changed")
		case "restore":
			s.complete(s.press('y'))
			s.show("Backup restored")
			continue
		}
		if _, err = os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("wrote without a current approval", action, err)
		}
	}
	if data, e := os.ReadFile(filepath.Join(dir, "cairn.json")); e != nil || string(data) != manifest {
		t.Fatal("restored manifest", e, string(data))
	}
	if _, err = os.Stat(filepath.Join(dir, "other.txt")); !os.IsNotExist(err) {
		t.Fatal("restored an unrelated file", err)
	}
}

func TestExportSelection(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Check reviews"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " before merging"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.press('b')
	s.complete(s.press('e'))
	s.press('l')
	s.show("[x] personal · note")
	s.show("[ ] personal · Private copy")
	s.show("[ ] Portable settings")
	s.press(' ')
	s.show("[ ] personal · note")
	s.show("[x] personal · Private copy")
	s.press('a')
	s.show("[x] personal · note")
	s.show("[ ] personal · Private copy")
	s.show("[x] Portable settings")
}
