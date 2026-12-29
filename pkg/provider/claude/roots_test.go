package claude_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/craigh33/cairn/pkg/provider/claude"
)

func TestMemoryRoots(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	p := claude.New(home)
	if roots, skips, err := p.MemoryRoots(t.Context(), home); err != nil || len(roots) != 0 || skips != 0 {
		t.Fatal("expected no Claude profile", roots, skips, err)
	}
	config := filepath.Join(home, ".claude")
	first := filepath.Join(config, "projects", "-tmp-simple", "memory")
	second := filepath.Join(config, "projects", "other", "memory")
	override := filepath.Join(home, "personal")
	for _, dir := range []string{first, second, override} {
		put(t, dir, "note.md", "example")
	}
	put(t, config, "projects/.DS_Store", "ignore")
	put(t, config, "projects/empty/session.jsonl", "ignore")
	put(t, config, "projects/other/child/memory/nested.md", "ignore")
	put(t, config, "settings.json", `{"autoMemoryDirectory":"~/personal"}`)
	if roots, skips, err := p.MemoryRoots(
		t.Context(),
		home,
	); err != nil || skips != 0 ||
		!slices.Equal(roots, []string{first, second, override}) {
		t.Fatal(roots, skips, err)
	}
	put(t, config, "settings.json", `{"autoMemoryDirectory":"~/.claude/projects/other/memory"}`)
	if roots, skips, err := p.MemoryRoots(
		t.Context(),
		home,
	); err != nil || skips != 0 ||
		!slices.Equal(roots, []string{first, second}) {
		t.Fatal("duplicate project override", roots, skips, err)
	}
	alias := filepath.Join(config, "projects", "other", "MEMORY")
	if err := os.MkdirAll(alias, 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, config, "settings.json", `{"autoMemoryDirectory":"~/.claude/projects/other/MEMORY"}`)
	want := []string{first, second}
	if original, err := os.Stat(second); err != nil {
		t.Fatal(err)
	} else if info, err := os.Stat(alias); err != nil {
		t.Fatal(err)
	} else if !os.SameFile(original, info) {
		want = append(want, alias)
	}
	if roots, skips, err := p.MemoryRoots(t.Context(), home); err != nil || skips != 0 || !slices.Equal(roots, want) {
		t.Fatal(roots, skips, err)
	}
}

func TestUnsafeMemoryOverride(t *testing.T) {
	t.Parallel()
	home, config := t.TempDir(), t.TempDir()
	p := claude.New(home).WithConfigDir(config)
	put(t, config, "projects/demo/memory/topic.md", "healthy")
	for _, data := range []string{`{`, `{"autoMemoryDirectory":"relative"}`, `{"autoMemoryDirectory":"~/"}`, `{"autoMemoryDirectory":"/"}`} {
		put(t, config, "settings.json", data)
		if roots, skips, err := p.MemoryRoots(
			t.Context(),
			home,
		); err != nil || skips != 1 || len(roots) != 1 ||
			filepath.Base(roots[0]) != "memory" {
			t.Fatal(roots, skips, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := p.MemoryRoots(ctx, home); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestLinkedMemoryDirectories(t *testing.T) {
	t.Parallel()
	home, other := t.TempDir(), t.TempDir()
	p := claude.New(home)
	config := filepath.Join(home, ".claude")
	put(t, config, "projects/demo/memory/topic.md", "good")
	put(t, config, "projects/nonempty/session.jsonl", "ignore")
	put(t, config, "settings.json", `{"autoMemoryDirectory":"~/alias/memory"}`)
	put(t, other, "memory/topic.md", "unrelated")
	for _, name := range []string{"alias", ".claude/projects/linked", ".claude/projects/nonempty/memory"} {
		if err := os.Symlink(other, filepath.Join(home, name)); err != nil {
			t.Skip("symlink unavailable")
		}
	}
	if roots, skips, err := p.MemoryRoots(t.Context(), home); err != nil || skips != 3 || len(roots) != 1 {
		t.Fatal(roots, skips, err)
	}
	if roots, skips, err := p.WithConfigDir(filepath.Join(home, "alias")).
		MemoryRoots(t.Context(), home); err != nil || skips != 1 ||
		len(roots) != 0 {
		t.Fatal("accepted linked config", roots, skips, err)
	}
}
