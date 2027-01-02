package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/pkg/service"
)

func TestOptionalVault(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "Work Notes/Plan.md", "Hill plan")
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.show("o Obsidian")
	s.press('o')
	s.show("Obsidian folder")
	for _, r := range "Work Notes" {
		s.press(r)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Plan.md")
	s.press(tea.KeyEnter)
	s.show("Hill plan")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.press('r')
	s.show("Connect Obsidian?")
	s.show("Agent search off")
	s.press(tea.KeyEsc)
	s.press('r')
	s.complete(s.press('y'))
	s.show("1 new")
	fixture(t, home, "Work Notes/Plan.md", "Revised hill plan")
	s.complete(s.model.Init())
	s.show("1 updated")
	if err := os.Rename(filepath.Join(home, "Work Notes/Plan.md"), filepath.Join(home, "moved.md")); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, ".claude/projects/demo/memory/skip.md", "password=excluded")
	s.complete(s.press('r'))
	s.show("› 2 issues · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · Obsidian · 1 change")
	s.show("Pending · 1 skipped")
	s.press(tea.KeyEsc)
	s.press('s')
	s.press('s')
	s.press('o')
	s.press('j')
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("Disconnect Obsidian?")
	s.complete(s.press('y'))
	s.show("Disconnected")
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · 1 skipped")
	if strings.Contains(s.model.View().Content, "Obsidian") {
		t.Fatal("disconnected vault left a stale issue")
	}
}

func TestReviewVaultSkipped(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "Hill/Plan.md", "Notes to keep")
	fixture(t, home, "Hill/Empty.md", "")
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('r')
	s.show("Skipped 1 · empty body")
	s.complete(s.press('y'))
	s.show("1 new")
	s.show("1 skipped")
	s.press('/')
	s.press(tea.KeyEsc)
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · Obsidian · 1 skipped")
	s.show("empty body")
	s.show("Replace folder or scope")
	s.press(tea.KeyEsc)
	fixture(t, home, "Hill/Plan.md", "Later edit")
	s.complete(s.press('x'))
	s.complete(s.press('v'))
	s.complete(s.press('y'))
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · Obsidian · 1 skipped")
}

func TestReviewVaultRecheck(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
	fixture(t, home, "Hill/Plan.md", "Keep this note")
	fixture(t, home, "Hill/A.md", "")
	fixture(t, home, "Hill/B.md", "")
	s.complete(s.model.Init())
	s.show("Failed · Git sync unavailable")
	for _, count := range []int{2, 1, 0} {
		s.press('s')
		s.press('s')
		s.press('o')
		if count == 2 {
			s.model.Update(tea.PasteMsg{Content: "Hill"})
		} else {
			s.press(tea.KeyDown)
			s.show("› Replace folder or scope")
			s.press(tea.KeyEnter)
		}
		s.complete(s.press(tea.KeyEnter))
		s.press('a')
		s.press('r')
		s.complete(s.press('y'))
		if count > 0 {
			s.show("› 2 issues · Enter to review")
		} else {
			s.show("› 1 issue · Enter to review")
		}
		s.press(tea.KeyEnter)
		s.show("Failed · Git sync unavailable")
		switch count {
		case 2:
			s.show("Obsidian · 2 skipped")
			fixture(t, home, "Hill/A.md", "Repaired A")
		case 1:
			s.show("Obsidian · 1 skipped")
			fixture(t, home, "Hill/B.md", "Repaired B")
		case 0:
			if strings.Contains(s.model.View().Content, "Obsidian") {
				t.Fatal("repaired vault left a stale issue")
			}
		}
		s.press(tea.KeyEsc)
	}
}

func TestReviewFromOverview(t *testing.T) {
	s, home := vaultConflict(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "Claude topic")
	s.complete(s.press('r'))
	s.show("x Review")
	s.complete(s.press('x'))
	s.show("both changed")
	s.press(tea.KeyEsc)
	s.show("Overview")
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.complete(s.press('x'))
	s.show("source unavailable")
	s.show("Obsidian")
	s.press('j')
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Enter Review Obsidian  Esc  ?")
	s.press('?')
	s.show("Enter Review Obsidian changes")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("both changed")
	s.show("Enter Compare  Esc Defer  ?")
	s.press('?')
	s.show("Enter Compare")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("Plan.md")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Enter Review Obsidian  Esc  ?")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("source unavailable")
}

