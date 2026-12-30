package claude_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
)

func TestSyncTopics(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	p := claude.New(root)
	put(t, root, "topic.md", "example")
	put(t, root, "MEMORY.md", "# Index\n- [topic](topic.md)\n- [outside](../other.md)")
	put(t, root, "child/extra.md", "ignore")
	put(t, root, "transcript.jsonl", "ignore")
	put(t, root, "corrupt.md", "bad\xff")
	put(t, root, "binary.md", "bad\x00")
	put(t, root, "empty.md", " \t\r\n")
	put(t, root, "huge.md", strings.Repeat("x", (1<<20)+1))
	items, skips, err := p.SyncTopics(t.Context(), "demo")
	if err != nil || skips != 4 || len(items) != 1 {
		t.Fatal(len(items), skips, err)
	}
	item := items[0]
	if item.Kind != models.Note || item.Activation != "" || item.Scope.Project != "demo" ||
		item.Extensions["claude.index"] != "linked" ||
		string(item.Files[0].Data) != "example" {
		t.Fatal(item)
	}
	put(t, root, "MEMORY.md", "Always check the tests first.")
	items, skips, err = p.SyncTopics(t.Context(), "demo")
	if err != nil || skips != 4 || len(items) != 2 || items[1].ID != item.ID ||
		items[0].Extensions["native.path"] != "memory/MEMORY.md" {
		t.Fatal(len(items), skips, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err = p.SyncTopics(ctx, "demo"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestSyncTopicsIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	put(t, root, "MEMORY.md", "Index prose")
	if err := os.Link(filepath.Join(root, "MEMORY.md"), filepath.Join(root, "alias.md")); err != nil {
		t.Skip("hard links unavailable")
	}
	want := 1
	if _, err := os.Stat(filepath.Join(root, "memory.md")); errors.Is(err, os.ErrNotExist) {
		put(t, root, "memory.md", "Separate topic")
		want++
	}
	p := claude.New(root)
	items, skips, err := p.SyncTopics(t.Context(), "demo")
	if err != nil || skips != 0 || len(items) != want || items[0].Extensions["native.path"] != "memory/MEMORY.md" {
		t.Fatal(items, skips, err)
	}
	if topics, _, err := p.Topics(t.Context(), "demo"); err != nil || len(topics) != want-1 {
		t.Fatal(topics, err)
	}
}

func TestSyncTopicsRejectsLinks(t *testing.T) {
	t.Parallel()
	root, other := t.TempDir(), t.TempDir()
	p := claude.New(root)
	put(t, root, "topic.md", "example")
	put(t, other, "avoid.md", "do not read")
	for _, name := range []string{"MEMORY.md", "bad.md"} {
		if err := os.Symlink(filepath.Join(other, "avoid.md"), filepath.Join(root, name)); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	items, skips, err := p.SyncTopics(t.Context(), "demo")
	if err != nil || skips != 2 || len(items) != 1 || string(items[0].Files[0].Data) != "example" {
		t.Fatal(len(items), skips, err)
	}
	if _, _, err = p.Topics(t.Context(), "demo"); err == nil {
		t.Fatal("manual scan accepted links")
	}
}

func TestSyncTopicsIndexAlias(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	put(t, root, "plan.md", "Note")
	put(t, root, "MEMORY.md", "- [plan](plan.md)")
	original := filepath.Join(root, "plan.md")
	alias := filepath.Join(root, "Plan.md")
	if _, err := os.Stat(alias); os.IsNotExist(err) {
		if err = os.Link(original, alias); err != nil {
			t.Skip("requires hard links")
		}
	} else if err = os.Rename(original, alias); err != nil {
		t.Fatal(err)
	}
	items, _, err := claude.New(root).SyncTopics(t.Context(), "demo")
	if err != nil || len(items) == 0 {
		t.Fatal(err)
	}
	for _, n := range items {
		if n.Extensions["claude.index"] != "linked" {
			t.Fatal("missed index link", n.Path)
		}
	}
}
