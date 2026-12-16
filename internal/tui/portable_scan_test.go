package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func (s session) filterScan(text string) {
	s.t.Helper()
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: text})
	s.press(tea.KeyEnter)
}

func TestPortableEstimatesReflectOnlyReviewedSelection(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/a.md", "Write tests first")
	fixture(t, home, ".claude/rules/b.md", "Write tests first")
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("Portable Library estimates")
	s.show("new · Personal")
	s.show("duplicate · Personal")
	s.show("0 selected · 0 hidden")
	s.press(' ')
	s.filterScan("DUPLICATE")
	s.show("1 selected · 1 hidden")
	s.show("b.md")
	if strings.Contains(s.model.View().Content, "a.md") {
		t.Fatal("filter included the first source")
	}
	s.press(tea.KeyEnter)
	s.show("Scan estimate · duplicate")
	s.show("same content and restrictions")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.show("2 selected · 1 hidden")
	s.complete(s.press('r'))
	s.show("Selected for review · 2")
	s.show("skip duplicate · Personal")
	s.press(tea.KeyEsc)
	s.show("2 selected · 1 hidden")
	s.press('/')
	s.model.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	s.press(tea.KeyEnter)
	s.show("2 selected · 0 hidden")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Selected for review · 1")
	s.show("new · Personal")
	s.show("b.md")
	if strings.Contains(s.model.View().Content, "a.md") {
		t.Fatal("unselected source included in final review")
	}
	s.assertLibrary(0)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Saved to")
	s.complete(s.press('i'))
	s.press('s')
	s.complete(s.press('y'))
	s.show("unchanged · Personal")
	s.show("duplicate · Personal")
	fixture(t, home, ".claude/rules/b.md", "Changed source")
	s.press(tea.KeyEsc)
	s.press('s')
	s.complete(s.press('y'))
	s.filterScan("conflict")
	s.show("conflict · Personal")
	s.show("b.md")
}

func TestPortableScanBlocksWholeSensitiveSkill(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/intro.md", "Allowed guidance")
	fixture(t, home, skillFile, skillText)
	fixture(t, home, ".claude/skills/demo/scripts/check.sh", "token=synthetic-private")
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("new · Personal")
	s.show("blocked · Personal")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 22})
	s.filterScan("blocked")
	s.show("blocked  demo")
	s.press(' ')
	s.show("potentially private content")
	s.press('b')
	s.show("Select items with Space first")
	s.press(tea.KeyEnter)
	s.show("Scan estimate · blocked")
	screen := s.model.View().Content
	if strings.Contains(screen, "synthetic-private") || strings.Contains(screen, "Use the library.") {
		t.Fatal("blocked bundle contents exposed")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.press(' ')
	s.show("1 selected · 0 hidden")
	s.complete(s.press('r'))
	s.show("Selected for review · 1")
	s.show("Allowed guidance")
	s.press(tea.KeyEsc)
	s.assertLibrary(0)
}

func TestBlockedRuleHidesSelector(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/a.md", "---\npaths: [\"token=synthetic-private\"]\n---\nPrivate rule")
	s.startDiscovery()
	s.model.Update(tea.WindowSizeMsg{Width: 150, Height: 24})
	s.press('s')
	s.complete(s.press('y'))
	s.show("blocked · Personal")
	if strings.Contains(s.model.View().Content, "synthetic-private") {
		t.Error("blocked selector exposed in scan results")
	}
	s.press(tea.KeyEnter)
	s.show("Scan estimate · blocked")
	s.show("potentially private content")
	screen := s.model.View().Content
	if strings.Contains(screen, "synthetic-private") || strings.Contains(screen, "Private rule") {
		t.Error("blocked rule exposed in preview")
	}
	s.press(tea.KeyEsc)
	s.filterScan("synthetic-private")
	s.show("No matches")
}

func TestPortableScanDoesNotAuthorizeStaleWrite(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/rules/demo.md", "Initial rule")
	s.startDiscovery()
	s.press('s')
	s.complete(s.press('y'))
	s.show("new · Personal")
	s.press(' ')
	s.complete(s.press('r'))
	s.show("new · Personal")
	s.press(tea.KeyEnter)
	fixture(t, home, ".claude/rules/demo.md", "Changed since review")
	s.complete(s.press('y'))
	s.show("source changed")
	s.assertLibrary(0)
}
