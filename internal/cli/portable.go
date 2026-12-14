package cli

import (
	"context"
	"errors"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// PreparePortable previews sharing a selected note without activating it.
func (w Workspace) PreparePortable(ctx context.Context, db *repository.Notes, note models.Memory) (Review, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return Review{}, err
	}
	if service.Sensitive(models.File{Path: note.Path, Data: []byte(note.Content)}) {
		return Review{}, errors.New("redact potentially sensitive content before sharing")
	}
	baseline, err := db.Baseline(ctx, w.Root, note.ID)
	if err != nil {
		return Review{}, err
	}
	plan := filesystem.NewPlan(w.Root)
	if err = dotfiles.Push(plan, note, baseline); err != nil {
		return Review{}, err
	}
	return Review{Destination: w.Root, plan: plan}, nil
}
