package service_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestCheckMemories(t *testing.T) {
	t.Parallel()
	date := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	garden := models.Scope{Project: "garden"}
	first := models.Memory{Entry: models.Entry{ID: "local", Kind: models.Note, Scope: garden}, Content: "Use fixtures."}
	copyNote := first
	copyNote.ID = "team/standards/decision"
	copyNote.Extensions = map[string]string{"native.path": "other.md", "claude.index": "reference"}
	third := first
	third.ID = "team/onboarding/decision"
	notes := []models.Memory{first, copyNote, third}
	got := service.CheckMemories(notes, date)
	if len(got) != 1 || got[0].Kind != service.HealthDuplicate ||
		!slices.Equal(got[0].IDs, []string{first.ID, copyNote.ID, third.ID}) {
		t.Fatal(got)
	}
	if again := service.CheckMemories(notes, date); !reflect.DeepEqual(again, got) {
		t.Fatal("repeat scan changed order")
	}
	for _, tc := range []struct {
		name   string
		change func(*models.Memory)
	}{
		{"project", func(n *models.Memory) { n.Scope.Project = "other" }},
		{"directory", func(n *models.Memory) { n.Scope.Directory = "nested" }},
		{"targets", func(n *models.Memory) { n.Targets = []string{"codex"} }},
		{"extensions", func(n *models.Memory) { n.Extensions = map[string]string{"visibility": "selected"} }},
		{"activation", func(n *models.Memory) { n.Activation = "manual" }},
		{"newline", func(n *models.Memory) { n.Content += "\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			other := copyNote
			tc.change(&other)
			if found := service.CheckMemories([]models.Memory{first, other}, date); len(found) != 0 {
				t.Fatal(found)
			}
		})
	}
}

func TestCheckMemoriesPreferences(t *testing.T) {
	t.Parallel()
	garden := models.Scope{Project: "garden"}
	orchard := models.Scope{Project: "orchard"}
	project := models.Scope{Project: "garden", Directory: "src"}
	sibling := models.Scope{Project: "garden", Directory: "src2"}
	for _, tc := range []struct {
		name        string
		left, right string
		a, b        models.Scope
		want        string
	}{
		{"override", "Preference: formatter = tabs", "Prefer spaces for formatter.", models.Scope{}, garden, "override"},
		{"other project", "Always squash", "Never squash", garden, orchard, ""},
		{"same action", "Always squash", "Never squash.", garden, garden, "Different values"},
		{"directory", "Prefer spaces for code", "Prefer tabs for code", garden, project, "override"},
		{"siblings", "Prefer spaces for code", "Prefer tabs for code", project, sibling, ""},
		{"unrelated", "Prefer spaces for docs", "Prefer tabs for code", garden, garden, ""},
		{"equivalent", "Prefer spaces for docs", "Preference: docs = Spaces", garden, garden, ""},
		{"uncertain", "Use spaces", "Use tabs", garden, garden, ""},
		{"example", "Example\nAlways squash", "Never squash", garden, garden, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			notes := []models.Memory{
				{Entry: models.Entry{ID: "a", Scope: tc.a}, Content: tc.left},
				{Entry: models.Entry{ID: "b", Scope: tc.b}, Content: tc.right},
			}
			found := service.CheckMemories(notes, time.Time{})
			if tc.want == "" {
				if len(found) != 0 {
					t.Fatal(found)
				}
				return
			}
			if len(found) != 1 || found[0].Kind != service.HealthConflict ||
				!strings.Contains(found[0].Reason, tc.want) {
				t.Fatal(found)
			}
			notes[0].Targets = []string{"claude"}
			notes[1].Targets = []string{"codex"}
			if found = service.CheckMemories(notes, time.Time{}); len(found) != 0 {
				t.Fatal(found)
			}
		})
	}
}

func TestCheckMemoriesReviewDate(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	notes := []models.Memory{
		{Entry: models.Entry{ID: "now"}, Content: "Policy.\r\nReview by: 2026-01-02\r\n"},
		{Entry: models.Entry{ID: "invalid"}, Content: "Review by: 2025-02-30"},
		{
			Entry:   models.Entry{ID: "unknown", Updated: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)},
			Content: "A decision from 2000",
		},
	}
	if got := service.CheckMemories(notes, due.Add(-time.Nanosecond)); len(got) != 0 {
		t.Fatal(got)
	}
	got := service.CheckMemories(notes, due)
	if len(got) != 1 || got[0].Kind != service.HealthStale || !slices.Equal(got[0].IDs, []string{"now"}) {
		t.Fatal(got)
	}
}
