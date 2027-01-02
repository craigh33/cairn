package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/service"
)

func (s session) reviewFile(path string) {
	s.t.Helper()
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: path})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.complete(s.press('r'))
}

func TestReviewedFileWithoutProviders(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, "ferry.md", "The ferry stops at Birch Pier.")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.show("Overview")
	manifest := filepath.Join(home, ".cairn", "cairn.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	s.press('a')
	s.show("Choose providers")
	s.press(tea.KeyEsc)
	s.show("Overview")
	s.complete(s.press('i'))
	s.show("Markdown file…")
	s.press(tea.KeyEsc)
	s.show("Overview")
	s.complete(s.press('i'))
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "~/ferry.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Space Pick")
	s.press(' ')
	s.show("Space Pick  r Review")
	s.press('b')
	s.show("Press r to review this file")
	s.complete(s.press('r'))
	s.show("Save private memories?")
	s.show("Markdown file · Personal · Private Memories")
	s.show("The ferry stops at Birch Pier.")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("The ferry stops at Birch Pier.")
	s.show("Source Markdown file · revision 1")
	prefs, err := config.ReadSettings("")
	if err != nil || len(prefs.Enabled()) != 0 {
		t.Fatal("manual import changed provider selection", err)
	}
	if after, err := os.ReadFile(manifest); err != nil || string(before) != string(after) {
		t.Fatal("private import touched the portable library", err)
	}
}

func TestReviewedFileRequiresUnchangedSource(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	if err := os.WriteFile(path, []byte("Reviewed excerpt"), 0600); err != nil {
		t.Fatal(err)
	}
	s.startDiscovery()
	s.reviewFile(path)
	s.show("Save private memories?")
	s.show("Reviewed excerpt")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.reviewFile(path)
	s.show("1 new")
	if err := os.WriteFile(path, []byte("Changed during review"), 0600); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("source changed")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func topicSession(t *testing.T) (session, string, string) {
	t.Helper()
	s, home := fresh(t)
	profile := filepath.Join(home, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", profile)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "sample")
	dir := filepath.Join(profile, "projects", "sample", "memory")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if err = prefs.Change(config.ProjectKey, "demo="+t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err = prefs.Save(config.ProjectKey); err != nil {
		t.Fatal(err)
	}
	s.startDiscovery()
	return s, dir, filepath.Join(prefs.Config.Root, "cairn.json")
}

func (s session) openTopics() {
	s.t.Helper()
	s.complete(s.press('m'))
	s.show("Confirm Claude Code memory directory")
	s.complete(s.press(tea.KeyEnter))
}

func TestClaudeProjectTopicsPrivateImport(t *testing.T) {
	s, dir, manifest := topicSession(t)
	fixture(t, dir, "topic.md", "A private project note")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	review := func() {
		s.openTopics()
		s.show("topic.md")
		s.press(' ')
		s.complete(s.press('r'))
	}
	review()
	s.show("A private project note")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	review()
	s.show("Already up to date")
	s.show("1 unchanged")
	after, err := os.ReadFile(manifest)
	if err != nil || string(before) != string(after) {
		t.Fatalf("unexpected portable manifest change %v", err)
	}
}

func TestReviewedFileLocalSync(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.complete(s.model.Init())
	s.press('u')
	s.complete(s.press('l'))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.reviewFile(filepath.Join(home, "excerpt.md"))
	s.show("Save memories for sync?")
	s.show("Eligible notes will also go to .cairn. No connected agents.")
	if strings.Contains(s.model.View().Content, "Portable Library stays unchanged") {
		t.Fatal("conflicting destination in review")
	}
	s.complete(s.press('y'))
	s.show("1 imported")
	s.press(tea.KeyEsc)
	s.press('u')
	s.show("1 memory · 1 in .cairn")
}

func TestReviewedFileRestore(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.startDiscovery()
	s.reviewFile(path)
	s.complete(s.press('y'))
	s.show("1 imported")
	s.press('d')
	s.complete(s.press('y'))
	s.show("Memory deleted")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(path)
	s.show("deleted locally")
	s.press('i')
	s.show("Resolve private memory?")
	s.complete(s.press('y'))
	s.show("Memory reviewed")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Reviewed excerpt")
}

func TestReviewedFilePrivateEdit(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.startDiscovery()
	s.reviewFile(path)
	s.complete(s.press('y'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " private edit"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(path)
	s.show("source unchanged, kept your private edit")
	s.show("Unchanged · Personal")

	fixture(t, home, "excerpt.md", "Edited upstream")
	s.complete(s.press('s'))
	s.show("Conflict · Personal")
}

func TestPrivateFilterKeepsOnlyExplicitSelections(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "alpha.md", "Alpha source")
	fixture(t, dir, "beta.md", "Beta source")
	fixture(t, dir, "gamma.md", "Unselected source")
	s.openTopics()
	s.show("New · demo")
	s.press('r')
	s.show("Select items with Space first")
	s.press(' ')
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "beta.md"})
	s.press(tea.KeyEnter)
	s.show("1 selected · 1 hidden")
	s.press(tea.KeyEnter)
	s.show("demo · New · Private Memories")
	s.show("Beta source")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.show("2 selected · 1 hidden")
	s.complete(s.press('r'))
	s.show("1 selected outside the filter")
	s.show("2 new · 0 unchanged")
	s.show("Portable Library stays unchanged")
	s.show("Alpha source")
	s.show("Beta source")
	if strings.Contains(s.model.View().Content, "Unselected source") {
		t.Fatal("preview exposed the unselected note")
	}
	s.press(tea.KeyEsc)
	s.show("2 selected · 1 hidden")
	s.press(' ')
	s.show("1 selected · 1 hidden")
	s.complete(s.press('r'))
	s.show("1 new · 0 unchanged")
	s.show("Alpha source")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("Alpha source")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.openTopics()
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "unchanged"})
	s.press(tea.KeyEnter)
	s.show("alpha.md")
	if strings.Contains(s.model.View().Content, "beta.md") || strings.Contains(s.model.View().Content, "gamma.md") {
		t.Fatal("saved a deselected or unselected note")
	}
}

