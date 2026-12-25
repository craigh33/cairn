package models_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

func TestThreadValidate(t *testing.T) {
	t.Parallel()
	first := models.Turn{
		ID:             uuid.NewString(),
		Speaker:        "user",
		Origin:         "codex",
		Text:           "What next?",
		Position:       1,
		SourcePosition: 2,
	}
	answer := models.Turn{
		ID:             uuid.NewString(),
		Speaker:        "agent",
		Origin:         "codex",
		Text:           "Check logs",
		ParentID:       first.ID,
		Position:       2,
		SourcePosition: 4,
	}
	for name, edit := range map[string]func(*models.Thread){
		"project":        func(d *models.Thread) { d.Project = "" },
		"identity":       func(d *models.Thread) { d.ID = "other" },
		"revision":       func(d *models.Thread) { d.Revision = 0 },
		"title":          func(d *models.Thread) { d.Title = strings.Repeat("x", models.MaxThreadTitleBytes+1) },
		"line separator": func(d *models.Thread) { d.Title = "First\u2028Second" },
		"bidi":           func(d *models.Thread) { d.Title = "Visible\u202e title" },
		"duplicate":      func(d *models.Thread) { d.Turns[1].ID = first.ID },
		"missing parent": func(d *models.Thread) { d.Turns[1].ParentID = uuid.NewString() },
		"later parent":   func(d *models.Thread) { d.Turns[0].ParentID = answer.ID },
		"position":       func(d *models.Thread) { d.Turns[1].Position++ },
		"source order":   func(d *models.Thread) { d.Turns[1].SourcePosition = 1 },
		"turn limit":     func(d *models.Thread) { d.Turns = make([]models.Turn, models.MaxThreadTurns+1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := models.Thread{
				ID:       uuid.NewString(),
				Project:  "garden",
				Revision: 1,
				Title:    "Next steps",
				Turns:    []models.Turn{first, answer},
			}
			if err := d.Validate(); err != nil {
				t.Fatal(err)
			}
			edit(&d)
			if d.Validate() == nil {
				t.Fatal("invalid discussion accepted")
			}
		})
	}
}

func TestTurnValidate(t *testing.T) {
	t.Parallel()
	message := models.Turn{ID: uuid.NewString(), Position: 1, Speaker: "user", Origin: "manual", Text: "A\tB\r\nC"}
	if err := message.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*models.Turn){
		"speaker":   func(m *models.Turn) { m.Speaker = "system" },
		"source":    func(m *models.Turn) { m.SourceID = "session/path" },
		"origin":    func(m *models.Turn) { m.Origin = "" },
		"timestamp": func(m *models.Turn) { m.At = &time.Time{} },
		"redaction": func(m *models.Turn) { m.Redacted = true },
		"limit":     func(m *models.Turn) { m.Text = strings.Repeat("x", models.MaxTurnBytes+1) },
		"binary":    func(m *models.Turn) { m.Text = "a\x00b" },
		"escape":    func(m *models.Turn) { m.Text = "ab\x1b[2J" },
		"utf8":      func(m *models.Turn) { m.Text = "\xff" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			candidate := message
			edit(&candidate)
			if candidate.Validate() == nil {
				t.Fatal("invalid message accepted")
			}
		})
	}
}
