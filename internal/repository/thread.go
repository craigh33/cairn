package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ErrThreadNotFound covers absent, deleted and out-of-scope discussions.
var ErrThreadNotFound = errors.New("discussion not found")

// ErrThreadOutsideCheckout lets imports avoid a reserved ID without revealing the discussion.
var ErrThreadOutsideCheckout = fmt.Errorf("%w", ErrThreadNotFound)

// ErrThreadDeleted lets import reviews reject an existing deletion marker.
var ErrThreadDeleted = fmt.Errorf("%w: previously deleted", ErrThreadNotFound)

var errThreadConflict = errors.New("discussion changed or was deleted, review again")

func (s *Notes) threadsReady(ctx context.Context) (bool, error) {
	if s.empty {
		return false, ctx.Err()
	}
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cairn_schema WHERE version=11)").
		Scan(&ready); err != nil {
		return false, readFailure(ctx, err)
	}
	return ready, nil
}

// Thread opens one exact project and thread, without migrating a read-only store.
func (s *Notes) Thread(ctx context.Context, project, id string) (models.Thread, error) {
	ready, err := s.threadsReady(ctx)
	if err != nil {
		return models.Thread{}, err
	}
	if !ready || !models.ValidName(project) || !models.ValidName(id) {
		return models.Thread{}, ErrThreadNotFound
	}
	var raw sql.NullString
	var rev int64
	const query = "SELECT revision,CASE WHEN $3='' OR checkout=$3 THEN payload END FROM cairn_threads WHERE project=$1 AND id=$2"
	err = s.DB.QueryRowContext(ctx, query, project, id, s.ThreadCheckout).Scan(&rev, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Thread{}, ErrThreadNotFound
	}
	if err != nil {
		return models.Thread{}, readFailure(ctx, err)
	}
	if !raw.Valid {
		return models.Thread{}, ErrThreadOutsideCheckout
	}
	if raw.String == "" {
		return models.Thread{}, ErrThreadDeleted
	}
	return storedThread(project, id, rev, raw.String)
}

func storedThread(project, id string, rev int64, raw string) (models.Thread, error) {
	thread, err := service.DecodeThread([]byte(raw))
	if err != nil || thread.ID != id || thread.Project != project || thread.Revision != rev {
		return models.Thread{}, errors.New("invalid stored discussion")
	}
	return thread, nil
}

// Threads searches only this project's current titles and visible messages.
// No searchable copy of the text is retained separately.
func (s *Notes) Threads(ctx context.Context, project, query string) ([]models.ThreadSummary, error) {
	if !models.ValidName(project) {
		return nil, errors.New("choose a project for discussion search")
	}
	ready, err := s.threadsReady(ctx)
	result := []models.ThreadSummary{}
	if err != nil || !ready {
		return result, err
	}
	const statement = "SELECT id,revision,payload FROM cairn_threads WHERE project=$1 AND ($2='' OR checkout=$2) AND payload<>'' ORDER BY id"
	rows, err := s.DB.QueryContext(ctx, statement, project, s.ThreadCheckout)
	if err != nil {
		return nil, readFailure(ctx, err)
	}
	defer rows.Close()
	term := strings.ToLower(query)
	for rows.Next() {
		var id, raw string
		var rev int64
		if err = rows.Scan(&id, &rev, &raw); err != nil {
			return nil, readFailure(ctx, err)
		}
		thread, readErr := storedThread(project, id, rev, raw)
		if readErr != nil {
			return nil, readErr
		}
		match := strings.Contains(strings.ToLower(thread.Title), term)
		for _, turn := range thread.Turns {
			if !turn.Redacted && strings.Contains(strings.ToLower(turn.Text), term) {
				match = true
				break
			}
		}
		if match {
			result = append(
				result,
				models.ThreadSummary{ID: id, Title: thread.Title, Revision: rev, Count: len(thread.Turns)},
			)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, readFailure(ctx, err)
	}
	return result, ctx.Err()
}

// SaveThread publishes the whole reviewed batch with a single conditional write.
// A new record may preserve a later revision from a reviewed export.
func (s *Notes) SaveThread(ctx context.Context, next models.Thread, expected int64) error {
	raw, err := service.ExportThread(next)
	if err != nil {
		return err
	}
	var result sql.Result
	if expected == 0 {
		const insert = "INSERT INTO cairn_threads(project,id,revision,payload,checkout) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING"
		result, err = s.DB.ExecContext(ctx, insert, next.Project, next.ID, next.Revision, string(raw), s.ThreadCheckout)
	} else {
		before, readErr := s.Thread(ctx, next.Project, next.ID)
		if readErr != nil {
			return readErr
		}
		if before.Revision != expected {
			return errThreadConflict
		}
		if err = service.CheckThreadChange(before, next); err != nil {
			return err
		}
		const update = "UPDATE cairn_threads SET revision=$3,payload=$4 WHERE project=$1 AND id=$2 AND revision=$5 AND payload<>''"
		result, err = s.DB.ExecContext(ctx, update, next.Project, next.ID, next.Revision, string(raw), expected)
	}
	if err != nil {
		return readFailure(ctx, err)
	}
	if checkWrite(result) != nil {
		return errThreadConflict
	}
	return nil
}

// DeleteThread discards the complete payload, preserving only identity and
// revision so a stale import cannot silently recreate the discussion.
func (s *Notes) DeleteThread(ctx context.Context, project, id string, expected int64) error {
	if !models.ValidName(project) || !models.ValidName(id) || expected < 1 {
		return errThreadConflict
	}
	marker := expected
	if marker < math.MaxInt64 {
		marker++
	}
	const remove = "UPDATE cairn_threads SET revision=$4,payload='' WHERE project=$1 AND id=$2 AND revision=$3 AND payload<>'' AND ($5='' OR checkout=$5)"
	result, err := s.DB.ExecContext(ctx, remove, project, id, expected, marker, s.ThreadCheckout)
	if err != nil {
		return readFailure(ctx, err)
	}
	if checkWrite(result) != nil {
		return errThreadConflict
	}
	return nil
}
