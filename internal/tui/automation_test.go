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
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestAutomationPaging(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('b')
	s.model.Update(tea.WindowSizeMsg{Width: 54, Height: 16})
	s.show("Publish · 1 of 14")
	s.show("› e   Export → New config")
	s.show("No Git push recorded here")
	s.press(tea.KeyPgDown)
	s.show("Back up · 7 of 14")
	s.show("› d   Two-way Git sync")
	s.press(tea.KeyDown)
	s.show("Restore · 8 of 14")
	s.show("› b   Restore Git backup")
	s.press(tea.KeyEnd)
	s.show("Schedule · 14 of 14")
	s.show("› x   Disable background sync")
	s.press(tea.KeyPgUp)
	s.show("Restore · 8 of 14")
	s.press(tea.KeyHome)
	s.show("Publish · 1 of 14")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 32})
	for _, section := range []string{"PUBLISH", "BACK UP", "RESTORE", "SCHEDULE"} {
		s.show(section)
	}
}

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

func resolvedHome(t *testing.T, home string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestAutomationExport(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	resolved := resolvedHome(t, home)
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 32})
	s.press('b')
	s.complete(s.press('e'))
	s.show("[ ] Portable settings")
	s.press('a')
	s.show("[✓] Portable settings")
	s.press('x')
	s.show("[ ] Portable settings")
	s.press(' ')
	s.show("[✓] Portable settings")
	for _, confirm := range []bool{false, true} {
		s.press(tea.KeyEnter)
		for _, r := range "~/copy" {
			s.press(r)
		}
		s.complete(s.press(tea.KeyEnter))
		s.show("Write new configuration?")
		s.show("New configuration · " + filepath.Join(resolved, "copy"))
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
	if _, err := os.Lstat("~"); !os.IsNotExist(err) {
		t.Fatal("export created a literal ~ in the checkout", err)
	}
	for _, file := range []string{"settings.toml", "cairn.json"} {
		if _, err := os.Stat(filepath.Join(home, "copy", file)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDestinationInput(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 32})
	s.press('b')
	s.complete(s.press('e'))
	for _, tc := range []struct{ path, want string }{
		{"~/garden", "choose a new or empty directory"},
		{"~/.cairn/copy", "separate from the current library"},
	} {
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: tc.path})
		s.complete(s.press(tea.KeyEnter))
		s.show(tc.want)
	}
	resolved := resolvedHome(t, home)
	for _, path := range []string{"copy", filepath.Join(home, "garden", "copy")} {
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: path})
		s.complete(s.press(tea.KeyEnter))
		s.show("New configuration · " + filepath.Join(resolved, "garden", "copy"))
		s.press(tea.KeyEsc)
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "~/copy"})
	if s.press(tea.KeyEnter) != nil {
		t.Fatal("started preview without a home directory")
	}
	s.show("Home directory unavailable")
	s.show("New configuration directory")
}

