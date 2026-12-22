package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/craigh33/cairn/db/migrations"
)

// Preview inspects the schema using SELECT only. A store without a notes
// table is empty until the first write initialises the database.
func Preview(ctx context.Context, driver, dsn string) (*Notes, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	db.SetMaxOpenConns(1)
	empty, err := emptyStore(ctx, db, driver)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Notes{DB: db, empty: empty}, nil
}

func emptyStore(ctx context.Context, db *sql.DB, driver string) (bool, error) {
	query := "SELECT to_regclass('cairn_schema') IS NOT NULL, to_regclass('cairn_notes') IS NOT NULL"
	if driver == "sqlite" {
		query = `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='cairn_schema'),
    EXISTS(SELECT 1 FROM sqlite_schema WHERE name='cairn_notes')`
	}
	var schema, notes bool
	if err := db.QueryRowContext(ctx, query).Scan(&schema, &notes); err != nil {
		return false, readFailure(ctx, err)
	}
	if !schema && !notes {
		return true, nil
	}
	var version int
	scripts, err := migrations.Scripts.ReadDir(".")
	const latest = "SELECT MAX(version) FROM cairn_schema"
	if err != nil || !schema || !notes {
		return false, errors.New("cannot preview this database schema")
	}
	if err = db.QueryRowContext(ctx, latest).Scan(&version); err != nil {
		return false, readFailure(ctx, err)
	}
	if version < 1 || version > len(scripts) {
		return false, errors.New("cannot preview this database schema")
	}
	return false, nil
}
