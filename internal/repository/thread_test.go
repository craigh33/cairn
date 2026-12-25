package repository_test

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestThread(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkThread(t, open(t, driver))
		})
	}
}

func TestThreadCheckout(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			db := open(t, driver)
			ctx := t.Context()
			thread, err := service.ParseTranscript(
				[]byte("Title: Migration\n1 user: When?"),
				uuid.NewString(),
				"codex",
				"first",
			)
			if err != nil {
				t.Fatal(err)
			}
			db.ThreadCheckout = "first"
			if err = db.SaveThread(ctx, thread, 0); err != nil {
				t.Fatal(err)
			}
			db.ThreadCheckout = "other"
			hidden, err := db.Thread(ctx, thread.Project, thread.ID)
			if !errors.Is(err, repository.ErrThreadOutsideCheckout) || !errors.Is(err, repository.ErrThreadNotFound) ||
				err.Error() != repository.ErrThreadNotFound.Error() || hidden.Title != "" || len(hidden.Turns) != 0 {
				t.Fatal("other checkout read discussion", err)
			}
			if err = db.DeleteThread(ctx, thread.Project, thread.ID, thread.Revision); err == nil {
				t.Fatal("other checkout deleted discussion")
			}
			db.ThreadCheckout = "first"
			if _, err = db.Thread(ctx, thread.Project, thread.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkThread(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	thread := models.Thread{
		ID:       uuid.NewString(),
		Project:  uuid.NewString(),
		Revision: 3,
		Title:    "First steps",
		Turns: []models.Turn{
			{
				ID:       uuid.NewString(),
				Speaker:  "agent",
				Origin:   "codex",
				Position: 1,
				Text:     "Draft\n```go\nx := 1\n```\n",
			},
		},
	}
	if err := db.SaveThread(ctx, thread, 0); err != nil {
		t.Fatal(err)
	}
	db.DB.SetMaxIdleConns(0)
	got, err := db.Thread(ctx, thread.Project, thread.ID)
	if err != nil || !reflect.DeepEqual(got, thread) {
		t.Fatal("restore changed the discussion", err)
	}
	if _, err = db.Thread(ctx, uuid.NewString(), thread.ID); !errors.Is(err, repository.ErrThreadNotFound) {
		t.Fatal("read another project's discussion")
	}
	bad := got
	bad.Turns = slices.Clone(got.Turns)
	bad.Turns[0].Text = "Correction"
	bad.Revision++
	if db.SaveThread(ctx, bad, got.Revision) == nil {
		t.Fatal("changed existing message")
	}
	bad.Turns[0].Text = got.Turns[0].Text
	bad.Turns = append(
		bad.Turns,
		models.Turn{ID: uuid.NewString(), Position: 2, Speaker: "user", Origin: "manual", Text: "New message"},
	)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err = db.SaveThread(cancelled, bad, got.Revision); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancelled write", err)
	}
	bad.Turns = append(bad.Turns, models.Turn{})
	if db.SaveThread(ctx, bad, got.Revision) == nil {
		t.Fatal("accepted an invalid batch")
	}
	got, err = db.Thread(ctx, thread.Project, thread.ID)
	if err != nil || !reflect.DeepEqual(got, thread) {
		t.Fatal("partially applied a failed write", err)
	}
}

func TestThreads(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkThreads(t, open(t, driver))
		})
	}
}

func checkThreads(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	thread := models.Thread{
		ID:       uuid.NewString(),
		Project:  uuid.NewString(),
		Title:    "Plans",
		Revision: 1,
		Turns: []models.Turn{
			{
				ID:       uuid.NewString(),
				Position: 1,
				Speaker:  "user",
				Origin:   "manual",
				Text:     "Private question",
				Open:     true,
			},
		},
	}
	if err := db.SaveThread(ctx, thread, 0); err != nil {
		t.Fatal(err)
	}
	want := []models.ThreadSummary{{ID: thread.ID, Title: thread.Title, Revision: 1, Count: 1}}
	for _, query := range []string{"", "PLANS", "Question"} {
		if got, err := db.Threads(ctx, thread.Project, query); err != nil || !slices.Equal(got, want) {
			t.Fatal("search missed this discussion", err)
		}
	}
	if got, err := db.Threads(ctx, uuid.NewString(), ""); err != nil || len(got) != 0 {
		t.Fatal("search crossed projects", err)
	}
	if notes, err := db.List(ctx, models.Scope{Project: thread.Project}); err != nil || len(notes) != 0 {
		t.Fatal("discussion became an ordinary note", err)
	}
	if h, err := db.Handoff(ctx, thread.Project); err != nil || h.Revision != 0 {
		t.Fatal("discussion became a handoff", err)
	}
	thread.Title, thread.Revision = "Review", 2
	turn := &thread.Turns[0]
	turn.Text, turn.Open, turn.Redacted = models.RedactedTurn, false, true
	if err := db.SaveThread(ctx, thread, 1); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"question", "plans", "redacted"} {
		if got, err := db.Threads(ctx, thread.Project, query); err != nil || len(got) > 0 {
			t.Fatal("found erased or redacted content", err)
		}
	}
	var payload string
	const read = "SELECT payload FROM cairn_threads WHERE project=$1 AND id=$2"
	if err := db.DB.QueryRowContext(ctx, read, thread.Project, thread.ID).Scan(&payload); err != nil ||
		strings.Contains(payload, "Private question") || strings.Contains(payload, "Plans") {
		t.Fatal("retained an old title or redacted message", err)
	}
}

