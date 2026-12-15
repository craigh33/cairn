package repository_test

import (
	"testing"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestAgreementTransaction(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkAgreementTransaction(t, open(t, driver))
		})
	}
}
func checkAgreementTransaction(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx, root := t.Context(), t.TempDir()
	svc := service.NewMemories(db)
	n, err := svc.Add(ctx, models.Scope{}, "initial")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmPortable(ctx, root, n); err != nil {
		t.Fatal(err)
	}
	h := sourceHistory(t, db, n.ID)
	src := n
	src.Revision++
	src.Content = "changed"
	c, err := service.CompareMemory(src, n, h.Agreement, "")
	if err != nil || c.Change == nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, n.ID, n.Revision, "concurrent"); err != nil {
		t.Fatal(err)
	}
	if db.CommitComparison(ctx, h, c) == nil {
		t.Fatal("lost concurrent edit")
	}
	if after := sourceHistory(
		t,
		db,
		n.ID,
	); after.Version != h.Version ||
		after.Agreement.Accepted != h.Agreement.Accepted {
		t.Fatal("baseline advanced after rollback")
	}
	if err = db.Delete(ctx, n.ID, 2); err != nil {
		t.Fatal(err)
	}
	if db.CommitComparison(ctx, h, c) == nil {
		t.Fatal("stale history accepted")
	}
	deleted := sourceHistory(t, db, n.ID)
	if deleted.Agreement.Deleted != 2 || deleted.Agreement.Base.Content != "" {
		t.Fatal("retained deleted text or lost revision")
	}
}

func sourceHistory(t *testing.T, db *repository.Notes, id string) repository.History {
	t.Helper()
	list, err := db.Histories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range list {
		if h.ID == id {
			return h
		}
	}
	t.Fatal("missing history")
	return repository.History{}
}
