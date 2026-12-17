package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExcludedPortableEdit(t *testing.T) {
	for name, content := range map[string]string{
		"sensitive": "token=SYNTHETIC_PRIVATE",
		"binary":    "SYNTHETIC_PRIVATE\x00bytes",
	} {
		t.Run(name, func(t *testing.T) {
			checkExcludedPortableEdit(t, content)
		})
	}
}

func checkExcludedPortableEdit(t *testing.T, content string) {
	t.Helper()
	home, _ := switchHome(t)
	root := filepath.Join(home, ".cairn")
	send := machine(t)
	id := strings.Fields(send(0, "add", "original"))[0]
	send(0, "push", "--root", root, id)
	runRefresh(t)
	path := privateVersion(t, id).Path
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private edit")
	send(0, "update", "--revision", "1", id, "safe edit")
	send(0, "push", "--root", root, id)
	key := pendingMemory(t).Key
	stale := approvalArgs(t, key, "--keep", "incoming")

	write(t, root, path, content)
	// A second excluded source has no prior agreement to review.
	other := strings.Fields(send(0, "add", "unseen"))[0]
	send(0, "push", "--root", root, other)
	write(t, root, "personal/notes/"+other+".md", content)
	r := runRefresh(t)
	if r.Skipped != 2 || r.New != 0 || r.Updated != 0 || len(r.Conflicts) != 1 || r.Conflicts[0] != id {
		t.Fatal("expected only the tracked source to need review", r)
	}
	if m := pendingMemory(t); !m.Blocked || m.Key != key {
		t.Fatal("excluded edit lost its blocked review")
	}
	details := runProject(t, 0, "conflicts", key)
	if strings.Contains(details, "SYNTHETIC_PRIVATE") || !strings.Contains(details, "Incoming · Unavailable") {
		t.Fatal("excluded input reached the review")
	}
	runProject(t, 1, "conflicts", key, "--keep", "incoming")
	runProject(t, 1, stale...)
	if privateVersion(t, id).Content != "private edit" {
		t.Fatal("lost the private change")
	}

	write(t, root, path, "safe edit")
	if m := pendingMemory(t); m.Blocked || m.Key != key || m.Reason != "both changed" {
		t.Fatal("safe source did not recover the original comparison")
	}
	runProject(t, 0, approvalArgs(t, key, "--keep", "incoming")...)
	if after := runRefresh(t); len(after.Conflicts) != 0 || privateVersion(t, id).Content != "safe edit" {
		t.Fatal("approved change did not clear the queue")
	}
}
