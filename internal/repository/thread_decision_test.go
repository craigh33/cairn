package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestSaveThreadDecision(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			db := open(t, driver)
			ctx := t.Context()
			thread, err := service.ParseTranscript(
				[]byte("Title: Trial\n1 agent: Keep old reads"),
				uuid.NewString(),
				"claude",
				"first",
			)
			if err != nil {
				t.Fatal(err)
			}
			if err = db.SaveThread(ctx, thread, 0); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			note := models.Memory{
				Entry: models.Entry{
					ID:    id,
					Kind:  models.Note,
					Scope: models.Scope{Project: thread.Project},
					Source: models.Origin{
						Tool:   "cairn",
						Format: "markdown",
					},
					Path:     "projects/" + thread.Project + "/notes/" + id + ".md",
					Revision: 1,
					Updated:  time.Now().UTC(),
				},
				Content: "different text",
			}
			if db.SaveThreadDecision(ctx, thread, 1, note) == nil {
				t.Fatal("changed wording accepted")
			}
			note.Content = thread.Turns[0].Text
			db.BeforeWrite = func(_ context.Context, _ ...string) (repository.WriteGuard, error) {
				return repository.WriteGuard{}, db.DeleteThread(ctx, thread.Project, thread.ID, thread.Revision)
			}
			if db.SaveThreadDecision(ctx, thread, 1, note) == nil {
				t.Fatal("deleted source promoted")
			}
			if _, err = db.Get(ctx, id); err == nil {
				t.Fatal("decision survived invalidation")
			}
		})
	}
}

func TestCheckThreadDecision(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			thread, err := service.ParseTranscript(
				[]byte("Title: Trial\n1 agent: Keep old reads"),
				uuid.NewString(),
				"claude",
				"first",
			)
			if err != nil {
				t.Fatal(err)
			}
			if err = db.SaveThread(ctx, thread, 0); err != nil {
				t.Fatal(err)
			}
			note, err := service.NewMemories(db).Add(ctx, models.Scope{Project: thread.Project}, thread.Turns[0].Text)
			if err != nil {
				t.Fatal(err)
			}
			if err = db.Delete(ctx, note.ID, note.Revision); err != nil {
				t.Fatal(err)
			}
			if db.CheckThreadDecision(ctx, note.ID) == nil || db.SaveThreadDecision(ctx, thread, 1, note) == nil {
				t.Fatal("accepted a deleted decision")
			}
			if _, err = db.Get(ctx, note.ID); err == nil {
				t.Fatal("deleted decision survived rollback")
			}
		})
	}
}
