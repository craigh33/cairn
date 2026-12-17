package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func noteCandidate(id string) models.Artifact {
	return models.Artifact{
		Entry: models.Entry{
			ID: id, Kind: models.Note, Path: "personal/notes/" + id + ".md",
			Source: models.Origin{Tool: "codex", Format: "markdown"},
		},
		Files: []models.File{{Path: id + ".md", Data: []byte("Reviewed note")}},
	}
}

func TestPrivateImportRejectsInvalidSelection(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	svc := service.NewMemories(rejectingStore{})
	for name, change := range map[string]func(*models.Artifact){
		"instruction": func(item *models.Artifact) { item.Kind = models.Guidance },
		"active":      func(item *models.Artifact) { item.Activation = "always" },
		"wrong scope": func(item *models.Artifact) { item.Scope.Project = "demo"; item.Path = "projects/demo/notes/a.md" },
		"wrong path":  func(item *models.Artifact) { item.Path = "projects/demo/notes/a.md" },
		"executable":  func(item *models.Artifact) { item.Files[0].Executable = true },
		"blank":       func(item *models.Artifact) { item.Files[0].Data = []byte(" ") },
		"sensitive":   func(item *models.Artifact) { item.Files[0].Data = []byte("password: example") },
		"binary":      func(item *models.Artifact) { item.Files[0].Data = []byte{0} },
		"multi-file":  func(item *models.Artifact) { item.Files = append(item.Files, item.Files[0]) },
	} {
		item := noteCandidate("a")
		change(&item)
		if _, err := svc.PrepareImport(ctx, models.Scope{}, []models.Artifact{item}, []string{item.ID}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	a := noteCandidate("a")
	b := a
	b.Source.Tool = "kiro"
	if _, err := svc.PrepareImport(ctx, models.Scope{}, []models.Artifact{a, b}, []string{a.ID}); err == nil {
		t.Error("ambiguous ID accepted")
	}
	b.ID = "b"
	if _, err := svc.PrepareImport(ctx, models.Scope{}, []models.Artifact{a, b}, []string{a.ID, b.ID}); err == nil {
		t.Error("ambiguous destination accepted")
	}
}

type importStore struct {
	rejectingStore

	notes []models.Memory
}

func (s *importStore) List(context.Context, models.Scope) ([]models.Memory, error) {
	return s.notes, nil
}

func TestPrivateImportClassifiesChanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	items := []models.Artifact{noteCandidate("a"), noteCandidate("b")}
	prepare := func() (service.PrivateImport, error) {
		return svc.PrepareImport(ctx, models.Scope{}, items, []string{"a", "b"})
	}
	plan, err := prepare()
	if err != nil || len(plan.Notes()) != 2 || plan.PossibleDuplicates() != 1 {
		t.Fatal("in-batch duplicate", err)
	}
	db.notes = plan.Notes()[:1]
	if svc.ApplyImport(ctx, plan) == nil {
		t.Fatal("stale review succeeded")
	}
	plan, err = prepare()
	if err != nil || len(plan.Notes()) != 1 || plan.Unchanged() != 1 || plan.PossibleDuplicates() != 1 {
		t.Fatal("existing duplicate", err)
	}
	db.notes[0].Revision++
	if svc.ApplyImport(ctx, plan) == nil {
		t.Fatal("stale revision accepted")
	}
	original := db.notes[0]
	db.notes[0].Targets = []string{"codex"}
	if _, err = prepare(); err == nil {
		t.Fatal("changed policy accepted")
	}
	db.notes[0] = original
	db.notes[0].Content = "changed"
	if _, err = prepare(); err == nil {
		t.Fatal("changed content accepted")
	}
	db.notes[0] = original
	db.notes[0].ID = "other"
	if _, err = prepare(); err == nil {
		t.Fatal("path collision accepted")
	}
}

func TestPrivateImportCancel(t *testing.T) {
	t.Parallel()
	svc := service.NewMemories(&importStore{})
	ctx, cancel := context.WithCancel(t.Context())
	items, ids := []models.Artifact{noteCandidate("a")}, []string{"a"}
	plan, err := svc.PrepareImport(ctx, models.Scope{}, items, ids)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err = svc.ApplyImport(ctx, plan); !errors.Is(err, context.Canceled) {
		t.Fatalf("apply: %v", err)
	}
	if _, err = svc.PrepareImport(ctx, models.Scope{}, items, ids); !errors.Is(err, context.Canceled) {
		t.Fatalf("prepare: %v", err)
	}
}

func TestPrivateImportInspectNotes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	a, b := noteCandidate("a"), noteCandidate("b")
	plan, err := svc.PrepareImport(ctx, models.Scope{}, []models.Artifact{a, b}, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	db.notes = plan.Notes()
	b.Files[0].Data = []byte("changed")
	conflict := noteCandidate("collision")
	conflict.Path = a.Path
	fresh := noteCandidate("fresh")
	fresh.Files[0].Data = []byte("different")
	invalid := noteCandidate("invalid")
	invalid.Activation = "always"
	secret := noteCandidate("sensitive")
	secret.Files[0].Data = []byte("password: example")
	repeated := noteCandidate("repeated")
	items := []models.Artifact{a, b, conflict, fresh, noteCandidate("copy"), invalid, secret, repeated, repeated}
	statuses, err := svc.InspectNotes(ctx, models.Scope{}, items)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]service.PrivateNoteStatus{
		"a":         service.NoteUnchanged,
		"b":         service.NoteConflict,
		"collision": service.NoteConflict,
		"fresh":     service.NoteNew,
		"copy":      service.NoteDuplicate,
		"invalid":   service.NoteBlocked,
		"sensitive": service.NoteBlocked,
		"repeated":  service.NoteBlocked,
	} {
		if got := statuses[id]; got != want {
			t.Errorf("%s classified as %q, want %q", id, got, want)
		}
	}
}

