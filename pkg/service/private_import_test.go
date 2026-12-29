package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPrivateDecision(t *testing.T) {
	t.Parallel()
	item := noteCandidate("a")
	item.Scope.Project = "private-project"
	item.Path = item.Scope.Prefix() + "/notes/a.md"
	svc := service.NewMemories(&importStore{})
	plan, err := svc.PrepareImport(t.Context(), item.Scope, []models.Artifact{item}, []string{item.ID})
	if err != nil {
		t.Fatal(err)
	}
	d := plan.Decision(item.ID)
	if d.Source != item.Source || d.Scope != item.Scope || d.Fingerprint == [sha256.Size]byte{} {
		t.Fatal("missing local comparison data")
	}
	raw, err := json.Marshal(d)
	if err != nil || string(raw) != `{"id":"a","kind":"note","action":"new","reason":"new private note"}` {
		t.Fatal("private JSON must contain only the four report fields", err)
	}
	const want = "a  note  new  new private note"
	if fmt.Sprintf("%+v", d) != want || fmt.Sprintf("%#v", d) != want {
		t.Fatal("unexpected private text report")
	}
}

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

func TestPrepareImportPaths(t *testing.T) {
	t.Parallel()
	for name, pair := range map[string][2]string{
		"case":    {"Choice.md", "choice.md"},
		"unicode": {"Café.md", "cafe\u0301.md"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := &importStore{}
			svc := service.NewMemories(db)
			items := []models.Artifact{noteCandidate("first"), noteCandidate("second")}
			for i, path := range pair {
				items[i].Path = "personal/notes/" + path
				items[i].Files[0].Path = path
			}
			if _, err := svc.PrepareImport(
				t.Context(),
				models.Scope{},
				items,
				[]string{"first", "second"},
			); err == nil {
				t.Fatal("accepted both names in one selection")
			}
			plan, err := svc.PrepareImport(t.Context(), models.Scope{}, items, []string{"first"})
			if err != nil {
				t.Fatal(err)
			}
			db.notes = plan.Notes()
			_, err = svc.PrepareImport(t.Context(), models.Scope{}, items, []string{"second"})
			if err == nil || !strings.Contains(err.Error(), "rename") || !strings.Contains(err.Error(), "first") {
				t.Fatal("expected a conflict with the stored note", err)
			}
		})
	}
}

