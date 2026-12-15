package repository_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/service"
)

func TestHandoff(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkHandoff(t, driver)
		})
	}
}

func checkHandoff(t *testing.T, driver string) {
	t.Helper()
	db := open(t, driver)
	ctx, key := t.Context(), uuid.NewString()
	text := "Next step"
	first, err := service.ReplaceHandoff(ctx, db, key, 0, &text)
	if err != nil || first.Revision != 1 {
		t.Fatal(first, err)
	}
	if err = db.SaveHandoff(ctx, key, first); err == nil {
		t.Fatal("two creates succeeded")
	}
	next, err := service.ReplaceHandoff(ctx, db, key, 1, nil)
	if err != nil || next.Revision != 2 || next.Text != "" {
		t.Fatal(next, err)
	}
	if err = db.SaveHandoff(ctx, key, service.Handoff{Revision: 2, Text: "stale"}); err == nil {
		t.Fatal("concurrent update succeeded")
	}
	if other, err := db.Handoff(ctx, uuid.NewString()); err != nil || other.Revision != 0 {
		t.Fatal(other, err)
	}
	if _, err = service.ReplaceHandoff(ctx, db, key, 0, &text); err == nil {
		t.Fatal("stale session recreated cleared handoff")
	}
}
