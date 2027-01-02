package tui_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func threadSession(t *testing.T) (session, *repository.Notes, models.Thread) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	project, err := cli.PrepareProjectBinding(t.Context(), "bind", "garden")
	if err != nil {
		t.Fatal(err)
	}
	if err = project.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.DB.Close() })
	parent := uuid.NewString()
	thread := models.Thread{
		ID: uuid.NewString(), Project: project.Project, Title: "Migration options", Revision: 1,
		Turns: []models.Turn{
			{ID: parent, Position: 1, Speaker: "user", Origin: "codex", Text: "How do we migrate?", Open: true},
			{
				ID:             uuid.NewString(),
				Position:       2,
				ParentID:       parent,
				Speaker:        "agent",
				Origin:         "codex",
				SourceID:       "pilot",
				SourcePosition: 4,
				Text:           "Use a transaction.\n```sql\n    BEGIN;\n\tSELECT 123;\n    COMMIT;\n```",
			},
			{
				ID:       uuid.NewString(),
				Position: 3,
				ParentID: parent,
				Speaker:  "agent",
				Origin:   "claude",
				Text:     "Keep the old index.",
			},
		},
	}
	if err = db.SaveThread(t.Context(), thread, 0); err != nil {
		t.Fatal(err)
	}
	other := thread
	other.Project, other.Title = "other", "Hidden discussion"
	if err = db.SaveThread(t.Context(), other, 0); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	if strings.Contains(s.model.View().Content, thread.Title) {
		t.Fatal("discussion on overview")
	}
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Discussions")
	s.complete(s.press(tea.KeyEnter))
	s.show("› Migration options")
	if strings.Contains(s.model.View().Content, other.Title) {
		t.Fatal("cross-project discussion")
	}
	return s, db, thread
}

func TestOpenThreads(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("open Cairn inside a Git repository")
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.press(tea.KeyEnter))
	s.show("No discussions in this project")
	s.press(tea.KeyEnter)
	s.show("› Paste transcript")
	s.press(tea.KeyEnter)
	s.show("cairn thread import --source")
	s.press('?')
	s.model.Update(tea.PasteMsg{Content: "1 user: Do not import this"})
	s.show("Keyboard shortcuts")
	s.press(tea.KeyEsc)
	s.show("Paste a numbered transcript")
	s.press(tea.KeyEsc)
	s.show("Visible user and agent messages")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Discussions")
}

func TestOpenThread(t *testing.T) {
	s, _, thread := threadSession(t)
	s.show(thread.Project)
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "transaction"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Search · transaction")
	s.complete(s.press(tea.KeyEnter))
	s.show(thread.Project)
	s.show("#1 user · Codex · Open")
	s.show("› [ ] #2 agent · Codex ↳ #1")
	s.show("#3 agent · Claude Code ↳ #1")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("› [ ] #2 agent · Codex ↳ #1")
	s.show("Use a transaction.")
	s.show("2 of 3")
	s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	s.press(tea.KeyEnter)
	s.show("Reply to #1")
	s.show("Source · pilot · turn 4")
	for _, width := range []int{36, 120} {
		s.model.Update(tea.WindowSizeMsg{Width: width, Height: 23})
		s.show("```sql\n      BEGIN;\n      SELECT 123;\n      COMMIT;\n  ```")
		for line := range strings.SplitSeq(s.model.View().Content, "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatal("reader overflow")
			}
		}
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(tea.KeyPgDown)
	s.press(tea.KeyPgDown)
	s.show("    COMMIT;")
	s.press(tea.KeyEnter)
	s.show("Discussion actions")
	s.press(tea.KeyEsc)
	s.show("    COMMIT;")
	s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Read parent #1")
	s.press(tea.KeyEnter)
	s.show("Open question")
	s.show("How do we migrate?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Search · transaction")
	s.press(tea.KeyEsc)
	s.show("› Discussions")
}

func TestThreadActionRows(t *testing.T) {
	s, _, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyEnter)
	s.model.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	s.press(tea.KeyPgDown)
	for range 3 {
		s.press(tea.KeyUp)
	}
	s.show("› Continue with an agent")
	s.press(tea.KeyEnter)
	s.show("› Agent")
	s.press(tea.KeyPgDown)
	s.show("› Terminal commands")
	s.press(tea.KeyEnter)
	s.show("Choose an agent first")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.press(tea.KeyEnter)
	s.show("cairn thread resume " + thread.ID + " --to claude --anchor 3 --turns 1,3")
	s.show("cairn thread reply " + thread.ID + " --from claude --anchor 3 --retry")
	if strings.Contains(s.model.View().Content, "transaction") {
		t.Fatal("included an unselected message")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("2 selected")
	s.press('?')
	s.show("Space")
	s.press(tea.KeyEsc)
	s.show("2 selected")
}

