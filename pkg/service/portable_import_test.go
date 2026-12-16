package service_test

import (
	"slices"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPortableRestrictions(t *testing.T) {
	t.Parallel()
	rule := func(id string, scope models.Scope) models.Artifact {
		return models.Artifact{
			Entry: models.Entry{
				ID: id, Scope: scope, Kind: models.Conditional,
				Source:     models.Origin{Tool: "kiro", Format: "markdown"},
				Path:       scope.Prefix() + "/rules/" + id + ".md",
				Activation: "fileMatch", Targets: []string{"kiro"},
				Extensions: map[string]string{"native.path": id + ".md", "native.selector": "*.go"},
			},
			Files: []models.File{{Path: id + ".md", Data: []byte("Keep tests local")}},
		}
	}
	scope := models.Scope{Project: "demo"}
	old := rule("a", scope)
	stored := []models.Artifact{old}
	for _, tc := range []struct {
		name string
		edit func(*models.Artifact)
	}{
		{"activation", func(item *models.Artifact) { item.Activation = "manual" }},
		{"target", func(item *models.Artifact) { item.Targets = []string{"cursor"} }},
		{"selector", func(item *models.Artifact) { item.Extensions["native.selector"] = "*.md" }},
		{"content", func(item *models.Artifact) { item.Files[0].Data = []byte("Other") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			same, other := rule("a", scope), rule("b", scope)
			tc.edit(&same)
			tc.edit(&other)
			got := service.ComparePortable(stored, []models.Artifact{same, other})
			if got[0].Action != service.PortableConflict || got[1].Action != service.PortableNew {
				t.Fatalf("unexpected classifications: %v", got)
			}
			if _, err := service.Select([]models.Artifact{old, same}, []string{old.ID}); err == nil {
				t.Fatal("accepted ambiguous candidate ID")
			}
		})
	}

	personal := rule("c", models.Scope{})
	project := rule("d", models.Scope{Project: "other"})
	nested := rule("e", models.Scope{Project: "demo", Directory: "cmd"})
	occupied := rule("f", scope)
	occupied.Path = old.Path
	items := []models.Artifact{old, rule("b", scope), personal, project, nested, occupied}
	got := service.ComparePortable(stored, items)
	for i, want := range []string{"unchanged", "duplicate", "new", "new", "new", "conflict"} {
		if d := got[i]; d.ID != items[i].ID || d.Action != want || d.Reason == "" || d.Scope != items[i].Scope {
			t.Fatalf("decision %d: %v", i, d)
		}
	}
}

func TestPortableSkillFingerprint(t *testing.T) {
	t.Parallel()
	first := models.Artifact{
		Entry: models.Entry{ID: "a", Kind: models.Bundle, Path: "personal/skills/a"},
		Files: []models.File{
			{Path: "SKILL.md", Data: []byte("Review")},
			{Path: "scripts/check", Data: []byte("exit 1"), Executable: true},
		},
	}
	second := first
	second.ID, second.Path = "b", "personal/skills/b"
	second.Files = slices.Clone(first.Files)
	slices.Reverse(second.Files)
	got := service.ComparePortable(nil, []models.Artifact{first, second})
	if len(got) != 2 || got[0].Action != service.PortableNew || got[1].Action != service.PortableDuplicate ||
		got[0].Fingerprint != got[1].Fingerprint {
		t.Fatal("expected two bundles with identical contents")
	}
	second.Files[0].Executable = false
	if service.ComparePortable([]models.Artifact{first}, []models.Artifact{second})[0].Action != service.PortableNew {
		t.Fatal("ignored executable mode")
	}
	second.Files[0].Executable = true
	second.Files[0].Path = "scripts/other"
	if service.ComparePortable([]models.Artifact{first}, []models.Artifact{second})[0].Action != service.PortableNew {
		t.Fatal("ignored renamed asset")
	}
}
