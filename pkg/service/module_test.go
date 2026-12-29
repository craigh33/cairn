package service_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestModuleStateRefresh(t *testing.T) {
	t.Parallel()
	note := service.ModuleEntry{Entry: models.Entry{ID: "build", Kind: models.Note, Revision: 1}, Content: "one"}
	old := service.ModuleVersion{Commit: "one", Entries: map[string]service.ModuleEntry{"build": note}}
	state := service.ModuleState{Current: old}
	note.Content, note.Revision = "two", 2
	next := service.ModuleVersion{Commit: "two", Entries: map[string]service.ModuleEntry{"build": note}}
	state.Refresh(next, false)
	if state.Previous == nil || state.Previous.Entries["build"].Content != "one" ||
		state.Current.Entries["build"].Content != "two" {
		t.Fatal(state)
	}
	if err := state.Correct("build", "private"); err != nil {
		t.Fatal(err)
	}
	state.Refresh(next, false)
	if len(state.Pending) > 0 {
		t.Fatal("identical refresh created a conflict")
	}
	note.Content, note.Revision = "three", 3
	upstream := service.ModuleVersion{Commit: "three", Entries: map[string]service.ModuleEntry{"build": note}}
	state.Refresh(upstream, false)
	n, _ := state.Memory("build")
	if n.Content != "private" || state.Pending["build"].Content != "three" {
		t.Fatal(state)
	}
	if err := state.Resolve("build", false); err != nil {
		t.Fatal(err)
	}
	state.Refresh(upstream, false)
	n, _ = state.Memory("build")
	if n.Content != "private" || len(state.Pending) > 0 || state.Current.Entries["build"].Content != "three" {
		t.Fatal(state)
	}
	state.Refresh(service.ModuleVersion{Commit: "four", Rejected: map[string]bool{"build": true}}, false)
	if len(state.Pending) != 0 || state.Current.Entries["build"].Content != "three" {
		t.Fatal("invalid note proposed as a removal", state)
	}
	state.Refresh(service.ModuleVersion{Commit: "five"}, false)
	if err := state.Resolve("build", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Memory("build"); ok {
		t.Fatal("accepted removal still visible")
	}
}

func TestModuleStateReviewRevisions(t *testing.T) {
	t.Parallel()
	original := service.ModuleEntry{Entry: models.Entry{ID: "build", Kind: models.Note, Revision: 1}, Content: "old"}
	state := service.ModuleState{
		ReviewRevisions: true,
		Current:         service.ModuleVersion{Entries: map[string]service.ModuleEntry{"build": original}},
	}
	incoming := original
	incoming.Revision, incoming.Content = 2, "new"
	next := service.ModuleVersion{Entries: map[string]service.ModuleEntry{"build": incoming}}
	state.Refresh(next, false)
	if n, ok := state.Memory(
		"build",
	); !ok || n.Revision != 1 || n.Content != "old" ||
		state.Pending["build"].Revision != 2 {
		t.Fatal(state)
	}
	state.ReviewRevisions = false
	state.Refresh(next, false)
	if err := state.Resolve("build", true); err != nil {
		t.Fatal("existing review lost", err)
	}
	incoming.Revision, incoming.Content = 3, "later"
	next.Entries["build"] = incoming
	state.Refresh(next, false)
	if n, ok := state.Memory("build"); !ok || n.Revision != 3 || n.Content != "later" || len(state.Pending) > 0 {
		t.Fatal(state)
	}
}

func TestModuleStateResolve(t *testing.T) {
	t.Parallel()
	first := service.ModuleEntry{Entry: models.Entry{ID: "note", Kind: models.Note, Revision: 1}, Content: "text"}
	next := first
	next.Content, next.Revision = "replaced", 2
	state := service.ModuleState{Current: service.ModuleVersion{Entries: map[string]service.ModuleEntry{"note": first}}}
	update := service.ModuleVersion{Commit: "rewritten", Entries: map[string]service.ModuleEntry{"note": next}}
	state.Refresh(update, true)
	state.Refresh(service.ModuleVersion{Rejected: map[string]bool{"note": true}}, false)
	state.Refresh(service.ModuleVersion{Rejected: map[string]bool{"": true}}, false)
	if len(state.Pending) != 0 || state.Current.Entries["note"].Content != "text" {
		t.Fatal("rejected note available for approval")
	}
	if !state.MemoryPending("note") {
		t.Fatal("repair released the withheld revision")
	}
	state.Refresh(update, false)
	if len(state.Pending) != 1 || state.Current.Entries["note"].Content != "text" {
		t.Fatal("rewind bypassed review")
	}
	// Rolling back another acceptance can restore the repair marker
	// alongside the valid proposal that is still awaiting review.
	state.Current.ReviewAfterRepair = map[string]bool{"note": true}
	if err := state.Resolve("note", true); err != nil {
		t.Fatal(err)
	}
	if state.MemoryPending("note") || !state.Previous.ReviewAfterRepair["note"] {
		t.Fatal("approval must clear the repair marker only on the current revision")
	}
	next.Scope.Project, next.Revision = "another", 3
	update.Entries["note"] = next
	state.Refresh(update, false)
	if len(state.Pending) != 1 || state.Current.Entries["note"].Scope.Project != "" {
		t.Fatal("project changed silently")
	}
}

func TestModuleStateReselect(t *testing.T) {
	t.Parallel()
	note := service.ModuleEntry{Entry: models.Entry{ID: "one", Kind: models.Note, Revision: 1}, Content: "original"}
	other := service.ModuleEntry{Entry: models.Entry{ID: "two", Kind: models.Note, Revision: 1}, Content: "second"}
	state := service.ModuleState{
		Current: service.ModuleVersion{Entries: map[string]service.ModuleEntry{"one": note, "two": other}},
	}
	if err := state.Correct("one", "local"); err != nil {
		t.Fatal(err)
	}
	narrowed := service.ModuleVersion{Entries: map[string]service.ModuleEntry{"two": other}}
	if err := state.Reselect(narrowed, models.ModuleSelection{Entries: []string{"two"}}, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Memory("one"); ok || len(state.Pending) != 0 {
		t.Fatal("narrowing left a corrected entry visible", state)
	}
	note.Content, note.Revision = "updated", 2
	wide := service.ModuleVersion{Entries: map[string]service.ModuleEntry{"one": note, "two": other}}
	state.Current.Commit, wide.Commit = "first", "second"
	state.Paused = true
	if err := state.Reselect(wide, models.ModuleSelection{}, false); err == nil ||
		state.Current.Commit != "first" || len(state.Current.Entries) != 1 {
		t.Fatal("mixed revisions while paused", state)
	}
	state.Paused = false
	if err := state.Reselect(wide, models.ModuleSelection{}, false); err != nil {
		t.Fatal(err)
	}
	result, ok := state.Memory("one")
	if !ok || result.Content != "local" || state.Current.Entries["one"].Content != "original" ||
		state.Pending["one"].Content != "updated" {
		t.Fatal("lost correction or comparison base", state)
	}
}

func TestModuleStateExclude(t *testing.T) {
	t.Parallel()
	original := service.ModuleEntry{Entry: models.Entry{ID: "one", Kind: models.Note, Revision: 1}, Content: "First"}
	original.Scope.Project = "garden"
	state := service.ModuleState{
		Current: service.ModuleVersion{Entries: map[string]service.ModuleEntry{"one": original}},
	}
	state.Refresh(service.ModuleVersion{}, false)
	if err := state.Exclude("one"); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Memory("one"); ok || len(state.Pending) != 0 || state.Resolve("one", true) == nil {
		t.Fatal("excluded entry became available", state)
	}
	state.Paused = true
	if err := state.Reselect(service.ModuleVersion{}, models.ModuleSelection{Project: "garden"}, false); err != nil {
		t.Fatal(err)
	}
	if err := state.Include("one"); err != nil {
		t.Fatal(err)
	}
	if change, ok := state.Pending["one"]; !ok || change.Kind != "" {
		t.Fatal("lost pending removal", state)
	}
}

func TestModuleStateInclude(t *testing.T) {
	t.Parallel()
	original := service.ModuleEntry{Entry: models.Entry{ID: "one", Kind: models.Note, Revision: 1}, Content: "First"}
	state := service.ModuleState{
		Current:  service.ModuleVersion{Entries: map[string]service.ModuleEntry{"one": original}},
		Excluded: map[string]bool{"one": true},
	}
	next := original
	next.Content, next.Revision = "Second", 2
	state.Refresh(service.ModuleVersion{Entries: map[string]service.ModuleEntry{"one": next}}, false)
	if err := state.Include("one"); err != nil {
		t.Fatal(err)
	}
	note, ok := state.Memory("one")
	if !ok || note.Content != "First" || state.Pending["one"].Content != "Second" {
		t.Fatal("lost the accepted note or pending change", state)
	}
}

func TestModuleStateIncludeSkill(t *testing.T) {
	t.Parallel()
	skill := service.ModuleEntry{Entry: models.Entry{ID: "check", Kind: models.Bundle, Revision: 1}}
	initial := service.ModuleVersion{Entries: map[string]service.ModuleEntry{"check": skill}}
	state := service.ModuleState{Current: initial}
	state.Refresh(service.ModuleVersion{Entries: map[string]service.ModuleEntry{}}, false)
	if err := state.Resolve("check", true); err != nil {
		t.Fatal(err)
	}
	state.Refresh(initial, false)
	if err := state.Resolve("check", false); err != nil {
		t.Fatal(err)
	}
	if state.Previous == nil || len(state.Previous.Entries) != 0 {
		t.Fatal("rejecting a new skill left an earlier installation available for rollback")
	}
	state.Current = initial
	state.ExcludedChanges = nil
	if err := state.Include("check"); err != nil {
		t.Fatal(err)
	}
	state.Refresh(initial, false)
	if len(state.Current.Entries) != 0 || state.Pending["check"].Kind != models.Bundle {
		t.Fatal("installed a hidden skill without review", state)
	}
}

func TestModuleStateSkillUpdates(t *testing.T) {
	t.Parallel()
	const header = "---\nname: check\ndescription: Check migrations\n"
	const body = "---\nReview changes."
	for _, tc := range []struct {
		file, before, after string
		review              bool
	}{
		{"SKILL.md", header + body, header + body + " Include tests.", false},
		{"SKILL.md", header + body, header + "disable-model-invocation: true\n" + body, true},
		{"SKILL.md", header + body, header + "allowed-tools: Bash\n" + body, true},
		{"references/guide.md", "Original", "Revised", false},
		{"scripts/guide.md", "Original", "Revised", true},
	} {
		old := service.ModuleEntry{
			Entry: models.Entry{ID: "check", Kind: models.Bundle, Revision: 1},
			Files: []service.ModuleFile{{Path: tc.file, Data: []byte(tc.before)}},
		}
		next := old
		next.Revision++
		next.Files = []service.ModuleFile{{Path: tc.file, Data: []byte(tc.after)}}
		state := service.ModuleState{
			ReviewRevisions: true,
			Current:         service.ModuleVersion{Entries: map[string]service.ModuleEntry{"check": old}},
		}
		state.Refresh(service.ModuleVersion{Entries: map[string]service.ModuleEntry{"check": next}}, false)
		if _, pending := state.Pending["check"]; pending != tc.review ||
			(state.Current.Entries["check"].Revision == 1) != tc.review {
			t.Errorf("unexpected approval for %s with %q", tc.file, tc.after)
		}
	}
}
