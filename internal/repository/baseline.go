package repository

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Baseline identifies the last explicitly exchanged note in a particular checkout.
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
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO cairn_note_baselines(checkout,id,digest) VALUES ($1,$2,$3)
 ON CONFLICT (checkout,id) DO UPDATE SET digest=excluded.digest`, dir, note.ID, digest); err != nil {
		return failure(ctx)
	}
	return nil
}
