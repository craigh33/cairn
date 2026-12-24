package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Retirement holds only the private cleanup work for a portable marker.
type Retirement struct {
	Marker                            models.Retirement
	Pending, ManagedPath, ManagedHash string
}

// Retirements returns the durable suppression set, including interrupted publications.
func (s *Notes) Retirements(ctx context.Context) (map[string]Retirement, error) {
	result := map[string]Retirement{}
	if s.empty {
		return result, ctx.Err()
	}
	var current int
	if err := s.DB.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").Scan(&current); err != nil {
		return nil, failure(ctx)
	}
	const retirementVersion = 10
	if current < retirementVersion {
		return result, nil
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT id,marker,pending,managed_path,managed_hash FROM cairn_retirements")
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		var r Retirement
		if err = rows.Scan(&id, &raw, &r.Pending, &r.ManagedPath, &r.ManagedHash); err != nil ||
			json.Unmarshal([]byte(raw), &r.Marker) != nil || r.Marker.ID != id || r.Marker.Validate() != nil {
			return nil, errors.New("invalid private retirement record")
		}
		result[id] = r
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return result, ctx.Err()
}

// RetirementMarker includes accepted source versions without copying private paths or history.
func (s *Notes) RetirementMarker(ctx context.Context, n models.Memory) (models.Retirement, error) {
	hashes, err := service.RetirementFingerprints(n)
	if err != nil {
		return models.Retirement{}, err
	}
	marker := models.Retirement{
		ID:           n.ID,
		Revision:     n.Revision,
		Fingerprints: hashes,
		ScopeID:      models.StableID("retired", n.Scope, ""),
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT accepted,'' FROM cairn_memory_history WHERE id=$1
		AND NOT (channel=$3 AND checkout='command' AND accepted=id)
		UNION ALL SELECT digest,'' FROM cairn_note_baselines WHERE id=$1
		UNION ALL SELECT '',payload FROM cairn_revisions WHERE stream='' AND id=$1 AND version<$2`,
		n.ID, n.Revision, ReviewedFilePrefix+"command")
	if err != nil {
		return marker, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var digest, payload string
		if err = rows.Scan(&digest, &payload); err != nil {
			return marker, failure(ctx)
		}
		if payload != "" {
			prior, readErr := decode(payload)
			if readErr != nil || prior.ID != n.ID || prior.Scope != n.Scope || prior.Revision >= n.Revision {
				return marker, errors.New("cannot verify private revision history")
			}
			hashes, err = service.RetirementFingerprints(prior)
			if err != nil {
				return marker, err
			}
			marker.Fingerprints = append(marker.Fingerprints, hashes...)
		} else if digest != "" {
			marker.Fingerprints = append(marker.Fingerprints, digest)
		}
	}
	if rows.Err() != nil {
		return marker, failure(ctx)
	}
	slices.Sort(marker.Fingerprints)
	marker.Fingerprints = slices.Compact(marker.Fingerprints)
	return marker, marker.Validate()
}

// Retire suppresses one reviewed identity and removes its exact current payload atomically.
func (s *Notes) Retire(ctx context.Context, r Retirement, current models.Memory, clearHistory bool) error {
	m := r.Marker
	if m.Validate() != nil || current.ID != "" && !service.MatchesRetirement(m, current) {
		return errors.New("retirement does not match this revision, review again")
	}
	if s.BeforeWrite != nil {
		release, err := s.BeforeWrite(ctx, m.ID)
		if err != nil {
			return err
		}
		defer release()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if err = retire(ctx, tx, r, current, clearHistory); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return failure(ctx)
	}
	return nil
}

func retire(ctx context.Context, tx *sql.Tx, r Retirement, current models.Memory, clearHistory bool) error {
	m := r.Marker
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO cairn_retirements (id,marker,pending,managed_path,managed_hash)
		VALUES ($1,$2,$3,$4,$5)`, m.ID, string(raw), r.Pending, r.ManagedPath, r.ManagedHash); err != nil {
		return errors.New("memory retirement changed, review again")
	}
	if err = checkLocal(ctx, tx, m.ID, current); err != nil {
		return err
	}
	if current.ID != "" {
		res, removeErr := tx.ExecContext(
			ctx,
			"DELETE FROM cairn_notes WHERE id=$1 AND revision=$2",
			m.ID,
			current.Revision,
		)
		if removeErr != nil || checkWrite(res) != nil {
			return errors.New("memory changed, review again")
		}
	}
	if _, err = tx.ExecContext(
		ctx,
		`UPDATE cairn_memory_history SET version=version+1,deleted=$1,payload='{}' WHERE id=$2`,
		m.Revision,
		m.ID,
	); err != nil {
		return failure(ctx)
	}
	if clearHistory {
		if _, err = tx.ExecContext(ctx, "DELETE FROM cairn_revisions WHERE stream='' AND id=$1", m.ID); err != nil {
			return failure(ctx)
		}
	}
	return nil
}

