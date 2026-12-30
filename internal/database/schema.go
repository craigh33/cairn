package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/craigh33/cairn/db/migrations"
)

// ErrPreviewSchema means a partial or unsupported store cannot be read safely.
var ErrPreviewSchema = errors.New("cannot preview this database schema")

// Empty checks for an uninitialised store or validates the existing schema using SELECT only.
// Query errors are returned to the repository for classification before display.
func Empty(ctx context.Context, db *sql.DB, driver string) (bool, error) {
	query := "SELECT to_regclass('cairn_schema') IS NOT NULL, to_regclass('cairn_notes') IS NOT NULL"
	if driver == "sqlite" {
		query = `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='cairn_schema'),
    EXISTS(SELECT 1 FROM sqlite_schema WHERE name='cairn_notes')`
	}
	var schema, notes bool
	if err := db.QueryRowContext(ctx, query).Scan(&schema, &notes); err != nil {
		return false, err
	}
	if !schema && !notes {
		return true, nil
	}
	scripts, err := migrations.Scripts.ReadDir(".")
	if err != nil || !schema || !notes {
		return false, ErrPreviewSchema
	}
	version, err := currentVersion(ctx, db)
	if err != nil {
		return false, err
	}
	if version < 1 || version > len(scripts) {
		return false, ErrPreviewSchema
	}
	return false, nil
}

func currentVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	err := db.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").Scan(&version)
	return version, err
}

const (
	handoffVersion    = 5
	preferenceVersion = 6
	historyVersion    = 7
	identityVersion   = 8
	revisionVersion   = 9
	retirementVersion = 10
	threadVersion     = 11
)

// Feature names a capability that older previews may lack.
type Feature uint8

// Features used by the private store.
const (
	Handoffs Feature = iota
	Preferences
	History
	Modules
	Identity
	Revisions
	Retirements
	Threads
)

// Supports checks the live schema without applying pending migrations.
// Identity and retirements use a minimum schema version. Other features
// require the original migration row even if a later version is present.
func Supports(ctx context.Context, db *sql.DB, feature Feature) (bool, error) {
	versions := [...]int{
		Handoffs: handoffVersion, Preferences: preferenceVersion, History: historyVersion, Modules: identityVersion,
		Identity: identityVersion, Revisions: revisionVersion, Retirements: retirementVersion, Threads: threadVersion,
	}
	if int(feature) >= len(versions) {
		return false, errors.New("unknown database feature")
	}
	if feature == Identity || feature == Retirements {
		current, err := currentVersion(ctx, db)
		return current >= versions[feature], err
	}
	var ready bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM cairn_schema WHERE version=$1)", versions[feature]).
		Scan(&ready)
	return ready, err
}
