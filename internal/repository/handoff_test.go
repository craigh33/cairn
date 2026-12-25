package repository_test

import (
	"context"
	"strings"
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

func TestSaveHandoff(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkSaveHandoff(t, driver)
		})
	}
}

func checkSaveHandoff(t *testing.T, driver string) {
	t.Helper()
	ctx := t.Context()
	db := open(t, driver)
	key := service.BranchHandoffPrefix + uuid.NewString()
	state := service.HandoffState{
		Base:   strings.Repeat("a", 40),
		Branch: strings.Repeat("d", 64),
		Tree:   strings.Repeat("b", 64),
	}
	text := "Initial"
	first, err := state.Replace(ctx, db, key, 0, &text)
	if err != nil || first.Revision != 1 {
		t.Fatal(first, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = db.SaveHandoff(canceled, key, service.Handoff{Revision: 2}); err == nil {
		t.Fatal("cleared on cancellation")
	}
	changed := state
	changed.Tree = strings.Repeat("e", 64)
	results := make(chan error, 2)
	for _, evidence := range []service.HandoffState{state, changed} {
		go func() {
			results <- db.SaveHandoff(ctx, key, service.Handoff{Revision: 2, Text: evidence.Tree[:3], HandoffState: evidence})
		}()
	}
	left, right := <-results, <-results
	if (left == nil) == (right == nil) {
		t.Fatal("expected exactly one successful writer", left, right)
	}
	winner, err := db.Handoff(ctx, key)
	if err != nil || winner.Revision != 2 || winner.Branch != state.Branch ||
		winner.Tree == "" || winner.Text != winner.Tree[:3] {
		t.Fatal("torn update", winner, err)
	}
	next, err := state.Replace(ctx, db, key, 2, nil)
	if err != nil || next != (service.Handoff{Revision: 3}) {
		t.Fatal(next, err)
	}
	if got, readErr := db.Handoff(ctx, key); readErr != nil || got != next {
		t.Fatal(got, readErr)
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
