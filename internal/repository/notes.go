// Package repository implements the shared transactional SQL note store.
package repository

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Notes uses portable SQL with positional parameters supported by both drivers.
type Notes struct {
	DB    *sql.DB
	empty bool

	// ThreadCheckout restricts inferred project names to the originating checkout.
	ThreadCheckout string

	// BeforeWrite reserves delivery for affected note IDs before opening the transaction.
	BeforeWrite func(context.Context, ...string) (WriteGuard, error)
}

// WriteGuard keeps local delivery locked through commit or rollback.
// Its zero value leaves delivery unchanged.
type WriteGuard struct {
	// BeforeCommit withdraws old deliveries once all writes pass validation.
	BeforeCommit func() error
	// Release ends the reservation after the transaction finishes.
	Release func()
}

var errNoteNotFound = errors.New("note not found")

// Get reads one record by ID.
func (s *Notes) Get(ctx context.Context, id string) (models.Memory, error) {
	if s.empty {
		return models.Memory{}, cmp.Or(ctx.Err(), errNoteNotFound)
	}
	var body string
	err := s.DB.QueryRowContext(ctx, "SELECT payload FROM cairn_notes WHERE id=$1", id).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Memory{}, errNoteNotFound
	}
	if err != nil {
		return models.Memory{}, failure(ctx)
	}
	return decode(body)
}

func failure(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("note storage operation failed")
}

func decode(body string) (models.Memory, error) {
	var note models.Memory
	if json.Unmarshal([]byte(body), &note) != nil || note.Validate() != nil || note.Kind != models.Note {
		return models.Memory{}, errors.New("invalid stored note")
	}
	return note, nil
}

// List orders an exact scope by stable ID.
func (s *Notes) List(ctx context.Context, scope models.Scope) ([]models.Memory, error) {
	return s.list(
		ctx,
		"SELECT payload FROM cairn_notes WHERE project=$1 AND directory=$2 ORDER BY id",
		scope.Project,
		scope.Directory,
	)
}

// ListAll returns every private scope in stable order for the memory browser.
func (s *Notes) ListAll(ctx context.Context) ([]models.Memory, error) {
	return s.list(ctx, "SELECT payload FROM cairn_notes ORDER BY project,directory,id")
}

func (s *Notes) list(ctx context.Context, query string, args ...any) ([]models.Memory, error) {
	if s.empty {
		return nil, ctx.Err()
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, readFailure(ctx, err)
	}
	defer rows.Close()
	var result []models.Memory
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, failure(ctx)
		}
		note, err := decode(body)
		if err != nil {
			return nil, err
		}
		result = append(result, note)
	}
	if err := rows.Err(); err != nil {
		return nil, readFailure(ctx, err)
	}
	return result, nil
}

// Save commits all records together or leaves the old state intact.
func (s *Notes) Save(ctx context.Context, changes []service.Change) error {
	var ids []string
	if s.BeforeWrite != nil {
		ids = make([]string, 0, len(changes))
		for _, change := range changes {
			ids = append(ids, change.Memory.ID)
		}
	}
	return s.write(ctx, ids, func(tx *sql.Tx) error {
		for _, change := range changes {
			if err := saveOne(ctx, tx, change, ""); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Notes) write(ctx context.Context, ids []string, apply func(*sql.Tx) error) error {
	var guard WriteGuard
	if s.BeforeWrite != nil && len(ids) != 0 {
		var err error
		guard, err = s.BeforeWrite(ctx, ids...)
		if err != nil {
			return err
		}
		if guard.Release != nil {
			defer guard.Release()
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if err = apply(tx); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if guard.BeforeCommit != nil {
		if err = guard.BeforeCommit(); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}

func saveOne(ctx context.Context, tx *sql.Tx, change service.Change, reason string) error {
	n := change.Memory
	if n.Validate() != nil || n.Kind != models.Note || change.Expected < 0 {
		return errors.New("invalid note")
	}
	body, err := json.Marshal(n)
	if err != nil {
		return errors.New("invalid note encoding")
	}
	var result sql.Result
	if change.Expected == 0 {
		result, err = insertNote(ctx, tx, n, string(body))
	} else {
		if n.Revision <= change.Expected {
			return errors.New("invalid next revision")
		}
		result, err = tx.ExecContext(
			ctx,
			"UPDATE cairn_notes SET revision=$1,payload=$2 WHERE id=$3 AND revision=$4 AND project=$5 AND directory=$6",
			n.Revision,
			string(body),
			n.ID,
			change.Expected,
			n.Scope.Project,
			n.Scope.Directory,
		)
	}
	if err != nil {
		return failure(ctx)
	}
	if err = checkWrite(result); err != nil {
		return err
	}
	if reason == "" {
		switch {
		case change.Expected > 0:
			reason = "Edit"
		case n.Source.Tool == "cairn":
			reason = "Added"
		default:
			reason = "Import"
		}
	}
	return recordRevision(ctx, tx, "", n.ID, n.Revision, reason, string(body))
}

func insertNote(ctx context.Context, tx *sql.Tx, n models.Memory, payload string) (sql.Result, error) {
	// Compete for the same unique key as a concurrent retirement, even for an absent note.
	reserved, err := tx.ExecContext(ctx, `INSERT INTO cairn_retirements (id,marker,pending,managed_path,managed_hash)
		VALUES ($1,'','','','') ON CONFLICT (id) DO NOTHING`, n.ID)
	if err != nil || checkWrite(reserved) != nil {
		return reserved, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO cairn_notes (id,project,directory,revision,payload)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`, n.ID, n.Scope.Project, n.Scope.Directory, n.Revision, payload)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM cairn_retirements WHERE id=$1 AND marker=''", n.ID)
	return result, err
}

func checkWrite(result sql.Result) error {
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("note already exists or revision changed")
	}
	return nil
}

// Delete removes the expected version and keeps the deletion revision without the note text.
func (s *Notes) Delete(ctx context.Context, id string, revision int64) error {
	return s.write(ctx, []string{id}, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE cairn_memory_history
			SET version=version+1,deleted=$1,payload='{}' WHERE id=$2`, revision, id); err != nil {
			return failure(ctx)
		}
		// A private-only note has no checkout to remember its deletion for a later backup or pull.
		if _, err := tx.ExecContext(ctx, `INSERT INTO cairn_memory_history
			(channel,checkout,id,version,deleted,accepted,payload)
			SELECT $1,'',$2,1,$3,'','{}'
			WHERE NOT EXISTS (SELECT 1 FROM cairn_memory_history WHERE id=$2)
			AND NOT EXISTS (SELECT 1 FROM cairn_note_baselines WHERE id=$2)`, PortableSource, id, revision); err != nil {
			return failure(ctx)
		}
		result, err := tx.ExecContext(ctx, "DELETE FROM cairn_notes WHERE id=$1 AND revision=$2", id, revision)
		if err != nil {
			return failure(ctx)
		}
		if err = checkWrite(result); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM cairn_revisions WHERE stream='' AND id=$1", id); err != nil {
			return failure(ctx)
		}
		return nil
	})
}
