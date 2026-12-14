// Package postgres opens PostgreSQL stores.
package postgres

import (
	"context"
	"errors"

	_ "github.com/jackc/pgx/v5/stdlib" // Register pgx with database/sql.

	"github.com/craigh33/cairn/internal/database"
	"github.com/craigh33/cairn/internal/repository"
)

// Preview reads an existing PostgreSQL store without applying migrations.
func Preview(ctx context.Context, dsn string) (*repository.Notes, error) {
	if dsn == "" {
		return nil, errors.New("PostgreSQL requires a connection string")
	}
	return repository.Preview(ctx, "pgx", dsn)
}

// Open connects using a user-supplied DSN.
func Open(ctx context.Context, dsn string) (*repository.Notes, error) {
	if dsn == "" {
		return nil, errors.New("PostgreSQL requires a connection string")
	}
	db, err := database.Open(ctx, "pgx", dsn)
	if err != nil {
		return nil, err
	}
	return &repository.Notes{DB: db}, nil
}