func TestPublishModule(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[
		{"id":"decision","kind":"note","path":"personal/memories/decision.md","scope":{},"source":{"tool":"cairn","format":"markdown"},"revision":1,"updated":"2026-01-01T00:00:00Z"},
		{"id":"check-migrations","kind":"skill","path":"personal/skills/check-migrations","scope":{},"source":{"tool":"cairn","format":"agent-skills"},"revision":1,"updated":"2026-01-01T00:00:00Z"}
	]}`)
	fixture(t, home, ".cairn/personal/memories/decision.md", "Add columns before removing old ones.")
	fixture(t, home, ".cairn/personal/skills/check-migrations/SKILL.md",
		"---\nname: check-migrations\ndescription: Check migrations.\n---\nReview the rollback plan.")
	const script = "skills/check-migrations/scripts/example.sh"
	fixture(t, home, ".cairn/personal/"+script, "# Script for review only")
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 128, Height: 45})
	s.press('b')
	s.press(tea.KeyDown)
	s.show("› m   Export → Publish module")
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.show("All projects")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("Publish module · ID decision")
	s.show("› [ ] personal · Portable memory · Add columns before removing old ones.")
	s.show("[ ] personal · Portable skill · check-migrations")
	s.press(' ')
	s.press(tea.KeyDown)
	s.show("Publish module · ID check-migrations")
	s.press(' ')
	s.show("› [✓]")
	s.model.Update(tea.WindowSizeMsg{Width: 128, Height: 45})
	dir := filepath.Join(home, "team")
	for _, action := range []string{"cancel", "change", "save"} {
		s.press(tea.KeyEnter)
		s.show("Local catalogue directory")
		s.model.Update(tea.PasteMsg{Content: "~/team"})
		s.press(tea.KeyEnter)
		s.show("Module ID")
		s.model.Update(tea.PasteMsg{Content: "onboarding"})
		s.press(tea.KeyEnter)
		s.show("README licence")
		s.model.Update(tea.PasteMsg{Content: "Team use"})
		s.complete(s.press(tea.KeyEnter))
		s.show("Create local module onboarding?")
		s.show("All projects")
		s.show("Add columns before removing old ones.")
		s.show("Team use")
		s.show("Review the rollback plan.")
		s.show("Script for review only")
		s.show("› Cancel")
		switch action {
		case "cancel":
			s.press(tea.KeyEnter)
		case "change":
			fixture(t, home, ".cairn/personal/"+script, "# Script for review only · revised")
			s.complete(s.press('y'))
		case "save":
			s.show("revised")
			s.complete(s.press('y'))
			s.show("Module saved locally")
			s.show("commit the module before subscribing")
			s.show("Run from")
			s.show("cairn source add")
			continue
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("wrote without current approval", err)
		}
	}
	for _, path := range []string{"cairn.json", "memories/decision.md", script} {
		if _, err := os.Stat(filepath.Join(dir, "modules/onboarding", path)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublishEmptyModule(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('b')
	for _, title := range []string{"Create local module tools?", "Update existing module tools?"} {
		s.complete(s.press('m'))
		s.show("No local entries")
		s.press(tea.KeyDown)
		s.press(' ')
		s.press(tea.KeyEnter)
		for _, value := range []string{"team", "tools"} {
			s.model.Update(tea.PasteMsg{Content: value})
			s.press(tea.KeyEnter)
		}
		s.complete(s.press(tea.KeyEnter))
		s.show(title)
		s.complete(s.press('y'))
		s.show("Module saved locally")
		s.press(tea.KeyEsc)
	}
	if _, err := os.Stat(filepath.Join(home, "team/modules/tools/cairn.json")); err != nil {
		t.Fatal(err)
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
	s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 32})
	s.press('l')
	s.show("Last Git backup")
	s.show("UTC · cairn · " + remote + "/.cairn")
	s.press(tea.KeyEsc)
	s.show("Last push")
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
	t.Chdir(author)
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 35})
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
	s.press('?')
	s.show("w Working branch · working")
	s.show("b Base branch · trunk")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("New or empty directory for working")
	s.model.Update(tea.PasteMsg{Content: "copy"})
	s.complete(s.press(tea.KeyEnter))
	s.show("working branch missing")
	s.show("Base branch · trunk")
	s.press(tea.KeyDown)
	dir := filepath.Join(resolvedHome(t, home), "copy")
	for _, action := range []string{"cancel", "move", "restore"} {
		s.press(tea.KeyEnter)
		s.show("New or empty directory for trunk")
		s.model.Update(tea.PasteMsg{Content: "~/copy"})
		s.complete(s.press(tea.KeyEnter))
		s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
		s.show("Restore into " + filepath.VolumeName(dir) + string(filepath.Separator))
		s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 35})
		s.show("Restore Git backup?")
		s.show("New or empty directory only · Current library unchanged")
		s.show("backup.git")
		s.show("Branch trunk (base) at")
		s.show("Restore into " + dir)
		s.show("cairn.json")
		s.show("› Cancel")
		switch action {
		case "cancel":
			s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 35})
			s.show("New or empty directory only ·\n  Current library unchanged")
			s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 35})
			s.show("New or empty directory only · Current library unchanged")
			s.press('?')
			if s.press('y') != nil {
				t.Fatal("help approved a restore")
			}
			s.press(tea.KeyEsc)
			s.show("Restore Git backup?")
			s.show("› Cancel")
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
	if _, err = os.Lstat("~"); !os.IsNotExist(err) {
		t.Fatal("restore created a literal ~ in the checkout", err)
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
	s.show("[✓] personal · note")
	s.show("[ ] personal · Private copy")
	s.show("[ ] Portable settings")
	s.press(' ')
	s.show("[ ] personal · note")
	s.show("[✓] personal · Private copy")
	s.press('a')
	s.show("[✓] personal · note")
	s.show("[ ] personal · Private copy")
	s.show("[✓] Portable settings")
	s.press(tea.KeyEsc)
	s.complete(s.press('m'))
	s.show("[ ] personal · Private memory")
	s.show("[ ] personal · Portable memory")
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(' ')
	s.show("[ ] personal · Portable memory")
	s.show("[✓] personal · Private memory")
	s.press('x')
	s.show("[ ] personal · Private memory")
}

func TestExportKey(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	svc := service.NewMemories(importStore(t))
	n, err := svc.Add(t.Context(), models.Scope{}, "Original")
	if err != nil {
		t.Fatal(err)
	}
	s.press('b')
	for _, after := range []bool{false, true} {
		s.complete(s.press('e'))
		s.show("[ ] personal · Private copy")
		s.press(' ')
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: "copy"})
		if after {
			s.complete(s.press(tea.KeyEnter))
			s.show("Write new configuration?")
		}
		n, err = svc.Update(t.Context(), n.ID, n.Revision, n.Content+" edited")
		if err != nil {
			t.Fatal(err)
		}
		if after {
			s.complete(s.press('y'))
		} else {
			s.complete(s.press(tea.KeyEnter))
		}
		s.show("Private copy changed")
		if _, err = os.Stat(filepath.Join(home, "copy")); !os.IsNotExist(err) {
			t.Fatal("wrote an unselected revision")
		}
	}
	s.complete(s.press('e'))
	s.show("[ ] personal · Private copy")
	s.show("r3")
}
