package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Baseline identifies the last agreed private note for a particular source directory.
func (s *Notes) Baseline(ctx context.Context, root, id string) (string, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return "", errors.New("invalid checkout path")
	}
	var digest string
	err = s.DB.QueryRowContext(ctx, "SELECT digest FROM cairn_note_baselines WHERE checkout=$1 AND id=$2", dir, id).
		Scan(&digest)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", failure(ctx)
	}
	return digest, nil
}

// RecordBaseline stores a private comparison hash after a successful transfer.
func (s *Notes) RecordBaseline(ctx context.Context, root string, note models.Memory) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid checkout path")
	}
	digest, err := service.Fingerprint(note)
	if err != nil {
		return err
	}
	return writeBaseline(ctx, s.DB, dir, note.ID, digest)
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func writeBaseline(ctx context.Context, db executor, dir, id, digest string) error {
	if _, err := db.ExecContext(ctx, `INSERT INTO cairn_note_baselines(checkout,id,digest) VALUES ($1,$2,$3)
 ON CONFLICT (checkout,id) DO UPDATE SET digest=excluded.digest`, dir, id, digest); err != nil {
		return failure(ctx)
	}
	return nil
}

// SaveSynced commits a revision together with the hash that protects subsequent local edits.
func (s *Notes) SaveSynced(ctx context.Context, root string, change service.Change) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid source directory")
	}
	digest, err := service.Fingerprint(change.Memory)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if err = saveOne(ctx, tx, change); err != nil {
		return err
	}
	if err = writeBaseline(ctx, tx, dir, change.Memory.ID, digest); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}

// SourceDigest returns the last agreed raw file hash, independent of the private revision.
func (s *Notes) SourceDigest(ctx context.Context, root, id string) (string, error) {
	return s.Baseline(ctx, root, "source/"+id)
}

// RecordSource records the exact external bytes without copying a path or body into the baseline.
func (s *Notes) RecordSource(ctx context.Context, root, id string, data []byte) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid source directory")
	}
	return writeBaseline(ctx, s.DB, dir, "source/"+id, fmt.Sprintf("%x", sha256.Sum256(data)))
}