func TestPrivateBlockedTopicAndRescan(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "unsafe.md", "password: private-value")
	s.openTopics()
	s.show("Blocked")
	s.press(' ')
	s.show("Sensitive or invalid note hidden")
	s.press('r')
	s.show("Select items with Space first")
	s.press(tea.KeyEnter)
	s.show("Redact or fix the source")
	if strings.Contains(s.model.View().Content, "private-value") {
		t.Fatal("sensitive topic shown")
	}
	s.press(tea.KeyEsc)
	fixture(t, dir, "unsafe.md", "Redacted\x1b]52;c;payload\a")
	s.complete(s.press('s'))
	s.show("New · demo")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Redacted")
	if strings.Contains(s.model.View().Content, "\x1b]52") {
		t.Fatal("preview contains a terminal escape sequence")
	}
}

func TestPrivateRetryRequiresFreshSelection(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "retry.md", "Before")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "retry.md"))
	fixture(t, home, "retry.md", "After")
	s.complete(s.press('y'))
	s.show("s Rescan")
	s.press('y')
	s.show("source changed")
	s.complete(s.press('s'))
	s.press('r')
	s.show("Select items with Space first")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("After")
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("After")
}

func TestPrivateTopicRetirement(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "topic.md", "Original source")
	s.openTopics()
	s.press(' ')
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Retire from my library")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Memory retired")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.openTopics()
	s.show("Retired")
	s.press(' ')
	s.show("Retired from this library")
	s.press('r')
	s.show("Select items with Space first")
	fixture(t, dir, "topic.md", "Changed source")
	s.complete(s.press('s'))
	s.show("Changed after retirement")
	s.press(' ')
	s.show("Source changed after retirement")
	s.press('r')
	s.show("Select items with Space first")
	fixture(t, dir, "topic.md", "password: private-value")
	s.complete(s.press('s'))
	s.show("Blocked")
	s.press(' ')
	s.show("Sensitive or invalid note hidden")
	checkPrivateCount(t, 0)
}

func TestPrivateTopicConflictAndDuplicate(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "original.md", "Existing source")
	s.openTopics()
	s.press(' ')
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	fixture(t, dir, "original.md", "Changed upstream")
	fixture(t, dir, "repeat.md", "Existing source")
	s.openTopics()
	s.show("Conflict")
	s.show("Duplicate")
	s.press(' ')
	s.show("Compare with the private copy")
	s.press('j')
	s.press(' ')
	s.complete(s.press('r'))
	s.show("0 new · 0 unchanged · 1 skipped")
	s.show("skip duplicate")
	s.show("d Include duplicates")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Existing source")
}

func duplicateReview(t *testing.T) (session, string) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "first.md", "Same decision")
	fixture(t, home, "second.md", "Same decision")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "first.md"))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(filepath.Join(home, "second.md"))
	return s, home
}

