package service_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestHandoffCheck(t *testing.T) {
	t.Parallel()
	const text = "Continue review"
	short, long := strings.Repeat("a", 40), strings.Repeat("f", 64)
	for _, tc := range []struct {
		name, summary, base, tree string
		valid                     bool
	}{
		{"legacy", text, "", "", true},
		{"branch", text, short, long, true},
		{"unavailable", text, long, "", true},
		{"cleared", "", "", "", true},
		{"missing base", text, "", long, false},
		{"invalid base", text, "refs/heads/feature", long, false},
		{"invalid digest", text, short, "work/file.md", false},
		{"empty summary", "", short, long, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := service.Handoff{
				Revision:     1,
				Text:         tc.summary,
				HandoffState: service.HandoffState{Base: tc.base, Tree: tc.tree},
			}
			if err := h.Check(); (err == nil) != tc.valid {
				t.Fatal(err)
			}
		})
	}
}
