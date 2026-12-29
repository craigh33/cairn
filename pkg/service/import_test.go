package service_test

import (
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestSelectSources(t *testing.T) {
	t.Parallel()
	items := []models.Artifact{noteCandidate("Choice"), noteCandidate("choice")}
	ids := []string{"Choice", "choice"}
	selected, err := service.SelectSources(items, ids)
	if err != nil || len(selected) != 2 {
		t.Fatal("lost a source before comparing private notes", err)
	}
	if _, err = service.Select(items, ids); err == nil {
		t.Fatal("accepted aliased destinations for portable writes")
	}
}

func TestImportDecision(t *testing.T) {
	t.Parallel()
	scope := models.Scope{Project: "garden"}
	items := []models.Artifact{
		noteCandidate("same"),
		noteCandidate("copy"),
		noteCandidate("new"),
		noteCandidate("restricted"),
		noteCandidate("edited"),
	}
	for i := range items {
		items[i].Scope = scope
		items[i].Path = scope.Prefix() + "/notes/" + items[i].ID + ".md"
	}
	items[2].Files[0].Data = []byte("New choice")
	items[3].Targets = []string{"codex"}
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	seed, err := svc.PrepareImport(ctx, scope, items, []string{"same", "edited"})
	if err != nil {
		t.Fatal(err)
	}
	db.notes = seed.Notes()
	stored := []models.Artifact{items[0], items[4]}
	items[4].Files = []models.File{{Path: "edited.md", Data: []byte("Changed choice")}}
	ids := []string{"same", "copy", "new", "restricted", "edited"}
	plan, err := svc.PrepareImport(ctx, scope, items, ids[:4])
	if err != nil {
		t.Fatal(err)
	}
	if plan.Decision("same").Fingerprint != plan.Decision("copy").Fingerprint ||
		plan.Decision("same").Fingerprint == plan.Decision("new").Fingerprint {
		t.Fatal("fingerprints must track contents independently of identity")
	}
	_, err = svc.PrepareImport(ctx, scope, items, ids)
	conflict, ok := errors.AsType[*service.PrivateImportConflictError](err)
	if !ok {
		t.Fatal("expected a blocked selection", err)
	}
	portable := service.ComparePortable(stored, items)
	for i, action := range []string{"unchanged", "duplicate", "new", "new", "conflict"} {
		d := portable[i]
		private := conflict.Decision(ids[i])
		if d.Action != action || d.Reason == "" || private.Reason == "" ||
			d.Fingerprint == [sha256.Size]byte{} || d.Scope != scope || d.Source != items[i].Source {
			t.Fatalf("incomplete decision for %s", ids[i])
		}
		if d.Reason == "pending conflict review" && private.Reason != d.Reason {
			t.Fatal("pending reasons differ")
		}
		private.Reason = d.Reason
		if service.ImportDecision(private) != d {
			t.Fatalf("destinations disagree for %s", ids[i])
		}
	}
}

func TestNestedEnvironmentFile(t *testing.T) {
	t.Parallel()
	if !service.Sensitive(models.File{Path: "examples/.env.local"}) {
		t.Fatal("accepted nested environment file")
	}
}
