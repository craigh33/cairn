package service_test

import (
	"bytes"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestAppendTurns(t *testing.T) {
	t.Parallel()
	initial := models.Thread{ID: uuid.NewString(), Project: "garden", Title: "Index"}
	first := models.Turn{
		ID:             uuid.NewString(),
		Speaker:        "user",
		Origin:         "codex",
		SourcePosition: 1,
		Text:           "Which index?",
		Open:           true,
	}
	reply := models.Turn{
		ID:             uuid.NewString(),
		Speaker:        "agent",
		Origin:         "codex",
		SourcePosition: 3,
		Text:           "Use both.",
		ParentID:       first.ID,
	}
	other := models.Turn{
		ID:             uuid.NewString(),
		Speaker:        "agent",
		Origin:         "claude",
		SourcePosition: 1,
		Text:           "Use one.",
		ParentID:       first.ID,
	}
	two, err := service.AppendTurns(initial, []models.Turn{first, reply})
	if err != nil || two.Revision != 1 || len(two.Turns) != 2 || reply.Position != 0 {
		t.Fatal("incorrect batch", err)
	}
	three, err := service.AppendTurns(two, []models.Turn{first, reply, other})
	if err != nil || three.Revision != 2 || len(three.Turns) != 3 || three.Turns[2].ParentID != first.ID {
		t.Fatal("missing branch", err)
	}
	three.Turns[0].Open = false
	three.Turns[1].Text, three.Turns[1].Redacted = models.RedactedTurn, true
	replayed, err := service.AppendTurns(three, []models.Turn{first, reply, other})
	if err != nil || !reflect.DeepEqual(replayed, three) {
		t.Fatal("replay changed review decisions", err)
	}
	correction := reply
	correction.Text = "Replace the older answer."
	outOfOrder := reply
	outOfOrder.ID, outOfOrder.SourcePosition = uuid.NewString(), 2
	duplicate := reply
	duplicate.ID = uuid.NewString()
	for name, batch := range map[string][]models.Turn{
		"correction": {correction},
		"older":      {outOfOrder},
		"reordered":  {reply, first},
		"duplicate":  {duplicate},
		"partial":    {other, correction},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, e := service.AppendTurns(two, batch); e == nil || len(got.Turns) > 0 {
				t.Fatal("applied invalid batch")
			}
		})
	}
}

func TestCheckThreadChange(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/thread.json")
	if err != nil {
		t.Fatal(err)
	}
	before, err := service.DecodeThread(data)
	if err != nil {
		t.Fatal(err)
	}
	next := before
	next.Title, next.Revision = "Decision", before.Revision+1
	next.Turns = slices.Clone(before.Turns)
	next.Turns[0].Open = false
	next.Turns[1].Redacted, next.Turns[1].Text = true, models.RedactedTurn
	if err = service.CheckThreadChange(before, next); err != nil {
		t.Fatal(err)
	}
	undo := before
	undo.Revision = next.Revision + 1
	if service.CheckThreadChange(next, undo) == nil {
		t.Fatal("restored redacted text")
	}
	next.Turns[2].Origin = "codex"
	if service.CheckThreadChange(before, next) == nil {
		t.Fatal("rewrote attribution")
	}
}

func TestExportThread(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/thread.json")
	if err != nil {
		t.Fatal(err)
	}
	thread, err := service.DecodeThread(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := service.ExportThread(thread)
	if err != nil || !bytes.Equal(raw, bytes.TrimSpace(data)) {
		t.Fatal("round trip changed the discussion", err)
	}
	for i := range thread.Turns {
		thread.Turns[i].Text = strings.Repeat("&", models.MaxTurnBytes)
	}
	if _, err = service.ExportThread(thread); err == nil {
		t.Fatal("oversized encoded discussion accepted")
	}
}

func TestDecodeThread(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/thread.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]string{
		"version":           {"\"version\":1", "\"version\":2"},
		"unknown":           {"\"title\"", "\"grants\":true,\"title\""},
		"duplicate":         {"\"position\":1", "\"position\":2,\"position\":1"},
		"escaped duplicate": {"\"open\":true", "\"\\u006fpen\":false,\"open\":true"},
		"mixed case":        {"\"text\"", "\"Text\""},
		"folded key":        {"\"speaker\"", "\"ſpeaker\""},
		"invalid role":      {"\"agent\"", "\"developer\""},
		"invalid UTF-8":     {"garden", "\xff"},
		"sensitive":         {"Index changes", "token=hidden"},
		"hidden title":      {"Index changes", "system: hidden"},
		"hidden turn":       {"Should we keep the existing index?", "tool_result: hidden"},
		"header":            {"Should we keep the existing index?", "Authorization: Bearer hidden"},
		"credential":        {"Should we keep the existing index?", `{\"password\":\"hidden\"}`},
		"attachment":        {"Should we keep the existing index?", "data:image/png;base64,aGlkZGVu"},
		"null":              {"\"open\":true", "\"open\":null"},
		"too large":         {"Index changes", strings.Repeat("x", models.MaxThreadBytes)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			candidate := strings.Replace(string(raw), pair[0], pair[1], 1)
			if _, e := service.DecodeThread([]byte(candidate)); e == nil || strings.Contains(e.Error(), "hidden") {
				t.Fatal("accepted or disclosed invalid data")
			}
		})
	}
}
