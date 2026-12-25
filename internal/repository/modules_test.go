package repository_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestSaveModules(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			db := open(t, driver)
			ctx := t.Context()
			key := uuid.NewString()
			first := repository.ModuleRecord{Binding: "team", Module: "first", Snapshot: "one"}
			second := repository.ModuleRecord{Binding: "team", Module: "second", Snapshot: "two"}
			if err := db.SaveModules(ctx, key, []repository.ModuleRecord{first, second}); err != nil {
				t.Fatal(err)
			}
			first.Snapshot, first.Version = "replacement", 1
			if err := db.SaveModules(ctx, key, []repository.ModuleRecord{first, second}); err == nil {
				t.Fatal("accepted stale write")
			}
			stored, err := db.Modules(ctx, key)
			if err != nil || len(stored) != 2 || stored[0].Snapshot != "one" || stored[0].Version != 1 {
				t.Fatal(stored, err)
			}
			other, err := db.Modules(ctx, uuid.NewString())
			if err != nil || len(other) != 0 {
				t.Fatal("library isolation", err)
			}
		})
	}
}

func TestSaveModulesRollback(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			note, err := service.NewMemories(db).Add(ctx, models.Scope{}, "Original")
			if err != nil {
				t.Fatal(err)
			}
			var state service.ModuleState
			state.Current.Entries = map[string]service.ModuleEntry{note.ID: {Entry: note.Entry, Content: note.Content}}
			raw, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			key := uuid.NewString()
			batch := []repository.ModuleRecord{{Binding: "team", Module: "rules", Snapshot: string(raw), Stream: key}}
			if err = db.SaveModules(ctx, key, batch); err != nil {
				t.Fatal(err)
			}
			batch[0].Version, batch[0].Snapshot = 1, strings.Replace(string(raw), "Original", "Updated", 1)
			if err = db.SaveModules(ctx, key, batch); err != nil {
				t.Fatal(err)
			}
			batch[0].Version, batch[0].Snapshot, batch[0].Rollback = 2, string(raw), true
			if err = db.SaveModules(ctx, key, batch); err != nil {
				t.Fatal(err)
			}
			rows, err := db.Revisions(ctx, key, note)
			if err != nil || len(rows) != 1 || rows[0].Recorded == "" || rows[0].Note.Content != note.Content {
				t.Fatal(rows, err)
			}
		})
	}
}
