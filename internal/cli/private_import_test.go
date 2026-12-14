package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/postgres"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPrivateNoteReview(t *testing.T) {
	t.Parallel()
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "notes.sqlite")
		checkNoteReview(t, func() (*repository.Notes, error) { return sqlite.Open(t.Context(), path) })
	})
	t.Run("postgres", func(t *testing.T) {
		t.Parallel()
		dsn := os.Getenv("CAIRN_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("requires a disposable PostgreSQL database")
		}
		checkNoteReview(t, func() (*repository.Notes, error) { return postgres.Open(t.Context(), dsn) })
	})
}

func checkNoteReview(t *testing.T, open func() (*repository.Notes, error)) {
	t.Helper()
	ctx := t.Context()
	w := cli.Workspace{Project: uuid.NewString(), Tool: "claude", Root: t.TempDir()}
	dir := t.TempDir()
	write(t, dir, "MEMORY.md", "[topic](topic.md)")
	write(t, dir, "topic.md", "Private example")
	write(t, dir, "unselected.md", "Skipped note")
	scan := func() []models.Artifact {
		t.Helper()
		items, _, err := claude.New(dir).Topics(ctx, w.Project)
		if err != nil || len(items) != 2 {
			t.Fatal("topic scan", err)
		}
		return items
	}
	items := scan()
	id := items[0].ID
	db, err := open()
	if err != nil {
		t.Fatal(err)
	}
	review, err := w.PrepareNotes(ctx, db, items, []string{id})
	if err != nil || len(review.Notes) != 1 || review.Unchanged != 0 {
		t.Fatal("private preview", err)
	}
	if _, err = db.Get(ctx, id); err == nil {
		t.Fatal("preview persisted a note")
	}
	items[0].Files[0].Data[0] = '!'
	items[0].Extensions["native.path"] = "modified"
	review.Notes[0].Extensions["native.path"] = "modified"
	if err = review.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = db.DB.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	svc := service.NewMemories(db)
	verifyPrivateNote(t, svc, items[0])
	review, err = w.PrepareNotes(ctx, db, scan(), []string{id})
	if err != nil || len(review.Notes) != 0 || review.Unchanged != 1 {
		t.Fatal("repeat import", err)
	}
	if err = review.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, id, 1, "private edit"); err != nil {
		t.Fatal(err)
	}
	if _, err = w.PrepareNotes(ctx, db, scan(), []string{id}); err == nil {
		t.Fatal("would overwrite local edits")
	}
	if files, readErr := os.ReadDir(w.Root); readErr != nil || len(files) != 0 {
		t.Fatal("touched portable library")
	}
	if err = db.Delete(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
}

func TestPrivateImportRollback(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "notes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	w := cli.Workspace{Project: "demo", Tool: "claude"}
	dir := t.TempDir()
	write(t, dir, "first.md", "First")
	write(t, dir, "last.md", "Last")
	items, _, err := claude.New(dir).Topics(ctx, w.Project)
	if err != nil || len(items) != 2 {
		t.Fatal("scan", err)
	}
	review, err := w.PrepareNotes(ctx, db, items, []string{items[0].ID, items[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	// An unexpected ID outside the reviewed scope should fail the insert,
	// without consulting or exposing the contents of another project.
	collision := review.Notes[1]
	collision.Scope.Project = "other"
	collision.Path = "projects/other/notes/last.md"
	if err = db.Save(ctx, []service.Change{{Memory: collision}}); err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(ctx, db); err == nil {
		t.Fatal("ignored collision")
	}
	if _, err = db.Get(ctx, items[0].ID); err == nil {
		t.Fatal("partially committed")
	}
}

func verifyPrivateNote(t *testing.T, svc service.Memories, source models.Artifact) {
	t.Helper()
	notes, err := svc.Search(t.Context(), source.Scope, "")
	if err != nil || len(notes) != 1 {
		t.Fatal("unexpected saved note count", err)
	}
	note := notes[0]
	if note.ID != source.ID || note.Source != source.Source || note.Revision != 1 || note.Kind != models.Note ||
		note.Activation != "" {
		t.Fatal("note identity, scope or activation changed")
	}
	if note.Content != "Private example" || note.Extensions["native.path"] != "memory/topic.md" ||
		note.Extensions["claude.index"] != "linked" {
		t.Fatal("note content or metadata changed")
	}
}