type retirementChange struct {
	prior, next models.Retirement
}

// RestoreMemories applies a complete backup atomically without resurrecting a retired identity.
func (s *Notes) RestoreMemories(ctx context.Context, changes []service.Change, markers []models.Retirement) error {
	retired, err := s.Retirements(ctx)
	if err != nil {
		return err
	}
	var keep []service.Change
	for _, change := range changes {
		r, found := retired[change.Memory.ID]
		if !found {
			keep = append(keep, change)
		} else if !service.MatchesRetirement(r.Marker, change.Memory) {
			return errors.New("backup contains a different version of a retired memory, review it first")
		}
	}
	withdraw := map[string]retirementChange{}
	for _, m := range markers {
		prior := retired[m.ID].Marker
		if prior.ID != "" {
			m, err = prior.Merge(m)
			if err != nil {
				return err
			}
			if m.Revision == prior.Revision && slices.Equal(m.Fingerprints, prior.Fingerprints) {
				continue
			}
		}
		withdraw[m.ID] = retirementChange{prior: prior, next: m}
	}
	if len(keep)+len(withdraw) == 0 {
		return ctx.Err()
	}
	return s.save(ctx, keep, withdraw)
}

func restoreRetirement(ctx context.Context, tx *sql.Tx, change retirementChange) error {
	m := change.next
	if change.prior.ID != "" {
		before, err := json.Marshal(change.prior)
		if err != nil {
			return err
		}
		after, err := json.Marshal(m)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE cairn_retirements SET marker=$1 WHERE id=$2 AND marker=$3",
			string(after), m.ID, string(before))
		if err != nil || checkWrite(result) != nil {
			return errors.New("memory retirement changed, review again")
		}
		return nil
	}
	var payload string
	var n models.Memory
	err := tx.QueryRowContext(ctx, "SELECT payload FROM cairn_notes WHERE id=$1", m.ID).Scan(&payload)
	if err == nil {
		if json.Unmarshal([]byte(payload), &n) != nil || !service.MatchesRetirement(m, n) {
			return errors.New("a local edit conflicts with a retirement, review before restoring")
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return failure(ctx)
	}
	if err = m.Validate(); err != nil {
		return err
	}
	return retire(ctx, tx, Retirement{Marker: m}, n, false)
}

// QueueRetirement records the exact managed copy to clean up after replaying an older checkout.
func (s *Notes) QueueRetirement(ctx context.Context, r Retirement) error {
	raw, err := json.Marshal(r.Marker)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE cairn_retirements SET pending=$1,managed_path=$2,managed_hash=$3
		WHERE id=$4 AND marker=$5 AND pending=''`, r.Pending, r.ManagedPath, r.ManagedHash, r.Marker.ID, string(raw))
	if err != nil {
		return failure(ctx)
	}
	return checkWrite(res)
}

// FinishRetirement forgets the private file location only after the checked cleanup succeeds.
func (s *Notes) FinishRetirement(ctx context.Context, r Retirement) error {
	raw, err := json.Marshal(r.Marker)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE cairn_retirements SET pending='',managed_path='',managed_hash=''
		WHERE id=$1 AND pending=$2 AND managed_path=$3 AND managed_hash=$4 AND marker=$5`,
		r.Marker.ID, r.Pending, r.ManagedPath, r.ManagedHash, string(raw))
	if err != nil {
		return failure(ctx)
	}
	return checkWrite(res)
}

// ClearRetiredHistory removes retained local text without allowing a fresh import of the same note.
func (s *Notes) ClearRetiredHistory(ctx context.Context, marker models.Retirement) error {
	raw, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	if _, err = s.DB.ExecContext(ctx, `DELETE FROM cairn_revisions WHERE stream='' AND id=$1
		AND EXISTS (SELECT 1 FROM cairn_retirements WHERE id=$1 AND marker=$2)`, marker.ID, string(raw)); err != nil {
		return failure(ctx)
	}
	return ctx.Err()
}
