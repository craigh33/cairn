package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestOverviewRows(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Use small fixtures")
	s.complete(s.model.Init())
	s.show("MODULES")
	s.show("› Local")
	s.show("1 memory · 0 skills")
	s.show("ACROSS MODULES")
	s.press(tea.KeyEnter)
	s.show("› Memories")
	s.complete(s.press(tea.KeyEnter))
	s.show("Use small fixtures")
	s.press(tea.KeyEsc)
	s.show("› Memories")
	s.press(tea.KeyEsc)
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("› Backup & automation")
	s.press(tea.KeyEnter)
	s.show("Export → New config")
	s.press(tea.KeyEsc)
	s.show("› Backup & automation")
	s.press(tea.KeyEsc)
	s.show("› Settings")
	s.press(tea.KeyUp)
	s.show("› Sync now")
	fixture(t, home, ".claude/projects/demo/memory/other.md", "Another decision")
	s.complete(s.press(tea.KeyEnter))
	s.show("2 memories · 0 skills")
}

func TestSettingsRows(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('s')
	s.show("Settings & tools")
	menu := s.model.View().Content
	s.press(tea.KeyEsc)
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	if s.model.View().Content != menu {
		t.Fatal("Settings and s opened different menus")
	}
	s.press('s')
	s.show("Import sources & storage")
	s.press('?')
	s.show("Home First")
	s.show("End Last")
	s.press(tea.KeyEnd)
	s.press(tea.KeyEsc)
	for _, label := range []string{
		"APPEARANCE · SETTINGS.TOML", "SOURCES · SETTINGS.TOML", "PROJECTS · PROFILE.TOML", "STORAGE · PROFILE.TOML",
		"› Theme", "Providers", "Default project", "Database file", "Database type", "PostgreSQL service",
	} {
		s.show(label)
	}
	s.press(tea.KeyDown)
	s.show("providers · portable")
	if strings.Contains(s.model.View().Content, "portable · portable") {
		t.Fatal("duplicated scope")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Sources · settings.toml")
	s.press(tea.KeyPgDown)
	s.show("Storage · profile.toml")
	s.show("› Database file")
	s.show("sqlite_path")
	s.press(tea.KeyDown)
	s.show("› PostgreSQL service")
	s.show("postgres_service")
	s.press(tea.KeyDown)
	s.show("Projects · profile.toml")
	s.show("› Default project")
	s.press(tea.KeyHome)
	s.show("› Theme")
	s.show("Appearance · settings.toml")
	s.press(tea.KeyEnd)
	s.show("› Default project")
	s.show("Projects · profile.toml")
	s.press(tea.KeyEsc)
	s.show("Settings & tools")
}

func TestSettingsEnvironmentOverride(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("CAIRN_DRIVER", "sqlite")
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.show("› Database type")
	s.show("driver · CAIRN_DRIVER")
	for _, key := range []rune{'?', tea.KeyEsc} {
		s.press(key)
		screen := s.model.View().Content
		if strings.Contains(screen, "Enter Edit") || strings.Contains(screen, "r Reset") {
			t.Fatal("offered to change an environment override")
		}
	}
	s.press('r')
	s.show("Unset CAIRN_DRIVER")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(tea.KeyEnd)
	s.show("› Default project")
	s.show("project · default")
	for range 3 {
		s.press(tea.KeyUp)
	}
	s.press(tea.KeyEnter)
	s.show("Unset CAIRN_DRIVER")
	s.press(tea.KeyDown)
	s.show("› Database file")
	s.show("Enter Edit")
	s.show("sqlite_path · default")
	s.press(tea.KeyF2)
	s.show("Status details")
	s.show("sqlite_path · default")
	if strings.Contains(s.model.View().Content, "CAIRN_DRIVER") {
		t.Fatal("status still describes the previous field")
	}
}

func TestReturnPage(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/demo/memory/one.md", "Keep the tests isolated")
	fixture(t, home, ".claude/projects/demo/memory/two.md", "Other decision")
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "isolated"})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Memory details")
	s.press(tea.KeyEnter)
	s.show("› Edit memory")
	s.press(tea.KeyEsc)
	s.show("Memory details")
	s.press(tea.KeyEsc)
	s.show("Memories / isolated")
	s.show("› Keep the tests isolated")
	if strings.Contains(s.model.View().Content, "Other decision") {
		t.Fatal("lost the search on return")
	}
}

func TestConfirmKey(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Use small fixtures")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("› Cancel")
	for range 8 {
		s.press(tea.KeyPgDown)
	}
	s.press(tea.KeyDown)
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	s.show("Review sharing")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyRight)
	s.show("› Apply")
	s.press(tea.KeyRight)
	s.show("› Private")
	s.press(tea.KeyEnter)
	s.show("Import privately?")
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("Overview")
	s.show("1 memory")
	s.show("Connect agents")
}