func TestVaultOfflineDuringReview(t *testing.T) {
	s, home := vaultConflict(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "Claude topic")
	s.complete(s.press('r'))
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, "Hill"), filepath.Join(home, "offline")); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.show("Failed · Obsidian unavailable")
	s.press(tea.KeyEnter)
	s.show("Sync issues")
	s.show("Check the vault location")
	if strings.Contains(s.model.View().Content, "1 skipped") {
		t.Fatal("unavailable vault counted twice")
	}
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.show("Obsidian unavailable")
	s.show("source unavailable")
}

func vaultConflict(t *testing.T) (session, string) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "Hill/Plan.md", "original")
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('r')
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " edited"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, "Hill/Plan.md", "changed in vault")
	return s, home
}

func TestVaultReviewLocalDisclosure(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	fixture(t, home, "Hill/Plan.md", "original")
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "~/Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('p')
	s.press('.')
	s.press(tea.KeyEnter)
	s.press('g')
	s.press('r')
	s.complete(s.press('y'))
	fixture(t, home, "Hill/Plan.md", "changed in vault")
	s.complete(s.press('x'))
	s.complete(s.press('l'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 24})
	s.show("The published body will be\n  searchable in the approved")
	s.show("-changed in vault")
}

func TestVaultReviewShortcuts(t *testing.T) {
	s, home := vaultConflict(t)
	s.complete(s.press('x'))
	s.press('?')
	s.show("l Local")
	s.show("v Vault")
	s.show("b Both")
	if strings.Contains(s.model.View().Content, "m Move") {
		t.Fatal("offered to relink a readable note")
	}
	s.press(tea.KeyEsc)
	s.complete(s.press('b'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 24})
	s.show("Also retain this private\n  revision as an inactive copy")
	s.show("--- private")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press(tea.KeyEsc)
	if err := os.Rename(filepath.Join(home, "Hill/Plan.md"), filepath.Join(home, "Hill/New.md")); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('x'))
	s.press('?')
	s.show("m Move")
	s.show("u Unselect")
	for _, action := range []string{"l Local", "v Vault", "b Both"} {
		if strings.Contains(s.model.View().Content, action) {
			t.Fatal("offered to resolve a moved note", action)
		}
	}
	s.press(tea.KeyEsc)
	s.press('m')
	s.model.Update(tea.PasteMsg{Content: "New.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Relink Plan.md to New.md")
}

func TestVaultReviewMove(t *testing.T) {
	s, home := vaultConflict(t)
	if err := os.Rename(filepath.Join(home, "Hill/Plan.md"), filepath.Join(home, "Hill/New.md")); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	preview := func() {
		t.Helper()
		s.show("› 1 issue · Enter to review")
		s.complete(s.press('x'))
		s.press('m')
		s.model.Update(tea.PasteMsg{Content: "New.md"})
		s.complete(s.press(tea.KeyEnter))
		s.show("Relink Plan.md to New.md")
	}
	preview()
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)

	preview()
	fixture(t, home, "Hill/New.md", "later edit")
	s.complete(s.press('y'))
	s.show("vault review changed")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)

	preview()
	s.complete(s.press('y'))
	s.show("Obsidian change reviewed")
	if strings.Contains(s.model.View().Content, "issue") {
		t.Fatal("relinked vault note left a stale issue")
	}
	s.complete(s.press('x'))
	s.show("No pending memory conflicts")
}

func TestVaultReviewRemainingIssues(t *testing.T) {
	s, home := fresh(t)
	for _, file := range []string{"A.md", "B.md"} {
		fixture(t, home, "Hill/"+file, "original "+file)
	}
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.press('r')
	s.complete(s.press('y'))
	fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
	fixture(t, home, "Hill/A.md", "")
	fixture(t, home, "Hill/B.md", "")
	s.complete(s.press('r'))
	s.press(tea.KeyEnter)
	s.show("Obsidian · 2 changes")
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.complete(s.press('u'))
	s.complete(s.press('y'))
	s.show("B.md · missing")
	s.press(tea.KeyEsc)
	s.show("› 2 issues · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Failed · Git sync unavailable")
	s.show("Obsidian · 1 change")
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.complete(s.press('u'))
	s.complete(s.press('y'))
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Failed · Git sync unavailable")
}

