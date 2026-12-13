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
