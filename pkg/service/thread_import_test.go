package service_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestParseTranscript(t *testing.T) {
	t.Parallel()
	const first = "Title: Migration\n1 user: Why?\n2 agent: Keep this code.\n| ~~~go\n| \tprintln(\"a\")  \n| ~~~\n"
	original, err := service.ParseTranscript([]byte(first), "garden", "codex", "rollout")
	if err != nil {
		t.Fatal(err)
	}
	if len(original.Turns) != 2 || original.Turns[1].Text != "Keep this code.\n~~~go\n\tprintln(\"a\")  \n~~~" ||
		original.Turns[1].SourcePosition != 2 || original.Turns[1].At != nil {
		t.Fatal("lost source position or code")
	}
	more, err := service.ParseTranscript([]byte(first+"3 user: When?"), "garden", "codex", "rollout")
	if err != nil || original.ID != more.ID || !slices.Equal(original.Turns, more.Turns[:2]) {
		t.Fatal("unstable source identity", err)
	}
	for _, label := range []string{"system", "developer", "reasoning", "tool", "attachment", "assistant", ""} {
		_, err = service.ParseTranscript(
			[]byte("Title: Private\n1 "+label+": SYNTHETIC_PRIVATE"),
			"garden",
			"codex",
			"rollout",
		)
		if err == nil || strings.Contains(err.Error(), "SYNTHETIC_PRIVATE") {
			t.Fatal("invalid speaker", label)
		}
	}
	for _, raw := range []string{
		"1 user: missing title", "Title: T\n", "Title: T\n1 user: ", "Title: T\n| no speaker", "Title: T\n2 agent: first",
		"Title: T\n1 user: hi\n1 agent: duplicate", "Title: T\n1 user: hi\n3 agent: skipped",
		"Title: T\n1 user: hi\nsystem: unlabelled", "Title: T\n1 user: \xff", "Title: T\n1 agent: \x00",
		"Title: T\n1 user: \x1b[2J", "Title: T\n1 user: hi\rbye", "Title: T\u202e\n1 user: hi",
		"Title: T\n1 user: " + strings.Repeat("a", models.MaxTurnBytes+1), strings.Repeat("x", models.MaxThreadBytes+1),
	} {
		if _, err = service.ParseTranscript([]byte(raw), "garden", "codex", "rollout"); err == nil {
			t.Error("accepted malformed paste")
		}
	}
}

func TestTurnPositions(t *testing.T) {
	t.Parallel()
	for input, want := range map[string][]int{"": {1, 2, 3, 4}, "1,3-4": {1, 3, 4}, "4": {4}, "1-1": {1}} {
		got, err := service.TurnPositions(input, 4)
		if err != nil || !slices.Equal(got, want) {
			t.Error(input, got, err)
		}
	}
	for _, bad := range []string{"0", "01", "-1", "5", "1-5", "2-1", "1-3,2", "1,1", "3,1", "1-", "1,", " 1", "+1"} {
		if _, err := service.TurnPositions(bad, 4); err == nil {
			t.Error(bad)
		}
	}
}

func TestSelectTurns(t *testing.T) {
	t.Parallel()
	thread, err := service.ParseTranscript(
		[]byte("Title: T\n1 user: First\n2 agent: Omitted\n3 user: é🪴bcd"),
		"garden",
		"codex",
		"rollout",
	)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := service.SelectTurns(thread, "1,3", []string{"1", "3:2-3", "3:5"})
	if err != nil || len(selected) != 2 || !selected[0].Redacted || selected[1].Position != 3 ||
		selected[1].Text != "é[redacted]c[redacted]" || selected[1].Redacted ||
		thread.Turns[0].Text != "First" || thread.Turns[2].Text != "é🪴bcd" {
		t.Fatal("wrong selection or redaction", err)
	}
	for _, bad := range [][]string{{"2"}, {"0"}, {"1:0"}, {"3:6"}, {"3:1-4", "3:4-5"}, {"1", "1:2"}, {"3:"}, {"1:2-1"}, {"1:text"}} {
		if _, err = service.SelectTurns(thread, "1,3", bad); err == nil {
			t.Error(bad)
		}
	}
	for name, text := range map[string]string{
		"authorization": "Authorization: Bearer hidden",
		"github":        "github_pat_" + strings.Repeat("A", 22) + "_" + strings.Repeat("B", 59),
		"gitlab":        "glpat-" + strings.Repeat("A", 20),
		"aws":           "aws_secret_access_key = " + strings.Repeat("A", 40),
	} {
		thread.Turns[1].Text = text
		if _, err = service.SelectTurns(thread, "2", nil); err == nil {
			t.Errorf("%s: accepted a credential", name)
		}
		if _, err = service.SelectTurns(thread, "1,3", nil); err != nil {
			t.Errorf("%s: rejected a safe selection: %v", name, err)
		}
		if _, err = service.SelectTurns(thread, "2", []string{"2"}); err != nil {
			t.Errorf("%s: rejected a redacted credential: %v", name, err)
		}
	}
	thread.Turns[0].Open = true
	selected, err = service.SelectTurns(thread, "1", []string{"1:1-2", "1:3-5"})
	if err != nil || !selected[0].Redacted || selected[0].Open || selected[0].Text != models.RedactedTurn {
		t.Fatal("adjacent spans left an erased turn visible", err)
	}
}
