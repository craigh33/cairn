package codex_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
)

func TestMissingTools(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, body := range map[string]string{
		".codex/config.toml":           "[mcp_servers.local]\nenabled=true\n[mcp_servers.offline]\nenabled=false",
		".agents/skills/demo/SKILL.md": "---\nname: demo\ndescription: Check dependencies\n---\nReview.",
		".agents/skills/demo/agents/openai.yaml": `dependencies:
  tools:
    - {type: mcp, value: local}
    - {type: mcp, value: offline}
    - {type: mcp, value: absent}
`,
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reader := codex.New(dir)
	items, err := reader.Skills(t.Context(), models.Scope{})
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	warnings := strings.Join(items[0].Warnings, " ")
	if !strings.Contains(warnings, "offline") || !strings.Contains(warnings, "absent") ||
		strings.Contains(warnings, "local") {
		t.Fatal(warnings)
	}
	if _, err := reader.RenderSkill(t.Context(), items[0]); err == nil {
		t.Fatal("staged unverified tools")
	}
}

func TestRenderSkillChecksDestinationProfile(t *testing.T) {
	t.Parallel()
	repo, profile := t.TempDir(), t.TempDir()
	item := models.Artifact{
		Entry: models.Entry{
			Kind:       models.Bundle,
			Path:       "projects/demo/skills/sub/check",
			Scope:      models.Scope{Project: "demo", Directory: "sub"},
			Source:     models.Origin{Tool: "claude"},
			Extensions: map[string]string{"native.path": "sub/.claude/skills/check"},
		},
		Files: []models.File{
			{Path: "SKILL.md", Data: []byte("---\nname: check\ndescription: Check docs\n---\nReview.")},
		},
	}
	file := filepath.Join(profile, "config.toml")
	target := filepath.Join(repo, "sub/.agents/skills/check/SKILL.md")
	config := "[[skills.config]]\npath='" + target + "'\nenabled=false\n"
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	p := codex.New(repo)
	if _, err := p.RenderSkill(t.Context(), item); err != nil {
		t.Fatal("unrelated profile blocked staging", err)
	}
	p = p.WithHome(profile)
	if _, err := p.RenderSkill(t.Context(), item); err == nil {
		t.Fatal("ignored disabled target path")
	}
	config += "[[skills.config]]\nname='check'\nenabled=true\n"
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RenderSkill(t.Context(), item); err != nil {
		t.Fatal("ignored last matching override", err)
	}
	if item.Extensions["native.path"] != "sub/.claude/skills/check" {
		t.Fatal("rewrote source path")
	}
}
