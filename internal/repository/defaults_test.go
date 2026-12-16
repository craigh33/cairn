package repository_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/service"
)

func TestDefaultsRevisions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkDefaultsRevisions(t, open(t, driver))
		})
	}
}

func checkDefaultsRevisions(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx, profile := t.Context(), uuid.NewString()
	d, err := db.Defaults(ctx, profile)
	if err != nil || d.Revision != 0 || len(d.Items) != 0 {
		t.Fatal("unexpected profile state", err, d)
	}
	var rules service.Preferences
	if _, err = rules.Suggest("claude", "Always format first"); err != nil {
		t.Fatal(err)
	}
	if err = db.SavePreferences(ctx, profile, rules); err != nil {
		t.Fatal(err)
	}
	if err = d.Change("", "add", "", "Show test results", nil); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveDefaults(ctx, profile, d); err != nil {
		t.Fatal(err)
	}
	if db.SaveDefaults(ctx, profile, d) == nil {
		t.Fatal("stale insert succeeded")
	}
	id := d.Items[0].ID
	stale := d
	if err = stale.Change("other", "use", id, "", []string{"claude"}); err != nil {
		t.Fatal(err)
	}
	if err = d.Change("here", "use", id, "Show integration test results", []string{"codex"}); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveDefaults(ctx, profile, d); err != nil {
		t.Fatal(err)
	}
	if db.SaveDefaults(ctx, profile, stale) == nil {
		t.Fatal("a preview from a different checkout replaced the new approval")
	}
	loaded, err := db.Defaults(ctx, profile)
	if err != nil || !reflect.DeepEqual(loaded, d) {
		t.Fatal("defaults changed", err)
	}
	checkDefaultsIsolation(t, db, profile, rules)
	if err = loaded.Change("", "remove", id, "", nil); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveDefaults(ctx, profile, loaded); err != nil {
		t.Fatal(err)
	}
	empty, err := db.Defaults(ctx, profile)
	if err != nil || empty.Revision != 3 || len(empty.Items) != 0 || db.SaveDefaults(ctx, profile, stale) == nil {
		t.Fatal("removal lost the latest revision", err)
	}
}

func TestDefaultsCancellation(t *testing.T) {
	t.Parallel()
	db := open(t, "sqlite")
	ctx, profile := t.Context(), uuid.NewString()
	var d service.Defaults
	err := d.Change("", "add", "", "Include a summary", nil)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = db.Defaults(cancelled, profile); !errors.Is(err, context.Canceled) {
		t.Fatal("read lost cancellation", err)
	}
	if err = db.SaveDefaults(cancelled, profile, d); !errors.Is(err, context.Canceled) {
		t.Fatal("write lost cancellation", err)
	}
}

func TestDefaultsRejectCorruptCatalog(t *testing.T) {
	t.Parallel()
	db := open(t, "sqlite")
	ctx := t.Context()
	var d service.Defaults
	if err := d.Change("", "add", "", "Include a summary", nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "/home/test/raw-path"} {
		if _, err := db.Defaults(ctx, key); err == nil || db.SaveDefaults(ctx, key, d) == nil {
			t.Fatal("used invalid profile")
		}
	}
	if db.SaveDefaults(ctx, "other", service.Defaults{}) == nil {
		t.Fatal("accepted invalid revision")
	}
	d.Items[0].Text = "private token"
	if db.SaveDefaults(ctx, "other", d) == nil {
		t.Fatal("accepted sensitive content")
	}
	for _, payload := range []string{
		"null", "[", "[] {}",
		`[{"id":"one","text":"private token"}]`,
		`[{"id":"one","text":"private","source":"claude"}]`,
		`[{"id":"one","text":"private","projects":{"a":{"targets":["unknown"]}}}]`,
		`[{"id":"one","text":"private","projects":{"a":{"targets":["codex"],"text":"api key"}}}]`,
	} {
		key := uuid.NewString()
		if _, err := db.DB.ExecContext(
			ctx,
			"INSERT INTO cairn_preferences (binding,revision,payload) VALUES ($1,1,$2)",
			"defaults/"+key,
			payload,
		); err != nil {
			t.Fatal(err)
		}
		got, err := db.Defaults(ctx, key)
		if err == nil || got.Revision != 0 || len(got.Items) != 0 || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid defaults returned or disclosed", err)
		}
	}
}

func TestDefaultsPreviewWithoutSchema(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "empty.sqlite")
	ctx := t.Context()
	db, err := sqlite.Preview(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if d, readErr := db.Defaults(ctx, "profile"); readErr != nil || d.Revision != 0 {
		t.Fatal(readErr)
	}
	if _, err = os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created private state during preview")
	}
	older := open(t, "sqlite")
	if _, err = older.DB.ExecContext(ctx, "DELETE FROM cairn_schema WHERE version >= 6"); err != nil {
		t.Fatal(err)
	}
	if _, err = older.DB.ExecContext(ctx, "DROP TABLE cairn_preferences"); err != nil {
		t.Fatal(err)
	}
	if d, readErr := older.Defaults(ctx, "profile"); readErr != nil || d.Revision != 0 {
		t.Fatal(readErr)
	}
}

func checkDefaultsIsolation(t *testing.T, db *repository.Notes, profile string, rules service.Preferences) {
	t.Helper()
	ctx := t.Context()
	other, err := db.Defaults(ctx, uuid.NewString())
	if err != nil || other.Revision != 0 || len(other.Items) != 0 {
		t.Fatal("profile leak", err)
	}
	project, err := db.Preferences(ctx, profile)
	if err != nil || !reflect.DeepEqual(project, rules) {
		t.Fatal("overwrote project rules", err)
	}
}
