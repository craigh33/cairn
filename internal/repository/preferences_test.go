package repository_test

import (
	"testing"

	"github.com/google/uuid"
)

func TestPreferenceRevisions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkPreferenceRevisions(t, driver)
		})
	}
}

func checkPreferenceRevisions(t *testing.T, driver string) {
	t.Helper()
	db := open(t, driver)
	ctx, key := t.Context(), uuid.NewString()
	p, err := db.Preferences(ctx, key)
	if err != nil || p.Revision != 0 {
		t.Fatal(err, p)
	}
	if _, err = p.Suggest("claude", "always test"); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"suggest", "approve", "remove"} {
		if action != "suggest" {
			if err = p.Review(p.Items[0].ID, action, "codex"); err != nil {
				t.Fatal(err)
			}
		}
		if err = db.SavePreferences(ctx, key, p); err != nil {
			t.Fatal(err)
		}
		if err = db.SavePreferences(ctx, key, p); err == nil {
			t.Fatal("stale write", action)
		}
		current, readErr := db.Preferences(ctx, key)
		if readErr != nil || current.Revision != p.Revision || current.Context("codex") != p.Context("codex") {
			t.Fatal(readErr, current)
		}
		other, readErr := db.Preferences(ctx, uuid.NewString())
		if readErr != nil || other.Revision != 0 {
			t.Fatal("binding leak", readErr)
		}
	}
}
