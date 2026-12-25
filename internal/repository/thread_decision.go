package repository

import (
	"context"
	"errors"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// SaveThreadDecision creates a separate note only while the approved source
// turn is still visible. A concurrent deletion or redaction invalidates review.
func (s *Notes) SaveThreadDecision(ctx context.Context, thread models.Thread, position int, note models.Memory) error {
	raw, err := service.ExportThread(thread)
	if err != nil || position < 1 || position > len(thread.Turns) {
		return errThreadConflict
	}
	turn := thread.Turns[position-1]
	if turn.Redacted || turn.Open || turn.Text != note.Content ||
		note.Scope != (models.Scope{Project: thread.Project}) ||
		note.Revision != 1 {
		return errors.New("review a single resolved decision for this project")
	}
	if s.BeforeWrite != nil {
		release, lockErr := s.BeforeWrite(ctx, note.ID)
		if lockErr != nil {
			return lockErr
		}
		defer release()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	// Acquire the same row as a redaction on both drivers. Keep the revision
	// unchanged because the discussion itself does not change.
	const lock = "UPDATE cairn_threads SET revision=revision WHERE project=$1 AND id=$2 AND revision=$3 AND payload=$4 AND ($5='' OR checkout=$5)"
	result, err := tx.ExecContext(ctx, lock, thread.Project, thread.ID, thread.Revision, string(raw), s.ThreadCheckout)
	if err != nil {
		return failure(ctx)
	}
	if checkWrite(result) != nil {
		return errThreadConflict
	}
	if err = saveOne(ctx, tx, service.Change{Memory: note}, ""); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return failure(ctx)
	}
	return nil
}
