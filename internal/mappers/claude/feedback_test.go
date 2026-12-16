package claude_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/mappers/claude"
)

func TestFeedbackBody(t *testing.T) {
	t.Parallel()
	const rule = "Always report test results."
	const head = "---\nname: checks\ndescription: Never use this metadata.\ntype: feedback\n---\n"
	for _, topic := range []string{rule, head + rule, strings.ReplaceAll(head+"\n"+rule+"\n", "\n", "\r\n")} {
		if got, err := claude.FeedbackBody(topic); err != nil || got != rule {
			t.Fatal(got, err)
		}
	}
	for _, field := range []string{
		"type: feedback\n--- # second document\npaths: cmd",
		"type: project", "type: feedback\npaths: cmd", "type: feedback\ntype: user",
		"type: feedback\n...\npaths: cmd", "type: [", "type: feedback\nname: " + strings.Repeat("a", 4097),
	} {
		if got, err := claude.FeedbackBody("---\n" + field + "\n---\n" + rule); err == nil || got != "" {
			t.Fatal("accepted unexpected metadata", got)
		}
	}
	if _, err := claude.FeedbackBody("---\ntype: feedback\n" + rule); err == nil {
		t.Fatal("unclosed header")
	}
}