func TestVaultReviewExcludedFile(t *testing.T) {
	s, home := vaultConflict(t)
	fixture(t, home, "Hill/Plan.md", "")
	s.complete(s.press('x'))
	s.press('?')
	s.show("u Unselect")
	if strings.Contains(s.model.View().Content, "m Move") {
		t.Fatal("offered to relink an excluded file that still exists")
	}
	s.press(tea.KeyEsc)
	s.press('m')
	s.show("Enter Compare")
}

func TestVaultReviewNoPrivateCopy(t *testing.T) {
	s, _ := vaultConflict(t)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.show("private copy absent")
	s.press('?')
	s.show("v Vault")
	s.show("u Unselect")
	for _, action := range []string{"l Local", "m Move", "b Both"} {
		if strings.Contains(s.model.View().Content, action) {
			t.Fatal("offered an action that requires a private copy", action)
		}
	}
}

func TestVaultReviewFromSettings(t *testing.T) {
	s, _ := vaultConflict(t)
	s.complete(s.press('r'))
	s.show("› 1 issue · Enter to review")
	s.press('s')
	s.press('s')
	s.press('o')
	s.press('j')
	s.press('j')
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("both changed")
	s.complete(s.press('b'))
	s.show("inactive copy")
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.show("+changed in vault")
	s.complete(s.press('y'))
	s.show("Obsidian change reviewed")
	screen := s.model.View().Content
	if strings.Contains(screen, "issue") || strings.Contains(screen, "Check remaining changes") {
		t.Fatal("review from Settings left a stale issue")
	}
}

func TestOverviewContinuesFromPrivateToVault(t *testing.T) {
	s, home := vaultConflict(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "base topic")
	s.complete(s.press('r'))
	db := importStore(t)
	notes, err := db.ListAll(t.Context())
	if err != nil || len(notes) != 2 {
		t.Fatal("expected a topic and a vault note", err)
	}
	for _, note := range notes {
		if note.Source.Tool == "claude" {
			if _, err = service.NewMemories(db).Update(t.Context(), note.ID, note.Revision, "my topic"); err != nil {
				t.Fatal(err)
			}
		}
	}
	fixture(t, home, topic, "source edit")
	s.complete(s.press('x'))
	s.show("Needs review")
	s.show("Obsidian · 1 change")
	s.press('m')
	fixture(t, home, "Hill/Plan.md", "new vault version")
	s.complete(s.press('y'))
	s.show("Plan.md · both changed")
	if strings.Contains(s.model.View().Content, "new vault version") {
		t.Fatal("opened the new vault text without inspection")
	}
	s.complete(s.press('v'))
	s.show("+new vault version")
	fixture(t, home, topic, "later source edit")
	s.complete(s.press('y'))
	s.show("Needs review")
	s.show("both changed")
	s.press(tea.KeyEnter)
	s.show("later source edit")
	s.press(tea.KeyEsc)
	s.press('i')
	s.complete(s.press('y'))
	s.show("Overview")
}

func TestOverviewContinuesWithinVault(t *testing.T) {
	s, home := fresh(t)
	for _, file := range []string{"A.md", "B.md", "C.md"} {
		fixture(t, home, "Hill/"+file, "original "+file)
	}
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.press('r')
	s.complete(s.press('y'))
	for _, file := range []string{"A.md", "B.md", "C.md"} {
		fixture(t, home, "Hill/"+file, "incoming "+file)
	}
	s.complete(s.press('x'))
	s.press('j')
	s.complete(s.press('v'))
	s.show("+incoming B.md")
	fixture(t, home, "Hill/C.md", "later vault edit")
	s.complete(s.press('y'))
	s.show("C.md · vault changed")
	s.press(tea.KeyEnter)
	s.show("+later vault edit")
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.complete(s.press('y'))
	s.show("A.md · vault changed")
	s.complete(s.press('v'))
	s.complete(s.press('y'))
	s.show("Overview")
	s.show("Obsidian change reviewed")
}
