package cli_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRememberDecisionRetirement(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		t.Chdir(home)
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		execute(t, testStore, 0, "skill", "enable", "codex", "--write", "--apply")
		const text = "Use additive migrations"
		execute(t, testStore, 0, "skill", "remember", "codex", text)
		id := models.StableID("command", models.Scope{}, strings.ToLower(text))
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		db, err := testStore(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.Close()
		n, err := db.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := service.Fingerprint(n)
		if err != nil {
			t.Fatal(err)
		}
		h, err := db.SourceHistories(ctx, repository.ReviewedFilePrefix+"command", id)
		if err != nil || len(h) != 1 || h[0].Agreement.Accepted != hash {
			t.Error("command did not record the memory fingerprint", err)
		}
		approvedSource(t, "memory", "retire", id)
		execute(t, testStore, 0, "skill", "remember", "codex", text)
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, text) {
			t.Fatal("retired command still available offline")
		}
		execute(t, testStore, 1, "memory", "show", id)
	})
}

func TestSkillRecall(t *testing.T) {
	switchHome(t)
	deleted := strings.Fields(runProject(t, 0, "memory", "add", "Old decision"))[0]
	edited := strings.Fields(runProject(t, 0, "memory", "add", "Old draft"))[0]
	runProject(t, 0, "memory", "add", "Unchanged note")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "skill", "enable", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")

	// A second machine changes the store without touching this profile.
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = db.Delete(t.Context(), deleted, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = service.NewMemories(db).Update(t.Context(), edited, 1, "New draft"); err != nil {
		t.Fatal(err)
	}
	before := startWithStore(t, "codex", unavailable)
	if !strings.Contains(before, "Old decision") || !strings.Contains(before, "Old draft") {
		t.Fatal("missing approved copies before reconnecting", before)
	}
	if got := runProject(t, 0, "skill", "recall", "codex", "Old"); strings.TrimSpace(got) != "[]" {
		t.Fatal("recalled a stale note", got)
	}
	after := startWithStore(t, "codex", unavailable)
	if strings.Contains(after, "Old decision") || strings.Contains(after, "draft") ||
		!strings.Contains(after, "Unchanged note") {
		t.Fatal("unexpected offline delivery after recall", after)
	}
}
