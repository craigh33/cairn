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
	Topic             string
}

const claudeSource = "claude"

type storedAgreement struct {
	*service.Agreement

	Topic string `json:"topic,omitempty"`
}

// Keep the original topic spelling for filesystem alias checks, even after
// removing the private text and revision history.
func deleteHistory(ctx context.Context, tx *sql.Tx, id string, revision int64) error {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT payload FROM cairn_memory_history
		WHERE channel='claude' AND id=$1 AND deleted=0 LIMIT 1`, id).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return failure(ctx)
	}
	var prior service.Agreement
	if err == nil && json.Unmarshal([]byte(raw), &prior) != nil {
		return errors.New("invalid private memory history")
	}
	deleted, err := json.Marshal(storedAgreement{Topic: prior.Base.Extensions["native.path"]})
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE cairn_memory_history SET version=version+1,deleted=$1,
		payload=CASE WHEN channel!='claude' THEN '{}' WHEN deleted>0 THEN payload ELSE $3 END
		WHERE id=$2`, revision, id, string(deleted)); err != nil {
		return failure(ctx)
	}
	return nil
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

// SourceRoots reports whether each source directory has live memories in any project.
func (s *Notes) SourceRoots(ctx context.Context, channel string) (map[string]bool, error) {
	roots := make(map[string]bool)
	if s.empty {
		return roots, ctx.Err()
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT checkout, MIN(deleted)
 FROM cairn_memory_history WHERE channel=$1 GROUP BY checkout`, channel)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var root string
		var deleted int64
		if err = rows.Scan(&root, &deleted); err != nil {
			return nil, failure(ctx)
		}
		roots[root] = deleted == 0
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return roots, ctx.Err()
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
		stored := storedAgreement{Agreement: &h.Agreement}
		if json.Unmarshal([]byte(raw), &stored) != nil {
			return nil, errors.New("invalid private memory history")
		}
		h.Topic = stored.Topic
		if h.Channel == claudeSource && h.Agreement.Deleted == 0 {
			h.Topic = h.Agreement.Base.Extensions["native.path"]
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
	var ids []string
	if c.Change != nil {
		ids = []string{c.Change.Memory.ID}
	}
	return s.write(ctx, ids, func(tx *sql.Tx) error {
		if err := writeHistory(ctx, tx, h, c); err != nil {
			return err
		}
		var err error
		if c.Change != nil {
			err = saveOne(ctx, tx, *c.Change, "Sync")
		} else {
			err = checkLocal(ctx, tx, h.ID, c.Local)
		}
		if err != nil {
			return err
		}
		if (h.Channel == PortableSource || h.Channel == claudeSource) && h.Version == 0 && c.Local.ID == "" {
			if err = checkDeletion(ctx, tx, h.ID, h.Agreement.Deleted); err != nil {
				return err
			}
		}
		switch h.Channel {
		case CommandSource:
			// A remember request can create a new decision but never restore a deletion.
			return checkDeletion(ctx, tx, h.ID, 0)
		case PortableSource:
			hash, err := service.Fingerprint(c.Incoming)
			if err != nil {
				return err
			}
			return writeBaseline(ctx, tx, h.Root, h.ID, hash)
		default:
			return nil
		}
	})
}

const deletionHistory = `SELECT deleted FROM cairn_memory_history WHERE id=$1 AND deleted>0
	UNION ALL SELECT 1 FROM cairn_note_baselines WHERE id=$1`

// Check after claiming the ID so another source cannot delete it between review and insertion.
func checkDeletion(ctx context.Context, tx *sql.Tx, id string, expected int64) error {
	const query = "SELECT COALESCE(MAX(deleted),0) FROM (" + deletionHistory + ") d"
	var revision int64
	if err := tx.QueryRowContext(ctx, query, id).Scan(&revision); err != nil {
		return failure(ctx)
	}
	if revision != expected {
		return errors.New("private memory changed, review again")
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

func writeHistory(ctx context.Context, tx *sql.Tx, h History, c service.Comparison) error {
	next := c.Next
	stored := storedAgreement{Agreement: &next}
	if h.Channel == claudeSource && next.Deleted > 0 {
		stored = storedAgreement{Topic: c.Incoming.Extensions["native.path"]}
	}
	raw, err := json.Marshal(stored)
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

// CommandSource records decisions saved with the optional agent command.
const CommandSource = ReviewedFilePrefix + "command"

// PortableDeletion retains the last private revision and the portable copies
// acknowledged before or after deletion, without their text or location.
type PortableDeletion struct {
	Revision     int64
	Fingerprints []string
}

// PortableDeletions indexes deleted copies by note ID across checkouts.
// An empty id loads the index once for a full refresh.
func (s *Notes) PortableDeletions(ctx context.Context, id string) (map[string]PortableDeletion, error) {
	deleted := make(map[string]PortableDeletion)
	if s.empty {
		return deleted, ctx.Err()
	}
	// The deletion belongs to the ID across all sources. Only portable
	// acknowledgements can suppress review of an identical portable copy.
	const query = `SELECT d.id,d.accepted,d.deleted FROM (
   SELECT id,CASE WHEN channel=$1 THEN accepted ELSE '' END AS accepted,deleted
   FROM cairn_memory_history WHERE deleted>0
   UNION ALL
   SELECT b.id,CASE WHEN v.id IS NULL THEN b.digest ELSE '' END,1 FROM cairn_note_baselines b
   LEFT JOIN cairn_note_baselines v ON v.checkout=b.checkout AND v.id='source/' || b.id
   WHERE b.checkout NOT LIKE $2 AND b.id NOT LIKE 'source/%'
   AND NOT EXISTS (SELECT 1 FROM cairn_memory_history h WHERE h.channel=$1 AND h.checkout=b.checkout AND h.id=b.id)
 ) d WHERE ($3='' OR d.id=$3) AND NOT EXISTS (SELECT 1 FROM cairn_notes n WHERE n.id=d.id)`
	rows, err := s.DB.QueryContext(ctx, query, PortableSource, reviewPrefix+"%", id)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var noteID, digest string
		var revision int64
		if err = rows.Scan(&noteID, &digest, &revision); err != nil {
			return nil, failure(ctx)
		}
		d := deleted[noteID]
		d.Revision = max(d.Revision, revision)
		if digest != "" {
			d.Fingerprints = append(d.Fingerprints, digest)
		}
		deleted[noteID] = d
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return deleted, nil
}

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
	if h.Version == 0 {
		deleted, e := s.PortableDeletions(ctx, n.ID)
		if e != nil {
			return e
		}
		h.Agreement.Deleted = deleted[n.ID].Revision
	}
	// Directory scopes and case variants of a project share its portable paths.
	notes, err := s.list(
		ctx,
		"SELECT payload FROM cairn_notes WHERE id=$1 OR LOWER(project)=LOWER($2)",
		n.ID,
		n.Scope.Project,
	)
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
