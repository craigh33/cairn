package repository_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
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
