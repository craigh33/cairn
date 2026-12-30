// Package database owns the SQL connection and schema lifecycle.
package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/db/migrations"
)

// Connect prepares the single connection shared by read-only previews and writable stores.
func Connect(driver, dsn string) (*sql.DB, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Open initialises a local store and applies pending migrations.
func Open(ctx context.Context, driver, dsn string) (*sql.DB, error) {
	db, err := Connect(driver, dsn)
	if err != nil {
		return nil, err
	}
	if err = migrate(ctx, db, driver); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB, driver string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.New("database unavailable")
	}
	defer func() { _ = tx.Rollback() }()
	// Serialise first-open DDL before checking the version, even for a new schema.
	if driver == "pgx" {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('cairn.schema'))"); err != nil {
			return errors.New("cannot lock database schema")
		}
	}
	if _, err := tx.ExecContext(
		ctx,
		"CREATE TABLE IF NOT EXISTS cairn_schema (version INTEGER PRIMARY KEY)",
	); err != nil {
		return errors.New("schema setup failed")
	}
	var current int
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM cairn_schema").Scan(&current); err != nil {
		return errors.New("cannot read schema version")
	}
	files, err := migrations.Scripts.ReadDir(".")
	if err != nil || current > len(files) || current < 0 {
		return errors.New("unsupported database schema")
	}
	for i, file := range files[current:] {
		script, err := migrations.Scripts.ReadFile(file.Name())
		if err != nil {
			return errors.New("missing migration")
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return errors.New("migration failed")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO cairn_schema (version) VALUES ($1)", current+i+1); err != nil {
			return errors.New("migration version conflict")
		}
	}
	if current < identityVersion {
		if _, err := tx.ExecContext(ctx, "INSERT INTO cairn_identity (id) VALUES ($1)", uuid.NewString()); err != nil {
			return errors.New("cannot assign private store identity")
		}
	}
	if err := tx.Commit(); err != nil {
		return errors.New("migration commit failed")
	}
	return nil
}
