package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
)

func TestThreadCommand(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		id := thread.ID
		if listing := transferCommand(
			t,
			0,
			"",
			"list",
		); !strings.Contains(listing, id) ||
			strings.Contains(listing, "add_column") {
			t.Fatal(listing)
		}
		if got := transferCommand(t, 0, "COLUMN", "search"); !strings.Contains(got, id) {
			t.Fatal(got)
		}
		out := transferCommand(t, 0, "", "show", id, "--turns", "3-4")
		if !strings.Contains(out, "3 · agent via codex") || !strings.Contains(out, "\n  add_column()") ||
			!strings.Contains(out, "Open question") ||
			strings.Contains(out, "Leave this out") {
			t.Fatal(out)
		}
		transferCommand(t, 1, "", "show", id, "--turns", "0")
		transferCommand(t, 1, "", "show", id, "--turns", "")
		transferCommand(t, 1, "", "export", id, "--turns", "", "--output", "preview.json")
		transferCommand(t, 1, "", "redact", id)
		transferCommand(t, 1, "", "promote", id, "--turns", "4")
		transferCommand(t, 1, "password=SYNTHETIC_PRIVATE", "rename", id)
		var plan struct {
			Approval string `json:"approval"`
			Summary  string `json:"summary"`
		}
		out = transferCommand(t, 0, "Safer changes\n", "rename", id, "--json")
		if json.Unmarshal([]byte(out), &plan) != nil || plan.Approval == "" ||
			!strings.Contains(plan.Summary, "Safer changes") {
			t.Fatal(out)
		}
		transferCommand(t, 1, "Wrong", "rename", id, "--approve", plan.Approval)
		transferCommand(t, 0, "Safer changes", "rename", id, "--approve", plan.Approval)
		out = transferCommand(t, 0, "", "show", id, "--json")
		var changed models.Thread
		if json.Unmarshal([]byte(out), &changed) != nil || changed.Title != "Safer changes" || changed.Revision != 2 {
			t.Fatal(out)
		}
		if got := transferCommand(t, 0, "", "delete", id); !strings.Contains(got, "backups") {
			t.Fatal(got)
		}
		if got := transferCommand(t, 0, "", "show", id); !strings.Contains(got, changed.Title) {
			t.Fatal("preview modified the discussion")
		}
	})
}
