package repository_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRevisions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			n, err := service.NewMemories(db).Add(ctx, models.Scope{}, "First")
			if err != nil {
				t.Fatal(err)
			}
			next := n
			next.Revision, next.Content = 5, "Source update"
			if err = db.Save(ctx, []service.Change{{Memory: next, Expected: 1}, {Memory: n}}); err == nil {
				t.Fatal("accepted stale batch")
			}
			if err = db.SaveSynced(ctx, t.TempDir(), service.Change{Memory: next, Expected: 1}); err != nil {
				t.Fatal("rollback left stale history", err)
			}
			rows, err := db.Revisions(ctx, "", next)
			if err != nil || len(rows) != 2 || rows[0].Version != 5 || rows[1].Version != 1 ||
				rows[0].Reason != "Sync" {
				t.Fatal(rows, err)
			}
		})
	}
}

func TestClearRevisions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			svc := service.NewMemories(db)
			n, err := svc.Add(ctx, models.Scope{}, "Former")
			if err != nil {
				t.Fatal(err)
			}
			next, err := svc.Update(ctx, n.ID, 1, "Keep")
			if err != nil {
				t.Fatal(err)
			}
			rows, err := db.Revisions(ctx, "", next)
			if err != nil {
				t.Fatal(err)
			}
			if err = db.ClearRevisions(ctx, "", rows); err != nil {
				t.Fatal(err)
			}
			if err = db.RestoreRevision(ctx, next, rows[1]); err == nil {
				t.Fatal("restored cleared text")
			}
		})
	}
}

func TestRestoreRevision(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			svc := service.NewMemories(db)
			n, err := svc.Add(ctx, models.Scope{}, "Earlier")
			if err != nil {
				t.Fatal(err)
			}
			n, err = svc.Update(ctx, n.ID, 1, "Current")
			if err != nil {
				t.Fatal(err)
			}
			h, err := db.Revisions(ctx, "", n)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 2)
			go func() { done <- db.RestoreRevision(ctx, n, h[1]) }()
			go func() { _, e := svc.Update(ctx, n.ID, 2, "Racing edit"); done <- e }()
			first, second := <-done, <-done
			if (first == nil) == (second == nil) {
				t.Fatal("expected one writer", first, second)
			}
			h, err = db.Revisions(ctx, "", n)
			if err != nil || len(h) != 3 || h[0].Version != 3 {
				t.Fatal(h, err)
			}
		})
	}
}
