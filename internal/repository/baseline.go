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
	if s.empty {
		return "", ctx.Err()
	}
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
	return s.saveAgreement(ctx, root, change, nil, false, false)
}

// SaveVaultAgreement commits a reviewed private revision, optional inactive copy and both comparison hashes together.
func (s *Notes) SaveVaultAgreement(
	ctx context.Context,
	root string,
	change service.Change,
	copyNote *models.Memory,
) error {
	return s.saveAgreement(ctx, root, change, copyNote, true, false)
}

// ConfirmVaultAgreement records both baselines only if the private revision still matches.
func (s *Notes) ConfirmVaultAgreement(ctx context.Context, root string, n models.Memory) error {
	return s.saveAgreement(ctx, root, service.Change{Memory: n}, nil, true, true)
}

func (s *Notes) saveAgreement(
	ctx context.Context,
	root string,
	change service.Change,
	copyNote *models.Memory,
	vault, confirm bool,
) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid source directory")
	}
	digest, err := service.Fingerprint(change.Memory)
	if err != nil {
		return err
	}
	if s.BeforeWrite != nil && !confirm {
		ids := []string{change.Memory.ID}
		if copyNote != nil {
			ids = append(ids, copyNote.ID)
		}
		release, guardErr := s.BeforeWrite(ctx, ids...)
		if guardErr != nil {
			return guardErr
		}
		defer release()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if confirm {
		err = verifyRevision(ctx, tx, change.Memory.ID, digest)
	} else {
		err = saveOne(ctx, tx, change, "Sync")
	}
	if err != nil {
		return err
	}
	if err = writeBaseline(ctx, tx, dir, change.Memory.ID, digest); err != nil {
		return err
	}
	if copyNote != nil {
		if err = saveOne(ctx, tx, service.Change{Memory: *copyNote}, "Copy"); err != nil {
			return err
		}
	}
	if vault {
		raw := fmt.Sprintf("%x", sha256.Sum256([]byte(change.Memory.Content)))
		if err = writeBaseline(ctx, tx, dir, "source/"+change.Memory.ID, raw); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}

func verifyRevision(ctx context.Context, tx *sql.Tx, id, expected string) error {
	var body string
	if err := tx.QueryRowContext(ctx, "SELECT payload FROM cairn_notes WHERE id=$1", id).Scan(&body); err != nil {
		return failure(ctx)
	}
	n, err := decode(body)
	if err != nil {
		return err
	}
	got, err := service.Fingerprint(n)
	if err != nil || got != expected {
		return errors.New("private revision changed")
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
