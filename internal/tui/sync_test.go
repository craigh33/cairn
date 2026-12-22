package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func fixture(t *testing.T, home, name, text string) {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAutoRefresh(t *testing.T) {
	s, home := fresh(t)
	const dir = ".claude/projects/-Users-example-api/memory/"
	fixture(t, home, dir+"MEMORY.md", "[work](work.md)")
	fixture(t, home, dir+"work.md", "Prefer isolated fixtures")
	fixture(t, home, dir+"same.md", "Prefer isolated fixtures")
	fixture(t, home, dir+"other.md", "password=excluded")
	fixture(t, home, ".claude/projects/-Users-other-api/memory/work.md", "Prefer isolated fixtures")
	fixture(t, home, ".claude/projects/-Users-other-api/session.jsonl", "Ignored")
	fixture(t, home, ".claude/skills/broken/SKILL.md", "invalid skill")
	s.complete(s.model.Init())
	s.show("3 new")
	s.show("1 skipped")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("2 sources")
	s.show("Prefer isolated fixtures")
	s.press(tea.KeyEsc)
	fixture(t, home, dir+"work.md", "Newer source text")
	s.complete(s.press('r'))
	s.show("1 updated")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Newer source text")
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.show("3 unchanged")
	s.complete(s.press('i'))
	s.press('s')
	s.complete(s.press('y'))
	s.show("Skipped Claude skills (1)")
	s.show("Retry scan")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Scan details")
}

func TestAutoShareProject(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/alpha/memory/topic.md", "Use fixtures")
	repo := t.TempDir()
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('s')
	s.show("Choose how to use this note")
	s.press('e')
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("Repository directory")
	s.show("Preview codex instructions")
	s.show("Example · ~/Repos/my-project")
	s.model.Update(tea.PasteMsg{Content: repo})
	s.complete(s.press(tea.KeyEnter))
	s.show("Write active guidance for codex?")
	s.show("AGENTS.md is shared")
	s.press(tea.KeyEsc)
	file := filepath.Join(repo, "AGENTS.md")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("cancelled preview wrote a file")
	}
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: repo})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Saved to")
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "Use fixtures") {
		t.Fatal("missing guidance", err)
	}
}

func TestAutoRestoreDotfiles(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Portable memory"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press('s')
	s.show("› .cairn")
	s.complete(s.press(tea.KeyEnter))
	s.show("Copy private memory")
	s.complete(s.press('y'))
	s.show("Saved to")
	second, next := firstSession(t)
	if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(filepath.Join(home, ".cairn"))); err != nil {
		t.Fatal(err)
	}
	second.complete(second.model.Init())
	second.show("1 new")
	second.press('/')
	second.complete(second.press(tea.KeyEnter))
	second.show("Portable memory")
	second.press('d')
	second.complete(second.press('y'))
	second.complete(second.model.Init())
	second.show("1 unchanged")
	second.press('/')
	second.complete(second.press(tea.KeyEnter))
	second.show("No notes")
}

func TestAutoExistingCodex(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".codex/memories/MEMORY.md", "Excluded evidence")
	fixture(t, home, ".codex/AGENTS.md", "Existing guidance")
	s.complete(s.model.Init())
	s.show("Agents")
	s.show("0 new")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.show("Add memory")
	s.complete(s.press('i'))
	s.show("› [ ] codex")
	s.press('f')
	s.show("Reviewed .md file for codex")
}

func TestAutoPortableCopyDetails(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/alpha/memory/one.md", "Shared decision")
	fixture(t, home, ".claude/projects/alpha/memory/two.md", "Shared decision")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("2 sources")
	details := func(labels ...string) {
		t.Helper()
		s.complete(s.press(tea.KeyEnter))
		for _, label := range labels {
			s.show(label)
		}
		s.show("Shared decision")
		s.press(tea.KeyEsc)
	}
	details("No copy in .cairn")
	s.press('g')
	s.press('s')
	s.show("› .cairn")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	details("Matches .cairn")
	s.press('g')
	details("Matches .cairn", "No copy in .cairn")

	paths, err := filepath.Glob(filepath.Join(home, ".cairn", "projects", "*", "notes", "*.md"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one shared copy, got %v, %v", paths, err)
	}
	if err := os.WriteFile(paths[0], []byte("Changed elsewhere"), 0600); err != nil {
		t.Fatal(err)
	}
	details("Differs from .cairn", "No copy in .cairn")
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	details("Cannot verify .cairn copy", "No copy in .cairn")
	fixture(t, home, ".cairn/cairn.json", "broken")
	details("Cannot verify .cairn copy")
}

func TestMemoryConflictReview(t *testing.T) {
	s, home := fresh(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "agreed")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " local"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "incoming change")
	s.complete(s.press('r'))
	s.show("x Review")
	s.complete(s.press('x'))
	s.show("both changed")
	s.press(tea.KeyEnter)
	s.show("agreed local")
	s.show("incoming change")
	s.press(tea.KeyEsc)
	s.press('i')
	s.show("Resolve private memory?")
	s.press(tea.KeyEsc)
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " merged"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory reviewed")
	s.complete(s.press('r'))
	s.show("1 unchanged")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("agreed local merged")
}