func TestPrivateDuplicateChoices(t *testing.T) {
	s, home := duplicateReview(t)
	s.show("0 new · 0 unchanged · 1 skipped")
	s.complete(s.press('d'))
	s.show("1 new · 0 unchanged · 0 skipped")
	s.show("keep duplicate")
	s.show("d Skip duplicates")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
	s.show("skip duplicate")
	s.complete(s.press('d'))
	s.complete(s.press('d'))
	if s.press('y') != nil {
		t.Fatal("scheduled a write with no new notes")
	}
	s.show("0 imported · 0 unchanged · 1 skipped")
	checkPrivateCount(t, 1)
	s.complete(s.press('r'))
	s.complete(s.press('d'))
	s.complete(s.press('y'))
	s.show("1 imported · 0 unchanged · 0 skipped")
	s.show("2 sources")
	checkPrivateCount(t, 2)
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	fixture(t, home, "second.md", "Second source changed")
	s.reviewFile(filepath.Join(home, "second.md"))
	s.show("reviewed file changed")
}

func checkPrivateCount(t *testing.T, want int) {
	t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Preview(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	notes, err := db.ListAll(t.Context())
	if err != nil || len(notes) != want {
		t.Fatalf("private count %d, want %d, err %v", len(notes), want, err)
	}
}

func TestPrivateMixedDuplicatesFocus(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "original.md", "Existing decision")
	s.openTopics()
	s.press(' ')
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	fixture(t, dir, "a.md", "Existing decision")
	fixture(t, dir, "b.md", "Fresh decision")
	fixture(t, dir, "c.md", "Fresh decision")
	s.openTopics()
	for range 4 {
		s.press(' ')
		s.press('j')
	}
	s.complete(s.press('r'))
	s.show("1 new · 1 unchanged · 2 skipped")
	s.complete(s.press('y'))
	s.show("1 imported · 1 unchanged · 2 skipped")
	s.complete(s.press(tea.KeyEnter))
	s.show("Fresh decision")
	checkPrivateCount(t, 2)
}

func TestPrivateDuplicateStaleReview(t *testing.T) {
	s, home := duplicateReview(t)
	s.complete(s.press('d'))
	s.show("keep duplicate")
	fixture(t, home, "second.md", "Different source")
	s.complete(s.press('y'))
	s.show("source changed")
	checkPrivateCount(t, 1)
}

func TestPrivateDuplicateDisconnectedProvider(t *testing.T) {
	s, home := duplicateReview(t)
	s.complete(s.press('d'))
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=[]\n")
	s.complete(s.press('y'))
	s.show("settings changed")
	checkPrivateCount(t, 1)
}

func TestPrivateDuplicateChangedStore(t *testing.T) {
	s, _ := duplicateReview(t)
	s.complete(s.press('d'))
	s.show("keep duplicate")

	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	notes, err := db.ListAll(t.Context())
	if err != nil || len(notes) != 1 {
		t.Fatal("expected one private source", err)
	}
	if _, err = service.NewMemories(db).Update(t.Context(), notes[0].ID, 1, "Private edit"); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("private notes changed")
	checkPrivateCount(t, 1)
}

func TestPrivateImportFocusesNewlySavedNote(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "first.md", "An unrelated decision")
	fixture(t, home, "second.md", "New decision")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "first.md"))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.reviewFile(filepath.Join(home, "second.md"))
	s.complete(s.press('y'))
	s.show("1 imported")
	s.complete(s.press(tea.KeyEnter))
	s.show("New decision")
}

func TestPrivateConflictRechecksProvider(t *testing.T) {
	s, home := fresh(t)
	path := filepath.Join(home, "excerpt.md")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.startDiscovery()
	s.reviewFile(path)
	s.complete(s.press('y'))
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: path})
	s.complete(s.press(tea.KeyEnter))
	s.show("deleted locally")
	s.press(' ')
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=[]\n")
	s.complete(s.press('r'))
	s.show("settings changed")
	checkPrivateCount(t, 0)
}

func TestImportSources(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/CLAUDE.md", "Agent configuration")
	fixture(t, home, "route.md", "Use the lower path")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Import files")
	s.complete(s.press(tea.KeyEnter))
	s.show("Markdown file…")
	s.show("Claude Code topics…")
	s.show("› [ ] Claude Code")
	s.press(' ')
	s.press(tea.KeyUp)
	s.press('?')
	s.show("f Markdown file")
	s.press(tea.KeyEsc)
	s.press(tea.KeyUp)
	s.show("Finish selected imports first")
	s.press('?')
	s.press('/')
	for _, key := range "file" {
		s.press(key)
	}
	s.show("No matches")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyUp)
	s.show("› Claude Code topics…")
	s.press(tea.KeyUp)
	s.show("› Markdown file…")
	s.press(tea.KeyEnter)
	s.show("Markdown file")
	s.model.Update(tea.PasteMsg{Content: "~/route.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Markdown file · Private Memories")
	s.show("route.md")
	s.press(tea.KeyEsc)
	s.show("› Markdown file…")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Project name")
}

