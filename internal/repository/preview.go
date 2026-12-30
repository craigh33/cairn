package repository

import (
	"context"
	"errors"

	"github.com/craigh33/cairn/internal/database"
)

// Preview inspects the schema using SELECT only. A store without a notes
// table is empty until the first write initialises the database.
func Preview(ctx context.Context, driver, dsn string) (*Notes, error) {
	db, err := database.Connect(driver, dsn)
	if err != nil {
		return nil, err
	}
	empty, err := database.Empty(ctx, db, driver)
	if err != nil {
		_ = db.Close()
		if errors.Is(err, database.ErrPreviewSchema) {
			return nil, err
		}
		return nil, readFailure(ctx, err)
	}
	return &Notes{DB: db, empty: empty}, nil
}
