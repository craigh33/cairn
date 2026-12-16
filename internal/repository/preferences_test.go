package repository_test

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestMemorySuggestionCommit(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkMemorySuggestionCommit(t, driver)
		})
	}
}

func checkMemorySuggestionCommit(t *testing.T, driver string) {
	t.Helper()
	db := open(t, driver)
	scope := models.Scope{Project: uuid.NewString()}
	ctx, binding := t.Context(), uuid.NewString()
	note, err := service.NewMemories(db).Add(ctx, scope, "Prefer small changes")
	if err != nil {
		t.Fatal(err)
	}
	var p service.Preferences
	if added, err := p.SuggestMemory(scope.Project, note); err != nil || !added {
		t.Fatal(err)
	}
	different := note
	different.Content = "Always format Go files"
	if err = db.SaveMemorySuggestion(ctx, binding, p, different); err == nil {
		t.Fatal("accepted different content with the same revision")
	}
	if err = db.SaveMemorySuggestion(ctx, binding, p, note); err != nil {
		t.Fatal(err)
	}
	if err = db.SaveMemorySuggestion(ctx, binding, p, note); err == nil {
		t.Fatal("stale approval")
	}
	saved, err := db.Preferences(ctx, binding)
	if err != nil || !reflect.DeepEqual(saved, p) {
		t.Fatal("lost source provenance", err)
	}
}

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
