package repository_test

import (
	"testing"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRevisions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkRevisions(t, open(t, driver))
		})
	}
}

func checkRevisions(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	n, err := service.NewMemories(db).Add(ctx, models.Scope{}, "First")
	if err != nil {
		t.Fatal(err)
	}
	next := n
	next.Revision, next.Content = 5, "Source update"
	if err = db.Save(ctx, []service.Change{{Memory: next, Expected: 1}, {Memory: n}}); err == nil {
		t.Fatal("accepted stale batch")
	}
	root := t.TempDir()
	if err = db.ConfirmPortable(ctx, root, n); err != nil {
		t.Fatal(err)
	}
	h := sourceHistory(t, db, n.ID)
	c, err := service.CompareMemory(next, n, h.Agreement, "")
	if err != nil || c.Change == nil {
		t.Fatal("expected source update", err)
	}
	if err = db.CommitComparison(ctx, h, c); err != nil {
		t.Fatal("rollback left stale history", err)
	}
	after := sourceHistory(t, db, n.ID)
	baseline, err := db.Baseline(ctx, root, n.ID)
	if err != nil || after.Version != h.Version+1 || after.Agreement.Accepted != c.Next.Accepted ||
		baseline != c.Next.Accepted {
		t.Fatal("source agreement and portable baseline did not advance together", err)
	}
	rows, err := db.Revisions(ctx, "", next)
	if err != nil || len(rows) != 2 || rows[0].Version != 5 || rows[1].Version != 1 ||
		rows[0].Reason != "Sync" || rows[0].Origin != next.Source.Tool {
		t.Fatal(rows, err)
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