func TestOpenThreadActions(t *testing.T) {
	s, db, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Delete whole discussion")
	binding, err := cli.PrepareProjectBinding(t.Context(), "bind", "other")
	if err != nil {
		t.Fatal(err)
	}
	if err = binding.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("project changed")
	if strings.Contains(s.model.View().Content, "Hidden discussion") ||
		strings.Contains(s.model.View().Content, "› Cancel") {
		t.Fatal("offered to delete a different project's discussion")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("Project changed")
	if strings.Contains(s.model.View().Content, "Hidden discussion") {
		t.Fatal("opened a different project's discussion from a stale list")
	}
	if _, err = db.Thread(t.Context(), "other", thread.ID); err != nil {
		t.Fatal(err)
	}
}

func TestThreadKey(t *testing.T) {
	s, db, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "old index"})
	s.press(tea.KeyEnter)
	s.show("› [ ] #3 agent")
	s.press(tea.KeyEnter)
	s.show("Keep the old index.")
	s.press(tea.KeyEnter)
	s.show("Turns [3]")
	s.press(tea.KeyDown)
	s.show("› Review decision as memory")
	s.complete(s.press(tea.KeyEnter))
	s.show("cairn thread show " + thread.ID + " --turns 3")
	s.show("Keep the old index.")
	s.show("› Cancel")
	s.press(tea.KeyEnter)
	if list, err := db.ListAll(t.Context()); err != nil || len(list) > 0 {
		t.Fatal("promoted without approval", err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("Project memory saved")
	got, err := db.ListAll(t.Context())
	if err != nil || len(got) != 1 || got[0].Content != thread.Turns[2].Text || got[0].Scope.Project != thread.Project {
		t.Fatal("lost the selected wording or scope", err)
	}
}

func TestReviewThread(t *testing.T) {
	s, db, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("› Resolve question")
	s.complete(s.press(tea.KeyEnter))
	thread.Title, thread.Revision = "Updated elsewhere", 2
	if err := db.SaveThread(t.Context(), thread, 1); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("discussion changed")
	s.show("› Updated elsewhere")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.show("Open question")
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Question resolved")
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("› Mark as open question")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Question opened")
	got, err := db.Thread(t.Context(), thread.Project, thread.ID)
	if err != nil || got.Revision != 4 || !got.Turns[0].Open {
		t.Fatal("incorrect status", err)
	}
}

func TestExportThread(t *testing.T) {
	s, _, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(' ')
	s.show("2 selected")
	s.press(tea.KeyEnter)
	s.show("Turns [2 3]")
	s.press(tea.KeyDown)
	s.show("› Export selected turns")
	target := filepath.Join(t.TempDir(), "copy.json")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: target})
	s.complete(s.press(tea.KeyEnter))
	s.show("1 omitted")
	s.show("› Cancel")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("export created before approval")
	}
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: target})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Private export saved")
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := service.DecodeThread(raw)
	if err != nil || len(saved.Turns) != 2 || saved.Turns[0].Text != thread.Turns[1].Text ||
		saved.Turns[1].Text != thread.Turns[2].Text || saved.Turns[0].ParentID != "" {
		t.Fatal("wrong export selection", err)
	}
}

func TestApplyThread(t *testing.T) {
	s, db, thread := threadSession(t)
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	for range 2 {
		s.press(tea.KeyUp)
	}
	s.show("› Rename discussion")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: " in review"})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("› Migration options in review")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Redact selected turns")
	s.complete(s.press(tea.KeyEnter))
	s.show("database backups")
	s.complete(s.press('y'))
	s.show("Turns redacted")
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "transaction"})
	s.complete(s.press(tea.KeyEnter))
	s.show("No matches")
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show(models.RedactedTurn)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Delete whole discussion")
	s.complete(s.press(tea.KeyEnter))
	s.show("copied excerpts")
	s.complete(s.press('y'))
	s.show("Discussion deleted")
	if _, err := db.Thread(t.Context(), thread.Project, thread.ID); !errors.Is(err, repository.ErrThreadNotFound) {
		t.Fatal("discussion still visible")
	}
	if _, err := db.Thread(t.Context(), "other", thread.ID); err != nil {
		t.Fatal("deleted another project")
	}
}
