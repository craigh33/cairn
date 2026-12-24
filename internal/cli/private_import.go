package cli

import (
	"context"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// NoteReview previews private notes without staging portable copies.
type NoteReview struct {
	Notes              []models.Memory
	Unchanged          int
	PossibleDuplicates int
	plan               service.PrivateImport
	root               string
}

// KnownRetirements combines private and portable retirement markers for import review.
func KnownRetirements(ctx context.Context, db *repository.Notes, root string) (map[string]models.Retirement, error) {
	records, err := db.Retirements(ctx)
	if err != nil {
		return nil, err
	}
	if root == "" {
		cfg, readErr := config.Load()
		if readErr != nil {
			return nil, readErr
		}
		root = cfg.Root
	}
	m, _, err := dotfiles.Load(filesystem.NewPlan(root))
	if err != nil {
		return nil, err
	}
	markers := map[string]models.Retirement{}
	for id, r := range records {
		markers[id] = r.Marker
	}
	retired, err := m.MergeRetirements(markers)
	if err != nil {
		return nil, err
	}
	for _, marker := range retired {
		markers[marker.ID] = marker
	}
	return markers, nil
}

// PrepareNotes plans an import of explicitly selected notes in the current scope.
func (w Workspace) PrepareNotes(
	ctx context.Context,
	db *repository.Notes,
	items []models.Artifact,
	ids []string,
) (NoteReview, error) {
	markers, err := KnownRetirements(ctx, db, w.Root)
	if err != nil {
		return NoteReview{}, err
	}
	svc := service.NewMemories(db).WithRetirements(markers)
	plan, err := svc.PrepareImport(ctx, models.Scope{Project: w.Project}, items, ids)
	if err != nil {
		return NoteReview{}, err
	}
	return NoteReview{
		Notes:              plan.Notes(),
		Unchanged:          plan.Unchanged(),
		PossibleDuplicates: plan.PossibleDuplicates(),
		plan:               plan,
		root:               w.Root,
	}, nil
}

// Duplicate identifies a selected note with matching text and restrictions in the same scope.
func (r NoteReview) Duplicate(id string) bool { return r.plan.Duplicate(id) }

// FirstPrivateNote returns the first note included by the reviewed duplicate
// policy, or a zero value when this selection has no private writes.
func (r GroupReview) FirstPrivateNote() models.Memory {
	for _, note := range r.notes.Notes {
		if r.keep || !r.notes.Duplicate(note.ID) {
			return note
		}
	}
	return models.Memory{}
}

// Apply saves only the reviewed private candidates, using a single database transaction.
func (r NoteReview) Apply(ctx context.Context, db *repository.Notes) error {
	return r.SaveSelection(ctx, db, "", true)
}

// FileConflicts routes a reviewed excerpt to conflict resolution only if the
// selected file, provider and store still match the original review.
func (g ImportGroup) FileConflicts(ctx context.Context, open OpenStore) ([]MemoryConflict, error) {
	if g.file() == "" {
		return nil, nil
	}
	if _, err := g.current(ctx); err != nil {
		return nil, err
	}
	w := g.workspace
	return Conflicts(ctx, open, ReviewedInput{Path: g.file(), Tool: w.Tool, Project: w.Project})
}