func TestFindTopics(t *testing.T) {
	s, dir, _ := topicSession(t)
	fixture(t, dir, "orchard.md", "Use a gate")
	s.press(tea.KeyUp)
	s.show("› Claude Code topics…")
	s.complete(s.press(tea.KeyEnter))
	s.show("Confirm Claude Code memory directory")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude Code · Private Memories")
	s.show("orchard.md")
	s.press(tea.KeyEsc)
	s.show("› Claude Code topics…")
}

func TestFindTopicsAutomaticOnly(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=[]\nclaude_topics=true\n")
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Use a gate")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	checkPrivateCount(t, 1)
	s.complete(s.press('i'))
	s.show("Claude Code topics…")
	s.press('m')
	s.show("Choose providers")
	s.show("Auto on · Pick for manual review")
	s.press(tea.KeyEsc)
	s.show("› Markdown file…")
	s.press(tea.KeyDown)
	s.show("› Claude Code topics…")
	s.show("Automatic · Every refresh")
	s.show("Enter Providers")
	for _, key := range []rune{tea.KeyEnter, 'f'} {
		s.press(key)
		s.show("Choose providers")
		s.show("› [ ] Claude Code")
		s.press(tea.KeyEsc)
		s.show("› Claude Code topics…")
	}
	s.press('g')
	s.show("Claude Code topics every refresh")
	s.press(tea.KeyEsc)
	prefs, err := config.ReadSettings("")
	if err != nil || len(prefs.Enabled()) != 0 || !prefs.Portable.ImportsClaudeTopics() {
		t.Fatal("review changed providers or automatic topic import", err)
	}
}

func TestFindTopicsBlocked(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\nclaude_topics=true\n")
	fixture(t, home, "plan.md", "Keep the gate closed")
	s.complete(s.model.Init())
	s.complete(s.press('i'))
	s.show("› [ ] Codex")
	for _, queued := range []bool{false, true} {
		if queued {
			s.addFile("plan.md")
		} else {
			s.press(' ')
		}
		s.press('?')
		if strings.Contains(s.model.View().Content, "m Claude Code topics") {
			t.Fatal("offered to change providers from a pending source")
		}
		s.press(tea.KeyEsc)
		s.press(tea.KeyUp)
		s.show("› Claude Code topics…")
		s.show("Finish selected imports first")
		s.press('?')
		for _, action := range []string{"Enter Providers", "m Claude Code topics"} {
			if strings.Contains(s.model.View().Content, action) {
				t.Fatal("blocked shortcut in help", action)
			}
		}
		s.press(tea.KeyEsc)
		s.press(tea.KeyEnter)
		s.show("Finish selected imports first")
		s.press(tea.KeyDown)
		if !queued {
			s.press(' ')
			s.press(tea.KeyUp)
			s.show("Enter Providers")
			s.press(tea.KeyDown)
		}
	}
}

func TestImportSyncFailure(t *testing.T) {
	for _, mode := range []string{"file", "batch"} {
		t.Run(mode, func(t *testing.T) {
			s, home := fresh(t)
			memoryCommand(t, home, "sync", "--to", "local", "--apply")
			fixture(t, home, "ferry.md", "Bring the map")
			s.startDiscovery()
			if mode == "batch" {
				s.addFile("ferry.md")
				s.press('b')
				s.complete(s.press(tea.KeyEnter))
			} else {
				s.reviewFile("~/ferry.md")
			}
			// Fail publication after the private save without changing the reviewed source.
			dir := filepath.Join(home, ".cairn")
			if err := os.Chmod(dir, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(dir, 0o700); err != nil {
					t.Error(err)
				}
			})
			if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
				t.Skip("this filesystem permits writing to read-only directories")
			}
			s.complete(s.press('y'))
			s.show("Saved locally · Sync failed")
			s.press(tea.KeyF2)
			s.show("On Overview, press r")
			s.press(tea.KeyEsc)
			if mode == "batch" {
				s.press(tea.KeyDown)
				s.press(tea.KeyEsc)
			}
			s.press(tea.KeyEsc)
			s.show("1 issue · Enter to review")
			checkPrivateCount(t, 1)
		})
	}
}