func TestSaveThread(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			var writers [2]*repository.Notes
			path := filepath.Join(t.TempDir(), "threads.sqlite")
			for i := range writers {
				if driver == "postgres" {
					writers[i] = open(t, driver)
					continue
				}
				db, err := sqlite.Open(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = db.DB.Close() })
				writers[i] = db
			}
			checkSaveThread(t, writers)
		})
	}
}

func checkSaveThread(t *testing.T, writers [2]*repository.Notes) {
	t.Helper()
	ctx := t.Context()
	thread := models.Thread{
		ID:       uuid.NewString(),
		Project:  uuid.NewString(),
		Title:    "Review",
		Revision: 1,
		Turns: []models.Turn{
			{ID: uuid.NewString(), Position: 1, Speaker: "user", Origin: "manual", Text: "Which one?"},
		},
	}
	if err := writers[0].SaveThread(ctx, thread, 0); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	replies := []models.Turn{
		{ID: uuid.NewString(), ParentID: thread.Turns[0].ID, Speaker: "agent", Origin: "codex", Text: "First"},
		{
			ID:       uuid.NewString(),
			ParentID: thread.Turns[0].ID,
			Speaker:  "agent",
			Origin:   "claude",
			Text:     "Second",
		},
	}
	for i, db := range writers {
		change, err := service.AppendTurns(thread, replies[i:i+1])
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			<-start
			results <- db.SaveThread(ctx, change, thread.Revision)
		}()
	}
	close(start)
	left, right := <-results, <-results
	if (left == nil) == (right == nil) {
		t.Fatal("expected one winning writer", left, right)
	}
	current, err := writers[0].Thread(ctx, thread.Project, thread.ID)
	if err != nil || current.Revision != 2 || len(current.Turns) != 2 {
		t.Fatal("unexpected winning revision", err)
	}
	if current.Turns[1].ID == replies[1].ID {
		slices.Reverse(replies)
	}
	reviewed, err := service.AppendTurns(current, replies)
	if err != nil || len(reviewed.Turns) != 3 || reviewed.Turns[2].ParentID != thread.Turns[0].ID {
		t.Fatal("lost a divergent reply", err)
	}
	if err = writers[1].SaveThread(ctx, reviewed, current.Revision); err != nil {
		t.Fatal(err)
	}
	got, err := writers[0].Thread(ctx, thread.Project, thread.ID)
	if err != nil || !reflect.DeepEqual(got, reviewed) {
		t.Fatal("missing reviewed reply", err)
	}
}

func TestDeleteThread(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			db := open(t, driver)
			t.Run("normal", func(t *testing.T) { checkDeleteThread(t, db, 2, 3) })
			t.Run("maximum", func(t *testing.T) { checkDeleteThread(t, db, math.MaxInt64, math.MaxInt64) })
		})
	}
}

func checkDeleteThread(t *testing.T, db *repository.Notes, before, after int64) {
	t.Helper()
	ctx := t.Context()
	thread := models.Thread{
		ID:       uuid.NewString(),
		Project:  uuid.NewString(),
		Title:    "Plans",
		Revision: before,
		Turns: []models.Turn{
			{ID: uuid.NewString(), Position: 1, Speaker: "user", Origin: "manual", Text: "Private message"},
		},
	}
	if err := db.SaveThread(ctx, thread, 0); err != nil {
		t.Fatal(err)
	}
	if db.DeleteThread(ctx, thread.Project, thread.ID, before-1) == nil ||
		db.DeleteThread(ctx, uuid.NewString(), thread.ID, before) == nil {
		t.Fatal("deleted a different revision or project")
	}
	if err := db.DeleteThread(ctx, thread.Project, thread.ID, before); err != nil {
		t.Fatal(err)
	}
	if db.DeleteThread(ctx, thread.Project, thread.ID, before) == nil {
		t.Fatal("deleted the same discussion twice")
	}
	stale := thread
	stale.Revision = after
	if !errors.Is(db.SaveThread(ctx, stale, before), repository.ErrThreadDeleted) ||
		db.SaveThread(ctx, thread, 0) == nil {
		t.Fatal("resurrected deleted discussion")
	}
	if _, err := db.Thread(ctx, thread.Project, thread.ID); !errors.Is(err, repository.ErrThreadNotFound) ||
		!errors.Is(err, repository.ErrThreadDeleted) {
		t.Fatal("opened a deleted discussion")
	}
	if got, err := db.Threads(ctx, thread.Project, ""); err != nil || len(got) != 0 {
		t.Fatal("found a deleted discussion", err)
	}
	var revision int64
	var payload string
	const query = "SELECT revision,payload FROM cairn_threads WHERE project=$1 AND id=$2"
	if err := db.DB.QueryRowContext(ctx, query, thread.Project, thread.ID).
		Scan(&revision, &payload); err != nil ||
		revision != after ||
		payload != "" {
		t.Fatal("unexpected deletion marker", err)
	}
}
