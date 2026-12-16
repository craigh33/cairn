package cli

import (
	"context"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// NoteReview previews private notes without staging portable copies.
type NoteReview struct {
	Notes              []models.Memory
	Unchanged          int
	PossibleDuplicates int
	plan               service.PrivateImport
}

// PrepareNotes plans an import of explicitly selected notes in the current scope.
func (w Workspace) PrepareNotes(
	ctx context.Context,
	db *repository.Notes,
	items []models.Artifact,
	ids []string,
) (NoteReview, error) {
	plan, err := service.NewMemories(db).PrepareImport(ctx, models.Scope{Project: w.Project}, items, ids)
	if err != nil {
		return NoteReview{}, err
	}
	return NoteReview{
		Notes:              plan.Notes(),
		Unchanged:          plan.Unchanged(),
		PossibleDuplicates: plan.PossibleDuplicates(),
		plan:               plan,
	}, nil
}

// Duplicate identifies a selected note with matching text in the same scope.
func (r NoteReview) Duplicate(id string) bool { return r.plan.Duplicate(id) }

// Apply saves only the reviewed private candidates, using a single database transaction.
func (r NoteReview) Apply(ctx context.Context, db *repository.Notes) error {
	return service.NewMemories(db).ApplyImport(ctx, r.plan)
}
