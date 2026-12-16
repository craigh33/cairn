package repository_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPreferenceDiscoveryBound(t *testing.T) {
	t.Parallel()
	db := open(t, "sqlite")
	ctx := t.Context()
	scope := models.Scope{Project: uuid.NewString()}
	n, err := service.NewMemories(db).Add(ctx, scope, strings.Repeat("a", 8193))
	if err != nil {
		t.Fatal(err)
	}
	if found, partial, readErr := db.PreferenceNotes(
		ctx,
		scope.Project,
	); readErr != nil || !partial ||
		len(found) != 0 {
		t.Fatal("oversized discovery", readErr)
	}
	var changes []service.Change
	n.Content = "Always run tests"
	for i := range 129 {
		n.ID = "0-" + strconv.Itoa(i)
		changes = append(changes, service.Change{Memory: n})
	}
	if err = db.Save(ctx, changes); err != nil {
		t.Fatal(err)
	}
	found, partial, err := db.PreferenceNotes(ctx, scope.Project)
	if err != nil || !partial || len(found) != 128 {
		t.Fatal("unbounded discovery", err, len(found))
	}
}

func TestPreferenceDiscoveryReview(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkPreferenceDiscoveryReview(t, driver)
		})
	}
}

func checkPreferenceDiscoveryReview(t *testing.T, driver string) {
	t.Helper()
	db := open(t, driver)
	ctx, key := t.Context(), uuid.NewString()
	const text = "Always use small commits"
	var p service.Preferences
	if _, err := p.Suggest("claude", text); err != nil {
		t.Fatal(err)
	}
	if err := db.SavePreferences(ctx, key, p); err != nil {
		t.Fatal(err)
	}
	wording := strings.ToUpper(text)
	reviewed := func(binding string) bool {
		seen, err := db.ReviewedWording(ctx, binding, []string{"another", wording})
		if err != nil || seen["another"] {
			t.Fatal("error checking reviewed wording", err)
		}
		return seen[wording]
	}
	id := p.Items[0].ID
	next := p
	if err := next.Review(id, "remove", ""); err != nil {
		t.Fatal(err)
	}
	p.Items[0].Memory = &service.PreferenceMemory{ID: "unknown", Revision: 1}
	if db.SavePreferenceEdit(ctx, key, p, next, id) == nil || reviewed(key) {
		t.Fatal("remembered wording with a different source at the same revision")
	}
	p.Items[0].Memory = nil
	err := db.SavePreferenceEdit(ctx, key, p, next, id)
	if err != nil || !reviewed(key) || reviewed(uuid.NewString()) {
		t.Fatal("review marker missing or crossed bindings", err)
	}
}
