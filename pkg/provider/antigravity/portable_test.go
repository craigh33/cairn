package antigravity_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/antigravity"
)

func TestPortableSkillRestrictions(t *testing.T) {
	t.Parallel()
	p, err := antigravity.New(t.TempDir(), "cli")
	if err != nil {
		t.Fatal(err)
	}
	item := models.Artifact{
		Entry: models.Entry{
			Kind: models.Bundle,
			Path: "projects/demo/skills/check",
			Scope: models.Scope{
				Project: "demo",
			},
			Source:     models.Origin{Tool: "codex", Format: "agent-skills"},
			Extensions: map[string]string{"native.path": ".agents/skills/check"},
		},
		Files: []models.File{
			{Path: "SKILL.md", Data: []byte("---\nname: check\ndescription: Check docs\n---\nCheck docs.")},
		},
	}
	if files, renderErr := p.RenderSkill(
		t.Context(),
		item,
	); renderErr != nil || len(files) != 1 ||
		files[0].Path != ".agents/skills/check/SKILL.md" {
		t.Fatal(renderErr)
	}
	item.Files = append(
		item.Files,
		models.File{Path: "agents/openai.yaml", Data: []byte("policy:\n  allow_implicit_invocation: false\n")},
	)
	if _, err = p.RenderSkill(t.Context(), item); err == nil {
		t.Fatal("lost manual invocation policy")
	}
	item.Files = item.Files[:1]
	item.Files[0].Data = []byte(
		"---\nname: check\ndescription: Check docs\ndisable-model-invocation: true\n---\nCheck docs.",
	)
	if _, err = p.RenderSkill(t.Context(), item); err == nil {
		t.Fatal("lost Claude invocation restriction")
	}
}
