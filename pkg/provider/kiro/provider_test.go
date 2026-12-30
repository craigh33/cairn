package kiro_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/kiro"
)

func TestPersonalAndWorkspace(t *testing.T) {
	t.Parallel()
	var selected []models.Artifact
	for _, project := range []string{"", "demo"} {
		dir := prepare(t, project)
		docs, err := kiro.New(dir).Instructions(t.Context(), models.Scope{Project: project})
		if err != nil || len(docs) != 1 || docs[0].Kind != models.Guidance {
			t.Fatal(docs, err)
		}
		selected = append(selected, docs[0])
	}
	if selected[0].ID == selected[1].ID || selected[0].Scope == selected[1].Scope {
		t.Fatal("steering origins collapsed")
	}
}

func TestRenderInstruction(t *testing.T) {
	t.Parallel()
	root := prepare(t, "demo")
	p := kiro.New(root).WithEngine("v3")
	scope := models.Scope{Project: "demo"}
	before, err := p.Instructions(t.Context(), scope)
	if err != nil || len(before) != 1 {
		t.Fatal(before, err)
	}
	data := []byte("---\ninclusion: null\n---\nReview me.")
	before[0].Files[0].Data = data
	if files, err := p.RenderInstruction(t.Context(), before[0]); err == nil || len(files) != 0 {
		t.Error("staged an edited rule with a missing inclusion value")
	}
	if err := os.WriteFile(filepath.Join(root, ".kiro/steering/style.md"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := p.Instructions(t.Context(), scope)
	if err != nil || len(after) != 1 || after[0].Activation != "unresolved" || len(after[0].Warnings) == 0 {
		t.Fatal("expected unresolved guidance and a review warning", after, err)
	}
}

func prepare(t *testing.T, project string) string {
	t.Helper()
	dir := t.TempDir()
	steering := filepath.Join(dir, ".kiro", "steering")
	if err := os.MkdirAll(steering, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "personal"
	if project != "" {
		name = "workspace"
	}
	data, err := os.ReadFile("../../../docs/providers/testdata/kiro/" + name + ".md.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steering, "style.md"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}
