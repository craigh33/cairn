package kiro_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/kiro"
)

func TestKiroReferences(t *testing.T) {
	t.Parallel()
	const steering = ".kiro/steering/rule.md"
	for _, tc := range []struct{ engine, project, dir, file, text, want string }{
		{"v3", "", "", steering, "#[[file:private.md]]", "~/.kiro/steering/"},
		{"v3", "demo", "src", steering, "#[[file:private.md:4]]", "workspace root"},
		{"v3", "demo", "src", "src/AGENTS.md", "#[[folder:private]]", "directory containing AGENTS.md"},
		{"v3", "demo", "", steering, "#[[file:private.md:2-4]]", "workspace root"},
		{"v2", "demo", "", steering, "#[[file:private.md]] and #[[folder:config]]", "require CLI v3"},
		{"v1", "demo", "", steering, "#[[file:private.md:2-4]]", "require CLI v3"},
		{"v3", "demo", "", steering, "#[[file:private.md:4-2]]", "Malformed"},
		{"v3", "demo", "", steering, "#[[file:private.md:0]]", "Malformed"},
		{"v3", "demo", "", steering, "#[[folder:private:4]]", "Malformed"},
		{"v3", "demo", "", steering, "#[[file:../private.md]]", "unsafe"},
		{"v3", "demo", "", steering, "#[[file:/private.md]]", "unsafe"},
		{"v3", "demo", "", steering, "#[[file:private.md", "Malformed"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			file := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			p := kiro.New(root).WithEngine(tc.engine)
			docs, err := p.Instructions(t.Context(), models.Scope{Project: tc.project, Directory: tc.dir})
			if err != nil || len(docs) != 1 || string(docs[0].Files[0].Data) != tc.text {
				t.Fatal("expected literal reference", err)
			}
			warnings := strings.Join(docs[0].Warnings, " ")
			if !strings.Contains(warnings, tc.want) || strings.Contains(warnings, "private") {
				t.Fatal(warnings)
			}
			files, err := p.RenderInstruction(t.Context(), docs[0])
			if err == nil || !strings.Contains(err.Error(), tc.want) || len(files) > 0 {
				t.Fatal("expected staging refusal", err)
			}
		})
	}
}
