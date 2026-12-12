package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/craigh33/cairn/pkg/models"
)

// Reindex replaces one checkout's private inventory in a single transaction.
func (s *Notes) Reindex(ctx context.Context, root string, items []models.Artifact) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("invalid checkout")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "DELETE FROM cairn_index WHERE checkout=$1", dir); err != nil {
		return failure(ctx)
	}
	for _, item := range items {
		meta, err := json.Marshal(item.Entry)
		if err != nil {
			return errors.New("invalid checkout metadata")
		}
		h := sha256.New()
		for _, file := range item.Files {
			_, _ = fmt.Fprintf(h, "%q %t %d\n", file.Path, file.Executable, len(file.Data))
			_, _ = h.Write(file.Data)
		}
		if _, err := tx.ExecContext(
			ctx,
			"INSERT INTO cairn_index(checkout,id,metadata,digest) VALUES ($1,$2,$3,$4)",
			dir,
			item.ID,
			string(meta),
			hex.EncodeToString(h.Sum(nil)),
		); err != nil {
			return failure(ctx)
		}
	}
	if err := tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}
