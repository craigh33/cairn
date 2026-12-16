package repository_test

import (
	"reflect"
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
	for _, action := range []string{"suggest", "approve", "correct", "replace", "remove"} {
		switch action {
		case "suggest":
			_, err = p.Suggest("claude", "always test")
		case "correct":
			_, err = p.Suggest("codex", "always run unit tests")
		case "replace":
			err = p.Review(p.Items[0].ID, action, p.Items[1].ID)
		default:
			err = p.Review(p.Items[0].ID, action, "codex")
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = db.SavePreferences(ctx, key, p); err != nil {
			t.Fatal(err)
		}
		if err = db.SavePreferences(ctx, key, p); err == nil {
			t.Fatal("stale write", action)
		}
		current, readErr := db.Preferences(ctx, key)
		if readErr != nil || !reflect.DeepEqual(current, p) {
			t.Fatal(readErr, current)
		}
		other, readErr := db.Preferences(ctx, uuid.NewString())
		if readErr != nil || other.Revision != 0 {
			t.Fatal("binding leak", readErr)
		}
	}
}
