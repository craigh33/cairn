package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/craigh33/cairn/pkg/models"
)

// ModuleRecord stores a verified subscription separately from the user's own notes.
type ModuleRecord struct {
	Binding, Module  string
	Version          int64
	Snapshot         string
	Stream, Previous string
	Restore          *Revision
	Rollback         bool
	appended         map[string]int64
}

// Modules loads private data for the current library only. An older preview has no modules.
func (s *Notes) Modules(ctx context.Context, library string) ([]ModuleRecord, error) {
	if s.empty {
		return nil, ctx.Err()
	}
	var enabled bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cairn_schema WHERE version=8)").
		Scan(&enabled); err != nil {
		return nil, failure(ctx)
	}
	if !enabled {
		return nil, nil
	}
	rows, err := s.DB.QueryContext(
		ctx,
		"SELECT binding,module,version,snapshot FROM cairn_modules WHERE library=$1 ORDER BY binding,module",
		library,
	)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	var records []ModuleRecord
	for rows.Next() {
		var rec ModuleRecord
		if err = rows.Scan(&rec.Binding, &rec.Module, &rec.Version, &rec.Snapshot); err != nil {
			return nil, failure(ctx)
		}
		records = append(records, rec)
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return records, nil
}

// SaveModules atomically checks every reviewed revision before publishing a batch.
// The same records retain the appended versions for rollback if grant publication fails.
func (s *Notes) SaveModules(ctx context.Context, library string, records []ModuleRecord) error {
	if len(records) == 0 {
		return ctx.Err()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	for i := range records {
		r := &records[i]
		if !models.ValidName(r.Binding) || !models.ValidName(r.Module) || library == "" || r.Snapshot == "" {
			return errors.New("invalid module record")
		}
		var res sql.Result
		if r.Version == 0 {
			res, err = tx.ExecContext(ctx, `INSERT INTO cairn_modules(library,binding,module,version,snapshot)
    VALUES ($1,$2,$3,1,$4) ON CONFLICT DO NOTHING`, library, r.Binding, r.Module, r.Snapshot)
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE cairn_modules SET version=version+1,snapshot=$4
    WHERE library=$1 AND binding=$2 AND module=$3 AND version=$5`, library, r.Binding, r.Module, r.Snapshot, r.Version)
		}
		if err != nil {
			return failure(ctx)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.New("module changed, refresh and review again")
		}
		if r.Stream != "" {
			if err = r.recordRevisions(ctx, tx); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}
