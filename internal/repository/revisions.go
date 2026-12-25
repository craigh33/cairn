package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Revision is a retained local version. A subscriber can correct the same
// upstream revision more than once, so its version is a separate sequence.
type Revision struct {
	Version  int64         `json:"version"`
	Revision int64         `json:"revision"`
	Recorded string        `json:"recorded,omitempty"`
	Origin   string        `json:"origin"`
	Reason   string        `json:"reason"`
	Note     models.Memory `json:"-"`
}

// Summary labels a retained version without displaying its text.
func (r Revision) Summary() string {
	at := r.Recorded
	if at == "" {
		at = "Time unknown"
	}
	return fmt.Sprintf("v%d · %s · %s r%d · %s", r.Version, r.Reason, r.Origin, r.Revision, at)
}

func (r Revision) matches(current models.Memory) bool {
	return r.Note.ID == current.ID && r.Note.Scope == current.Scope && r.Note.Source == current.Source &&
		r.Note.Activation == current.Activation && slices.Equal(r.Note.Targets, current.Targets)
}

func recordRevision(ctx context.Context, tx *sql.Tx, stream, id string, version int64, reason, payload string) error {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	if reason == "Upgrade" {
		at = ""
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO cairn_revisions(stream,id,version,recorded,reason,payload)
		VALUES ($1,$2,$3,$4,$5,$6)`, stream, id, version, at, reason, payload)
	if err != nil {
		return failure(ctx)
	}
	return nil
}

func (r *ModuleRecord) recordRevisions(ctx context.Context, tx *sql.Tx) error {
	if r.Rollback {
		for id, version := range r.appended {
			res, err := tx.ExecContext(ctx, `DELETE FROM cairn_revisions WHERE stream=$1 AND id=$2 AND version=$3`,
				r.Stream, id, version)
			if err != nil || checkWrite(res) != nil {
				return errors.New("module history changed during rollback")
			}
		}
		return nil
	}
	r.appended = make(map[string]int64)
	if r.Restore != nil {
		if err := r.Restore.verify(ctx, tx, r.Stream); err != nil {
			return err
		}
	}
	var prior, current service.ModuleState
	if json.Unmarshal([]byte(r.Snapshot), &current) != nil ||
		r.Previous != "" && json.Unmarshal([]byte(r.Previous), &prior) != nil {
		return errors.New("cannot read accepted module revisions")
	}
	for id := range current.Current.Entries {
		n, ok := current.Memory(id)
		if !ok {
			continue
		}
		reason := "Module source"
		if current.Overrides[id] != "" {
			reason = "Private correction"
		}
		old, _ := prior.Memory(id)
		if err := r.recordMemory(ctx, tx, old, n, reason); err != nil {
			return err
		}
	}
	return nil
}

func (r *ModuleRecord) recordMemory(ctx context.Context, tx *sql.Tx, old, note models.Memory, reason string) error {
	var version int64
	var previous string
	err := tx.QueryRowContext(ctx, `SELECT version,payload FROM cairn_revisions
		WHERE stream=$1 AND id=$2 ORDER BY version DESC LIMIT 1`, r.Stream, note.ID).Scan(&version, &previous)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return failure(ctx)
	}
	if version == 0 && old.ID != "" {
		raw, marshalErr := json.Marshal(old)
		if marshalErr != nil {
			return failure(ctx)
		}
		version, previous = 1, string(raw)
		if err = recordRevision(ctx, tx, r.Stream, old.ID, version, "Upgrade", previous); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(note)
	if err != nil {
		return failure(ctx)
	}
	if r.Restore != nil && r.Restore.Note.ID == note.ID {
		reason = fmt.Sprintf("Private correction from v%d", r.Restore.Version)
	} else if previous == string(raw) {
		return nil
	}
	r.appended[note.ID] = version + 1
	return recordRevision(ctx, tx, r.Stream, note.ID, version+1, reason, string(raw))
}

// Revisions lists retained versions in the current note's scope and origin.
// An empty stream identifies an owned note. Older stores are inspected read-only.
func (s *Notes) Revisions(ctx context.Context, stream string, current models.Memory) ([]Revision, error) {
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cairn_schema WHERE version=9)").
		Scan(&ready); err != nil {
		return nil, failure(ctx)
	}
	version := current.Revision
	if stream != "" {
		version = 1
	}
	baseline := []Revision{{
		Version: version, Revision: current.Revision, Note: current, Origin: current.Source.Tool, Reason: "Upgrade",
	}}
	if !ready {
		return baseline, nil
	}
	var versions []Revision
	rows, err := s.DB.QueryContext(ctx, `SELECT version,recorded,reason,payload FROM cairn_revisions
			WHERE stream=$1 AND id=$2 ORDER BY version DESC`, stream, current.ID)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var r Revision
		var body string
		if err = rows.Scan(&r.Version, &r.Recorded, &r.Reason, &body); err != nil {
			return nil, failure(ctx)
		}
		r.Note, err = decode(body)
		if err != nil || r.Note.ID != current.ID {
			return nil, errors.New("invalid retained memory")
		}
		if r.matches(current) {
			r.Revision, r.Origin = r.Note.Revision, r.Note.Source.Tool
			versions = append(versions, r)
		}
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	if len(versions) == 0 {
		if stream == "" {
			return nil, errors.New("missing current memory history")
		}
		return baseline, nil
	}
	return versions, nil
}

func (r Revision) verify(ctx context.Context, tx *sql.Tx, stream string) error {
	data, err := json.Marshal(r.Note)
	if err != nil {
		return failure(ctx)
	}
	res, err := tx.ExecContext(ctx, `UPDATE cairn_revisions SET version=version
		WHERE stream=$1 AND id=$2 AND version=$3 AND payload=$4 AND recorded=$5`,
		stream, r.Note.ID, r.Version, string(data), r.Recorded)
	if err != nil || checkWrite(res) != nil {
		return errors.New("retained revision changed, review again")
	}
	return nil
}

// ClearRevisions removes only reviewed prior snapshots. The current version,
// source agreements and deletion markers stay intact.
func (s *Notes) ClearRevisions(ctx context.Context, stream string, revisions []Revision) error {
	if len(revisions) < 2 {
		return errors.New("no earlier revisions to clear")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	current := revisions[0]
	if err = current.verify(ctx, tx, stream); err != nil {
		return err
	}
	for _, r := range revisions[1:] {
		result, removeErr := tx.ExecContext(ctx, `DELETE FROM cairn_revisions WHERE stream=$1 AND id=$2
			AND version=$3 AND recorded=$4 AND NOT EXISTS (
				SELECT 1 FROM cairn_revisions WHERE stream=$1 AND id=$2 AND version>$5
			)`, stream, current.Note.ID, r.Version, r.Recorded, current.Version)
		if removeErr != nil || checkWrite(result) != nil {
			return errors.New("memory history changed, review again")
		}
	}
	if tx.Commit() != nil {
		return failure(ctx)
	}
	return nil
}

// RestoreRevision writes only retained text into the live record. Both
// comparisons are enclosed by the transaction and normal delivery guard.
func (s *Notes) RestoreRevision(ctx context.Context, current models.Memory, target Revision) error {
	if !target.matches(current) || target.Version >= current.Revision {
		return errors.New("choose an earlier revision of this memory")
	}
	if s.BeforeWrite != nil {
		release, err := s.BeforeWrite(ctx, current.ID)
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
	if err = checkLocal(ctx, tx, current.ID, current); err != nil {
		return err
	}
	if err = target.verify(ctx, tx, ""); err != nil {
		return err
	}
	change := service.Change{Expected: current.Revision, Memory: current}
	change.Memory.Content = target.Note.Content
	change.Memory.Revision++
	change.Memory.Updated = time.Now().UTC()
	if err = saveOne(ctx, tx, change, fmt.Sprintf("Restored v%d", target.Version)); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return failure(ctx)
	}
	return nil
}
