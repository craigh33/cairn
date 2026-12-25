package service_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestResumeThread(t *testing.T) {
	t.Parallel()
	const input = "Title: Migration\n1 user: Replace directly?\n2 agent: Omitted answer\n3 agent: No. Prefer an additive change.\n| ~~~\n|    keep_old()\n4 user: What about rollback?"
	thread, err := service.ParseTranscript([]byte(input), "garden", "codex", "demo")
	if err != nil {
		t.Fatal(err)
	}
	thread.Turns[3].Open = true
	for _, mode := range []string{"recap", "quotes", "both"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			got, e := service.ResumeThread(thread, []int{1, 3, 4}, 4, mode, "What remains?")
			if e != nil || !slices.Equal(got.Omitted, []int{2}) || got.Bytes != len(got.Payload) || got.Tokens < 1 {
				t.Fatal(got, e)
			}
			for _, part := range []string{"#1 · user · codex", "#3 · agent · codex", "No. Prefer", "open question", "What about rollback?", "What remains?", "~~~~~~"} {
				if !strings.Contains(got.Payload, part) {
					t.Fatal(part, got.Payload)
				}
			}
			if strings.Contains(got.Payload, "Omitted answer") || strings.Contains(got.Payload, "Migration") ||
				strings.Contains(got.Payload, thread.Turns[2].Text) != (mode != "recap") ||
				strings.Contains(got.Payload, "Recap") != (mode != "quotes") {
				t.Fatal(got.Payload)
			}
		})
	}
}

func TestResumeThreadSelection(t *testing.T) {
	t.Parallel()
	thread, err := service.ParseTranscript(
		[]byte("Title: Migration\n1 user: Original\n2 agent: Visible"),
		"garden",
		"codex",
		"demo",
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, positions := range [][]int{nil, {0, 2}, {2, 2}, {2, 1}, {1}, {1, 3, 2}} {
		if _, err = service.ResumeThread(thread, positions, 2, "quotes", "Question"); err == nil {
			t.Fatal(positions)
		}
	}
	for _, question := range []string{"", "<think>hidden</think>", "password=private", "user: transcript", strings.Repeat("a", 4097)} {
		if got, e := service.ResumeThread(thread, []int{2}, 2, "quotes", question); e == nil || got.Payload != "" {
			t.Fatal("unsafe question accepted")
		}
	}
	for _, text := range []string{"system: private", "hidden\x00data", strings.Repeat("a", 16<<10)} {
		thread.Turns[1].Text = text
		if got, e := service.ResumeThread(thread, []int{2}, 2, "quotes", "Question"); e == nil || got.Payload != "" {
			t.Fatal("unsafe or oversized excerpt accepted")
		}
	}
	thread.Turns[1].Text = models.RedactedTurn
	thread.Turns[1].Redacted = true
	if _, err = service.ResumeThread(thread, []int{2}, 2, "quotes", "Question"); err == nil {
		t.Fatal("accepted a redacted turn")
	}
}

func TestReplyPair(t *testing.T) {
	t.Parallel()
	question, answer, err := service.ReplyPair([]byte(`{"question":"Why?","answer":"Line\n  code"}`))
	if err != nil || question != "Why?" || answer != "Line\n  code" {
		t.Fatal(question, answer, err)
	}
	for _, invalid := range []string{
		`{"question":"Why?"}`, `{"question":"Why?","answer":"No","answer":"Yes"}`,
		`{"question":"Why?","answer":"OK","hidden":"private"}`, `{"question":"Why?","answer":"OK"}[]`,
	} {
		if _, _, err = service.ReplyPair([]byte(invalid)); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
}

func TestReplyThread(t *testing.T) {
	t.Parallel()
	thread, err := service.ParseTranscript([]byte("Title: Migration\n1 user: Original"), "garden", "codex", "demo")
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.ReplyThread(thread, 1, "claude", "one", "Follow-up", "First")
	if err != nil || first.Revision != 2 || len(first.Turns) != 3 {
		t.Fatal(first, err)
	}
	q, a := first.Turns[1], first.Turns[2]
	if q.Speaker != "user" || q.ParentID != thread.Turns[0].ID || a.ParentID != q.ID || a.Origin != "claude" ||
		a.SourceID != "one" {
		t.Fatal(q, a)
	}
	sibling, err := service.ReplyThread(first, 1, "codex", "two", "", "Second")
	if err != nil || len(sibling.Turns) != 4 || sibling.Turns[3].ParentID != q.ParentID {
		t.Fatal(sibling, err)
	}
	replay, err := service.ReplyThread(sibling, 1, "claude", "one", "Follow-up", "First")
	if err != nil || replay.Revision != sibling.Revision || !slices.Equal(replay.Turns, sibling.Turns) {
		t.Fatal(replay, err)
	}
	if _, err = service.ReplyThread(replay, 1, "claude", "one", "Follow-up", "Changed"); err == nil {
		t.Fatal("changed retry")
	}
	replay.Turns[2].Redacted = true
	replay.Turns[2].Text = models.RedactedTurn
	if _, err = service.ReplyThread(replay, 1, "claude", "one", "Follow-up", "First"); err == nil {
		t.Fatal("redacted retry")
	}
	if _, err = service.ReplyThread(replay, 3, "claude", "three", "", "New answer"); err == nil {
		t.Fatal("used a redacted anchor")
	}
	t.Run("excerpt", func(t *testing.T) {
		t.Parallel()
		excerpt := first
		excerpt.ID = uuid.NewString()
		excerpt.Turns = slices.Clone(first.Turns)
		retry, e := service.ReplyThread(excerpt, 1, "claude", "one", "Follow-up", "First")
		if e != nil || retry.Revision != excerpt.Revision || !slices.Equal(retry.Turns, excerpt.Turns) {
			t.Fatal("duplicated a reply after restoring an excerpt", e)
		}
		excerpt.Turns[2].Redacted = true
		excerpt.Turns[2].Text = models.RedactedTurn
		if _, e = service.ReplyThread(excerpt, 1, "claude", "one", "Follow-up", "First"); e == nil {
			t.Fatal("restored a redacted reply")
		}
	})
}