func TestPrepareImportStoredPaths(t *testing.T) {
	t.Parallel()
	db := &savingImportStore{}
	svc := service.NewMemories(db)
	ctx, scope := t.Context(), models.Scope{}
	items := []models.Artifact{noteCandidate("Choice"), noteCandidate("choice"), noteCandidate("control")}
	items[0].ID, items[1].ID = "first", "second"
	for _, item := range items[:2] {
		item.Revision, item.Updated = 1, time.Now().UTC()
		db.notes = append(db.notes, models.Memory{Entry: item.Entry, Content: string(item.Files[0].Data)})
	}
	items[2].Files[0].Data = []byte("Independent note")
	for _, ids := range [][]string{{"first", "second"}, {"second", "first"}} {
		states, err := svc.InspectNotes(ctx, scope, items)
		if err != nil || states["first"] != service.NoteUnchanged || states["second"] != service.NoteUnchanged {
			t.Fatal("inspection depends on stored order", states, err)
		}
		plan, err := svc.PrepareImport(ctx, scope, items, ids)
		if err != nil || plan.Unchanged() != 2 || len(plan.Notes()) != 0 {
			t.Fatal("unchanged aliases blocked", err)
		}
		plan, err = svc.PrepareImport(ctx, scope, items, append(ids, "control"))
		if err != nil {
			t.Fatal(err)
		}
		if err = svc.ApplyImport(ctx, plan); err != nil || len(db.saved) != 1 || db.saved[0].Memory.ID != "control" {
			t.Fatal("unexpected selection", err)
		}
		slices.Reverse(db.notes)
	}
	items[0].Files[0].Data = []byte("changed")
	_, err := svc.PrepareImport(ctx, scope, items, []string{"first", "second", "control"})
	blocked, ok := errors.AsType[*service.PrivateImportConflictError](err)
	if !ok || blocked.Status("first") != service.NoteConflict || blocked.Status("second") != service.NoteUnchanged {
		t.Fatal("missed an edit to a stored alias", err)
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

func TestInspectNotesRetirements(t *testing.T) {
	t.Parallel()
	item := noteCandidate("topic")
	n := models.Memory{Entry: item.Entry, Content: string(item.Files[0].Data)}
	hashes, err := service.RetirementFingerprints(n)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewMemories(&importStore{}).WithRetirements(map[string]models.Retirement{
		item.ID: {ID: item.ID, ScopeID: models.StableID("retired", item.Scope, ""), Revision: 1, Fingerprints: hashes},
	})
	for text, want := range map[string]service.PrivateNoteStatus{
		n.Content:           service.NoteUnchanged,
		"Edited topic":      service.NoteConflict,
		"password: example": service.NoteBlocked,
	} {
		item.Files[0].Data = []byte(text)
		states, err := svc.InspectNotes(t.Context(), item.Scope, []models.Artifact{item})
		if err != nil {
			t.Fatal(err)
		}
		if got := states[item.ID]; got != want {
			t.Errorf("retired topic classified as %q, want %q", got, want)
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

func TestPrivateImportStoredRestrictions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	stored := noteCandidate("stored")
	stored.Source.Tool = "obsidian"
	stored.Targets = []string{"obsidian"}
	stored.Extensions = map[string]string{"native.path": "Work/Plan.md"}
	initial, err := svc.PrepareImport(ctx, models.Scope{}, []models.Artifact{stored}, []string{stored.ID})
	if err != nil {
		t.Fatal(err)
	}
	db.notes = initial.Notes()

	same := noteCandidate("same")
	same.Targets = []string{"obsidian"}
	same.Extensions = map[string]string{"native.path": "Plan.md", "claude.index": "linked"}
	other := noteCandidate("other")
	other.Targets = []string{"claude"}
	restricted := noteCandidate("restricted")
	restricted.Targets = []string{"obsidian"}
	restricted.Extensions = map[string]string{"native.selector": "*.go"}
	items := []models.Artifact{same, noteCandidate("open"), other, restricted}
	states, err := svc.InspectNotes(ctx, models.Scope{}, items)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.PrepareImport(ctx, models.Scope{}, items, []string{"same", "open", "other", "restricted"})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]service.PrivateNoteStatus{
		"same": service.NoteDuplicate, "open": service.NoteNew, "other": service.NoteNew, "restricted": service.NoteNew,
	} {
		if states[id] != want || plan.Status(id) != want {
			t.Errorf("%s: discovery %q, selection %q, want %q", id, states[id], plan.Status(id), want)
		}
	}
}

type savingImportStore struct {
	importStore

	saved []service.Change
}

func (s *savingImportStore) Save(_ context.Context, changes []service.Change) error {
	s.saved = changes
	return nil
}

func TestPrivateImportExpiry(t *testing.T) {
	t.Parallel()
	const reviewed = "2030-01-01T00:00:00Z"
	item := noteCandidate("a")
	item.Expiry = &models.Expiry{At: reviewed}
	db := &savingImportStore{}
	svc := service.NewMemories(db)
	plan, err := svc.PrepareImport(t.Context(), item.Scope, []models.Artifact{item}, []string{item.ID})
	if err != nil {
		t.Fatal(err)
	}
	item.Expiry.At = "2031-01-01T00:00:00Z"
	notes := plan.Notes()
	if notes[0].Expiry.At != reviewed {
		t.Error("changing the source altered the reviewed expiry")
	}
	notes[0].Expiry.At = "2032-01-01T00:00:00Z"
	if err := svc.ApplyImport(t.Context(), plan); err != nil {
		t.Fatal(err)
	}
	if len(db.saved) != 1 || db.saved[0].Memory.Expiry.At != reviewed {
		t.Error("saved a different expiry from the one reviewed")
	}
}

func TestPrivateImportBatchRestrictions(t *testing.T) {
	t.Parallel()
	db := &savingImportStore{}
	svc := service.NewMemories(db)
	first, second, third := noteCandidate("a"), noteCandidate("b"), noteCandidate("c")
	first.Targets = []string{"claude"}
	third.Targets = []string{"claude"}
	ctx := t.Context()
	plan, err := svc.PrepareImport(
		ctx,
		models.Scope{},
		[]models.Artifact{first, second, third},
		[]string{"a", "b", "c"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if plan.PossibleDuplicates() != 1 || !plan.Duplicate("c") || plan.Duplicate("b") {
		t.Fatal("only the matching target should be treated as a duplicate")
	}
	if err = svc.ApplyDistinct(ctx, plan); err != nil {
		t.Fatal(err)
	}
	if len(db.saved) != 2 || db.saved[0].Memory.ID != "a" || db.saved[1].Memory.ID != "b" {
		t.Fatal("lost a note with different restrictions")
	}
}

func TestPrivateImportRestrictionDrift(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := &importStore{}
	svc := service.NewMemories(db)
	items := []models.Artifact{noteCandidate("a"), noteCandidate("b")}
	initial, err := svc.PrepareImport(ctx, models.Scope{}, items, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	db.notes = initial.Notes()
	plan, err := svc.PrepareImport(ctx, models.Scope{}, items, []string{"b"})
	if err != nil || !plan.Duplicate("b") {
		t.Fatal("expected a duplicate before restrictions changed", err)
	}
	db.notes[0].Targets = []string{"obsidian"}
	if svc.ApplyDistinct(ctx, plan) == nil {
		t.Fatal("save skipped a note using an outdated duplicate decision")
	}
	plan, err = svc.PrepareImport(ctx, models.Scope{}, items, []string{"b"})
	if err != nil || plan.Status("b") != service.NoteNew {
		t.Fatal("the new restrictions should distinguish the two copies", err)
	}
	db.notes[0].Targets = nil
	if svc.ApplyImport(ctx, plan) == nil {
		t.Fatal("save accepted a new duplicate without fresh review")
	}
}
