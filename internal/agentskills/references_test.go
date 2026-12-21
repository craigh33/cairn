package agentskills_test

import (
	"testing"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/pkg/models"
)

func TestMarkdownReferences(t *testing.T) {
	t.Parallel()
	files := []models.File{
		{
			Path: "SKILL.md",
			Data: []byte(
				"[doc][ref]\n\n[ref]: refs/read%20me.md#intro\n\n`[example](absent)`\n\n[web](https://example.com/)",
			),
		},
		{Path: "refs/read me.md", Data: []byte("![diagram](../image.png) [index](../SKILL.md) [local](#heading)")},
		{Path: "image.png"},
	}
	if count, err := agentskills.InspectReferences(files); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	for _, target := range []string{"%2e%2e/private", "file:///tmp/private", "/absolute", "missing.md", "../secret", "..%5Cprivate", "//host/share"} {
		files[0].Data = []byte("[bad](" + target + ")")
		if err := agentskills.ValidateReferences(files); err == nil {
			t.Errorf("accepted %q", target)
		}
	}
}

func TestBrokenBundle(t *testing.T) {
	t.Parallel()
	item := models.Artifact{Entry: models.Entry{Kind: models.Bundle, Path: "skills/index"}, Files: []models.File{
		{Path: "SKILL.md", Data: []byte("---\nname: index\ndescription: Check docs\n---\n[guide](docs/guide.md)")},
	}}
	if _, err := agentskills.Render(item, ".agents/skills"); err == nil {
		t.Fatal("staged broken reference")
	}
	item.Files = append(item.Files, models.File{Path: "docs/guide.md"})
	if _, err := agentskills.Render(item, ".agents/skills"); err != nil {
		t.Fatal(err)
	}
}
