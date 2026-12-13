package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
)

func TestNativeSelectors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ tool, client, path, fields, replace string }{
		{"kiro", "v3", ".kiro/steering/go.md", "inclusion: fileMatch\nfileMatchPattern: ['api/*.go', 'go.mod']", "api/"},
		{"kiro", "v3", ".kiro/steering/go.md", "inclusion: auto\nname: api\ndescription: Go code", "api"},
		{"kiro", "v3", ".kiro/steering/go.md", "inclusion: auto\nname: api\ndescription: Go code", "Go code"},
		{"cursor", "editor", ".cursor/rules/go.mdc", "alwaysApply: false\nglobs: 'api/*.go'", "api/"},
		{"cursor", "editor", ".cursor/rules/go.mdc", "alwaysApply: false\ndescription: Go code", "Go code"},
		{"antigravity", "app", ".agents/rules/go.md", "trigger: glob\nglob: 'api/*.go'", "api/"},
		{"antigravity", "cli", ".agents/rules/go.md", "trigger: glob\nglobs: 'api/*.go'", "api/"},
		{"antigravity", "cli", ".agents/rules/go.md", "trigger: model_decision\ndescription: Go code", "Go code"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
			head := "---\n" + tc.fields + "\n---\n"
			write(t, repo, tc.path, head+"Original.")
			id := importOne(t, repo, root, tc.tool, tc.client)
			portable := "projects/demo/rules/" + id + ".md"
			args := []string{
				"diff",
				"--root",
				root,
				"--to",
				tc.tool,
				"--client",
				tc.client,
				"--output",
				dest,
				"--project",
				"demo",
				id,
			}
			write(t, root, portable, head+"Revised.")
			if !strings.Contains(transfer(t, 0, args...), "Revised.") {
				t.Fatal("body edit missing")
			}
			replacement := "everything"
			if tc.replace == "api/" {
				replacement = "**/"
			}
			write(t, root, portable, strings.Replace(head, tc.replace, replacement, 1)+"Revised.")
			transfer(t, 1, args...)
			if tc.tool != "cursor" {
				args[0] = "apply"
				transfer(t, 1, args...)
			}
			if files, err := os.ReadDir(dest); err != nil || len(files) > 0 {
				t.Fatal("unexpected staging")
			}
		})
	}
}

func TestLegacyRuleNeedsReview(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, repo, ".kiro/steering/go.md", "---\ninclusion: fileMatch\nfileMatchPattern: '*.go'\n---\nGo.")
	id := importOne(t, repo, root, "kiro", "v3")
	data, err := os.ReadFile(filepath.Join(root, "cairn.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest models.Manifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	delete(manifest.Entries[0].Extensions, "native.selector")
	data, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "cairn.json", string(data))
	transfer(t, 1, "diff", "--root", root, "--to", "kiro", "--client", "v3", "--output", dest, "--project", "demo", id)
}

func TestScanOmitsSelectorText(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	write(t, repo, ".cursor/rules/go.mdc", "---\nalwaysApply: false\ndescription: sensitive example\n---\nBody.")
	output := transfer(t, 0, "scan", "--from", "cursor", "--repo", repo, "--project", "demo", "--json")
	if strings.Contains(output, "sensitive example") || !strings.Contains(output, "native.selector") {
		t.Fatal("expected only a selector fingerprint")
	}
}
