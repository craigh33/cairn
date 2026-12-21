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
	state.Refresh(service.ModuleVersion{Commit: "four"}, false)
	if err := state.Resolve("build", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Memory("build"); ok {
		t.Fatal("accepted removal still visible")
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
	state.Refresh(update, false)
	if len(state.Pending) != 1 || state.Current.Entries["note"].Content != "text" {
		t.Fatal("rewind bypassed review")
	}
	if err := state.Resolve("note", true); err != nil {
		t.Fatal(err)
	}
	next.Scope.Project, next.Revision = "another", 3
	update.Entries["note"] = next
	state.Refresh(update, false)
	if len(state.Pending) != 1 || state.Current.Entries["note"].Scope.Project != "" {
		t.Fatal("project changed silently")
	}
}
