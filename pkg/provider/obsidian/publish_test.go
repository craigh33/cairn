package obsidian_test

import (
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

func TestPublicationPreservesProperties(t *testing.T) {
	t.Parallel()
	const raw = "---\n# preserve\ncustom: 1\naliases: [Plan]\n---\nOld\n"
	n := obsidian.Memory("vault", models.Scope{}, models.File{Path: "Plan.md", Data: []byte(raw)})
	n.Revision, n.Updated = 1, time.Now()
	n.Content = strings.ReplaceAll(raw, "Old", "New")
	f, err := obsidian.Publication(n, []byte(raw))
	if err != nil || string(f.Data) != n.Content || f.Path != "Plan.md" {
		t.Fatal(f, err)
	}
	n.Content = strings.ReplaceAll(n.Content, "custom: 1", "custom: 2")
	if _, err = obsidian.Publication(n, []byte(raw)); err == nil {
		t.Fatal("changed properties")
	}
}

func TestPublicationExportsOnlyTheBody(t *testing.T) {
	t.Parallel()
	n := models.Memory{
		Entry: models.Entry{
			ID:       "first",
			Kind:     models.Note,
			Path:     "personal/notes/first.md",
			Revision: 1,
			Updated:  time.Now(),
			Source:   models.Origin{Tool: "claude", Format: "auto-memory"},
		},
		Content: "---\nname: internal\n---\n# ../Spring: plans?\n[[Design]]",
	}
	f, err := obsidian.Publication(n, nil)
	if err != nil || !strings.HasPrefix(f.Path, "Spring plans - ") ||
		string(f.Data) != "# ../Spring: plans?\n[[Design]]" {
		t.Fatal(f, err)
	}
	n.Targets = []string{"claude"}
	if _, err = obsidian.Publication(n, nil); err == nil {
		t.Fatal("published a restricted note")
	}
}

func TestPublicationKeepsFinalLineEnding(t *testing.T) {
	t.Parallel()
	const original = "---\r\ncustom: yes\r\n---\r\nOld\r\n"
	n := obsidian.Memory("vault", models.Scope{}, models.File{Path: "Plan.md", Data: []byte(original)})
	n.Revision, n.Updated, n.Content = 2, time.Now(), "New"
	f, err := obsidian.Publication(n, []byte(original))
	if err != nil || string(f.Data) != strings.Replace(original, "Old", "New", 1) {
		t.Fatal("lost final line ending", err)
	}
}
