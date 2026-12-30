package cursor_test

import (
	"slices"
	"testing"

	"github.com/craigh33/cairn/internal/mappers/cursor"
	"github.com/craigh33/cairn/pkg/models"
)

func TestMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		fields, mode string
		invalid      bool
	}{
		{"alwaysApply: true", "", false},
		{"alwaysApply: false", "manual", false},
		{"alwaysApply: false\ndescription: '42'", "agent", false},
		{"alwaysApply: on", "", true},
		{"alwaysApply: yes", "", true},
		{"alwaysApply: off", "", true},
		{"alwaysApply: false\ndescription: true", "", true},
		{"alwaysApply: false\ndescription: 42", "", true},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			t.Parallel()
			got, err := cursor.Mode("review.mdc", []byte("---\n"+tc.fields+"\n---\nReview."))
			if (err != nil) != tc.invalid || got.Mode != tc.mode {
				t.Fatal(got, err)
			}
		})
	}
}

func TestPolicy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		flag, activation string
		invalid          bool
	}{
		{"", "", false},
		{"true", "manual", false},
		{"false", "", false},
		{"no", "", true},
		{"null", "", true},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			t.Parallel()
			header := "---\nname: review\ndescription: Review a change\n"
			if tc.flag != "" {
				header += "disable-model-invocation: " + tc.flag + "\n"
			}
			item := models.Artifact{Files: []models.File{{Path: "SKILL.md", Data: []byte(header + "---\nReview.")}}}
			err := cursor.Policy(&item)
			if (err != nil) != tc.invalid || item.Activation != tc.activation {
				t.Fatal(item, err)
			}
			if err == nil && !slices.Equal(item.Targets, []string{"cursor"}) {
				t.Fatal("lost Cursor restriction", item.Targets)
			}
		})
	}
}
