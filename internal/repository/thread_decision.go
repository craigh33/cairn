package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// CheckThreadDecision rejects turns whose project memory already exists or was removed.
func (s *Notes) CheckThreadDecision(ctx context.Context, id string) error {
	const query = `SELECT EXISTS (SELECT 1 FROM cairn_notes WHERE id=$1
		UNION ALL SELECT 1 FROM cairn_retirements WHERE id=$1
		UNION ALL ` + deletionHistory + `)`
	var used bool
	if err := s.DB.QueryRowContext(ctx, query, id).Scan(&used); err != nil {
		return failure(ctx)
	}
	if used {
		return errors.New("this turn was already promoted, choose another turn")
	}
	return nil
}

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
	return s.write(ctx, []string{note.ID}, func(tx *sql.Tx) error {
		// Acquire the same row as a redaction on both drivers. Keep the revision
		// unchanged because the discussion itself does not change.
		const lock = "UPDATE cairn_threads SET revision=revision WHERE project=$1 AND id=$2 AND revision=$3 AND payload=$4 AND ($5='' OR checkout=$5)"
		result, err := tx.ExecContext(
			ctx,
			lock,
			thread.Project,
			thread.ID,
			thread.Revision,
			string(raw),
			s.ThreadCheckout,
		)
		if err != nil {
			return failure(ctx)
		}
		if checkWrite(result) != nil {
			return errThreadConflict
		}
		if err = saveOne(ctx, tx, service.Change{Memory: note}, ""); err != nil {
			return err
		}
		return checkDeletion(ctx, tx, note.ID, 0)
	})
}
