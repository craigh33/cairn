package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// History identifies one private comparison. Root is never used as an
// instruction to read a file. Discovery supplies the approved sources.
type History struct {
	Channel, Root, ID string
	Version           int64
	Agreement         service.Agreement
}

// ReviewedFilePrefix marks sources that require an explicit file selection.
const ReviewedFilePrefix = "file-"

// RefreshHistories returns automatic source comparisons for one project, or
// all scopes for a full refresh. Reviewed files have a separate import path.
func (s *Notes) RefreshHistories(ctx context.Context, project string) ([]History, error) {
	// Deleting a note removes its scope and text. Keep the remaining revision
	// and fingerprint so an unchanged source cannot recreate it on startup.
	return s.readHistories(ctx, `SELECT channel,checkout,id,version,deleted,accepted,payload
 FROM cairn_memory_history
 WHERE channel NOT LIKE $1 AND ($2='' OR deleted>0 OR id IN (
    SELECT id FROM cairn_notes WHERE project=$2 AND directory=''
 ))
 ORDER BY channel,checkout,id`, ReviewedFilePrefix+"%", project)
}

// SourceHistories returns only the recorded locations for one source and memory.
func (s *Notes) SourceHistories(ctx context.Context, channel, id string) ([]History, error) {
	return s.readHistories(ctx, `SELECT channel,checkout,id,version,deleted,accepted,payload
 FROM cairn_memory_history WHERE channel=$1 AND id=$2`, channel, id)
}

func (s *Notes) readHistories(ctx context.Context, query string, args ...any) ([]History, error) {
	if s.empty {
		return nil, ctx.Err()
	}
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM cairn_schema WHERE version=7)").
		Scan(&ready); err != nil {
		return nil, failure(ctx)
	}
	if !ready {
		return nil, errors.New("run cairn sync to upgrade memory history before reviewing")
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	var result []History
	for rows.Next() {
		var h History
		var raw string
		if err = rows.Scan(
			&h.Channel,
			&h.Root,
			&h.ID,
			&h.Version,
			&h.Agreement.Deleted,
			&h.Agreement.Accepted,
			&raw,
		); err != nil {
			return nil, failure(ctx)
		}
		if json.Unmarshal([]byte(raw), &h.Agreement) != nil {
			return nil, errors.New("invalid private memory history")
		}
		result = append(result, h)
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return result, nil
}

// CommitComparison updates the record, source agreement and portable
// transfer guard atomically. A stale review rolls the whole transaction back.
func (s *Notes) CommitComparison(ctx context.Context, h History, c service.Comparison) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if err = writeHistory(ctx, tx, h, c.Next); err != nil {
		return err
	}
	if c.Change != nil {
		err = saveOne(ctx, tx, *c.Change)
	} else {
		err = checkLocal(ctx, tx, h.ID, c.Local)
	}
	if err != nil {
		return err
	}
	if h.Channel == PortableSource {
		hash, e := service.Fingerprint(c.Incoming)
		if e != nil {
			return e
		}
		if err = writeBaseline(ctx, tx, h.Root, h.ID, hash); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}

func checkLocal(ctx context.Context, tx *sql.Tx, id string, n models.Memory) error {
	var payload string
	err := tx.QueryRowContext(ctx, "SELECT payload FROM cairn_notes WHERE id=$1", id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) && n.ID == "" {
		return nil
	}
	want, e := json.Marshal(n)
	if err != nil || e != nil || string(want) != payload {
		return errors.New("private memory changed, review again")
	}
	return nil
}

func writeHistory(ctx context.Context, tx *sql.Tx, h History, next service.Agreement) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return errors.New("invalid agreement")
	}
	args := []any{h.Channel, h.Root, h.ID, next.Deleted, next.Accepted, string(raw)}
	query := `INSERT INTO cairn_memory_history(channel,checkout,id,version,deleted,accepted,payload)
 VALUES($1,$2,$3,1,$4,$5,$6) ON CONFLICT(channel,checkout,id) DO NOTHING`
	if h.Version != 0 {
		query = `UPDATE cairn_memory_history SET version=version+1,deleted=$4,accepted=$5,payload=$6
 WHERE channel=$1 AND checkout=$2 AND id=$3 AND version=$7`
		args = append(args, h.Version)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return failure(ctx)
	}
	return checkWrite(res)
}

// PortableSource identifies the portable checkout independently of a provider.
const PortableSource = "portable"

func (s *Notes) portableHistory(ctx context.Context, root, id string) (History, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return History{}, errors.New("invalid source directory")
	}
	rows, err := s.readHistories(ctx, `SELECT channel,checkout,id,version,deleted,accepted,payload
 FROM cairn_memory_history WHERE channel=$1 AND checkout=$2 AND id=$3`, PortableSource, dir, id)
	if err != nil {
		return History{}, err
	}
	if len(rows) == 0 {
		return History{Channel: PortableSource, Root: dir, ID: id}, nil
	}
	return rows[0], nil
}

// PullPortable commits one reviewed note and its exact source agreement together.
func (s *Notes) PullPortable(ctx context.Context, root string, n models.Memory, baseline string) error {
	h, err := s.portableHistory(ctx, root, n.ID)
	if err != nil {
		return err
	}
	// IDs are global. Directory scopes within a project share its portable paths.
	notes, err := s.list(ctx, "SELECT payload FROM cairn_notes WHERE id=$1 OR project=$2", n.ID, n.Scope.Project)
	if err != nil {
		return err
	}
	c, err := service.ComparePull(n, notes, h.Agreement, baseline)
	if err != nil {
		return err
	}
	if c.Change == nil && reflect.DeepEqual(c.Next, h.Agreement) && baseline == c.Next.Accepted {
		return nil
	}
	return s.CommitComparison(ctx, h, c)
}

// ConfirmPortable binds a reviewed push to its exact source copy.
func (s *Notes) ConfirmPortable(ctx context.Context, root string, n models.Memory) error {
	h, err := s.portableHistory(ctx, root, n.ID)
	if err != nil {
		return err
	}
	c, err := service.CompareMemory(n, n, service.Agreement{}, "")
	if err != nil {
		return err
	}
	return s.CommitComparison(ctx, h, c)
}