func TestPrivateConflictHasEverySelectedStatus(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	items := []models.Artifact{noteCandidate("a"), noteCandidate("b"), noteCandidate("c"), noteCandidate("d")}
	initial, err := svc.PrepareImport(ctx, models.Scope{}, items, []string{"b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if initial.Status("b") != service.NoteNew || initial.Status("c") != service.NoteDuplicate ||
		initial.Status("a") != "" {
		t.Fatal("unexpected decisions for the initial selection")
	}
	db.notes = initial.Notes()
	items[1].Files[0].Data = []byte("Revised decision")
	items[0].Files[0].Data = []byte("New decision")
	items[3].Files[0].Data = []byte("New decision")
	plan, err := svc.PrepareImport(ctx, models.Scope{}, items, []string{"b", "d", "c", "a"})
	blocked, ok := errors.AsType[*service.PrivateImportConflictError](err)
	if !ok {
		t.Fatal("expected a blocked selection", err)
	}
	for id, want := range map[string]service.PrivateNoteStatus{
		"b": service.NoteConflict, "d": service.NoteNew, "c": service.NoteUnchanged,
		"a": service.NoteDuplicate, "missing": "",
	} {
		if blocked.Status(id) != want {
			t.Errorf("status for %s = %q, want %q", id, blocked.Status(id), want)
		}
	}
	if len(plan.Notes()) != 0 || svc.ApplyDistinct(ctx, plan) == nil {
		t.Fatal("conflict returned an applicable plan")
	}
	db.notes[0].Content = ""
	if _, err = svc.PrepareImport(ctx, models.Scope{}, items, []string{"b"}); err == nil {
		t.Fatal("invalid stored note accepted")
	}
	if _, ok = errors.AsType[*service.PrivateImportConflictError](err); ok {
		t.Fatal("invalid stored note classified as a reviewable conflict")
	}
}
