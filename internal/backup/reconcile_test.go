package backup_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestResumeRemovals(t *testing.T) {
	t.Parallel()
	const manifest = `{"version":1,"entries":[{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":2,"updated":"2026-12-12T00:00:00Z"}]}`
	installed := backup.Inventory{Files: []models.File{
		{Path: "personal/skills/cedar/SKILL.md", Data: []byte("Guide")},
		{Path: "cairn.json", Data: []byte(manifest)},
	}}
	merge, err := backup.Reconcile(installed, installed, nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	asset := models.File{Path: "personal/skills/cedar/assets/old.md", Data: []byte("Original")}
	removals := map[string]string{asset.Path: fmt.Sprintf("%x", sha256.Sum256(asset.Data))}
	local := backup.Inventory{Files: slices.Insert(slices.Clone(installed.Files), 1, asset)}
	if got := backup.ResumeRemovals(local, removals, merge.Agreement); got.Digest() != installed.Digest() {
		t.Fatal("left a reviewed asset in the bundle")
	}
	for _, i := range []int{0, 1} {
		edited := backup.Inventory{Files: slices.Clone(local.Files)}
		edited.Files[i].Data = []byte("Changed")
		before := edited.Digest()
		if got := backup.ResumeRemovals(edited, removals, merge.Agreement); got.Digest() != before {
			t.Fatal("hid an edit to", edited.Files[i].Path)
		}
	}
}

func TestReconcile(t *testing.T) {
	t.Parallel()
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"},{"id":"b","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/b.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	original := backup.Inventory{
		Files: []models.File{
			{Path: "personal/notes/a.md", Data: []byte("A")},
			{Path: "personal/notes/b.md", Data: []byte("B")},
			{Path: "cairn.json", Data: []byte(manifest)},
		},
	}
	start, err := backup.Reconcile(original, backup.Inventory{}, nil, true, nil)
	if err != nil || !slices.Equal(start.Outgoing, []string{"entry/a", "entry/b"}) {
		t.Fatal(start.Outgoing, err)
	}
	one := backup.Inventory{Files: slices.Clone(original.Files)}
	one.Files[0].Data = []byte("New A")
	one.Files[2].Data = []byte(strings.Replace(manifest, `"revision":1`, `"revision":2`, 1))
	two := backup.Inventory{Files: slices.Clone(original.Files)}
	two.Files[1].Data = []byte("New B")
	two.Files[2].Data = []byte(
		strings.Replace(manifest, `"personal/notes/b.md","revision":1`, `"personal/notes/b.md","revision":2`, 1),
	)
	t.Run("independent", func(t *testing.T) {
		t.Parallel()
		m, err := backup.Reconcile(one, two, start.Agreement, false, nil)
		if err != nil || !slices.Equal(m.Incoming, []string{"entry/b"}) ||
			!slices.Equal(m.Outgoing, []string{"entry/a"}) {
			t.Fatal(m.Incoming, m.Outgoing, err)
		}
		if m.Local.Digest() != m.Remote.Digest() ||
			string(m.Remote.Files[0].Data) != "New A" || string(m.Local.Files[1].Data) != "New B" {
			t.Fatal("missing merged notes")
		}
		again, err := backup.Reconcile(m.Local, m.Remote, m.Agreement, false, nil)
		if err != nil || len(again.Outgoing)+len(again.Incoming)+len(again.Pending)+len(m.Pending) != 0 ||
			again.Local.Digest() != m.Local.Digest() {
			t.Fatal("clean run changed files", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		m, err := backup.Reconcile(one, backup.Inventory{}, start.Agreement, false, nil)
		if err != nil || len(m.Pending) != 2 || len(m.Outgoing)+len(m.Incoming) != 0 {
			t.Fatal("implicit deletion", err)
		}
	})
}

func TestPathConflicts(t *testing.T) {
	t.Parallel()
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/café.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	left := backup.Inventory{Files: []models.File{
		{Path: "personal/notes/café.md", Data: []byte("Left")},
		{Path: "cairn.json", Data: []byte(manifest)},
	}}
	for _, name := range []string{"café.md", "Café.md", "cafe\u0301.md", "café.md/nested.md"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			right := backup.Inventory{Files: []models.File{
				{Path: "personal/notes/" + name, Data: []byte("Right")},
				{
					Path: "cairn.json",
					Data: []byte(strings.NewReplacer(`"id":"a"`, `"id":"c"`, "café.md", name).Replace(manifest)),
				},
			}}
			for _, review := range []bool{false, true} {
				m, err := backup.Reconcile(left, right, nil, review, nil)
				if err != nil || !slices.Equal(m.Pending, []string{"entry/a", "entry/c"}) ||
					m.Local.Digest() != left.Digest() || m.Remote.Digest() != right.Digest() {
					t.Fatal("merged overlapping paths", m.Pending, err)
				}
			}
			_, err := backup.Reconcile(left, right, nil, true, map[string]string{"entry/a": "remote"})
			if err == nil || !strings.Contains(err.Error(), "path") {
				t.Fatal("allowed a path conflict to replace another ID", err)
			}
		})
	}
}

func TestReconcileConflict(t *testing.T) {
	t.Parallel()
	const raw = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":2,"updated":"2026-12-12T00:00:00Z"}]}`
	one := backup.Inventory{
		Files: []models.File{
			{Path: "personal/notes/a.md", Data: []byte("New A")},
			{Path: "cairn.json", Data: []byte(raw)},
		},
	}
	other := backup.Inventory{Files: slices.Clone(one.Files)}
	other.Files[0].Data = []byte("Different A")
	m, err := backup.Reconcile(one, other, nil, true, nil)
	if err != nil || !slices.Equal(m.Pending, []string{"entry/a"}) || m.Local.Digest() != one.Digest() ||
		m.Remote.Digest() != other.Digest() {
		t.Fatal("conflict overwritten", err)
	}
	choice := map[string]string{"entry/a": "remote"}
	resolved, err := backup.Reconcile(one, other, m.Agreement, true, choice)
	if err != nil || len(resolved.Pending) > 0 || resolved.Local.Digest() != resolved.Remote.Digest() {
		t.Fatal("resolution did not converge", err)
	}
	if string(resolved.Local.Files[0].Data) != "Different A" ||
		!bytes.Contains(resolved.Remote.Files[1].Data, []byte(`"revision": 3`)) {
		t.Fatal("wrong revision")
	}
	if _, err = backup.Reconcile(resolved.Local, resolved.Remote, resolved.Agreement, true, choice); err == nil {
		t.Fatal("stale choice accepted")
	}
	one.Files = append(one.Files, models.File{Path: "settings.toml", Data: []byte("version=1\n")})
	other.Files = append(other.Files, models.File{Path: "settings.toml", Data: []byte("version=1\ntheme='ocean'\n")})
	retry, err := backup.Reconcile(one, other, nil, true, choice)
	if err != nil || !slices.Equal(retry.Pending, []string{"settings"}) {
		t.Fatal("missing pending settings", err)
	}
	approved := retry.Remote.Digest()
	retry.Remote = other
	if err = retry.Replay(map[string]string{"entry/a": "retired/local"}); err == nil {
		t.Fatal("replayed a retired memory")
	}
	if err = retry.Replay(nil); err != nil || retry.Remote.Digest() != approved {
		t.Fatal("retry changed an unresolved item", err)
	}
}

func TestReconcileRetirement(t *testing.T) {
	t.Parallel()
	note := models.Memory{
		Entry: models.Entry{
			ID:       "topic",
			Source:   models.Origin{Tool: "cairn", Format: "markdown"},
			Kind:     models.Note,
			Path:     "personal/notes/topic.md",
			Updated:  time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
			Revision: 1,
		},
		Content: "Old",
	}
	raw, err := json.Marshal(models.Manifest{Version: 1, Entries: []models.Entry{note.Entry}})
	if err != nil {
		t.Fatal(err)
	}
	old := backup.Inventory{
		Files: []models.File{{Path: note.Path, Data: []byte(note.Content)}, {Path: "cairn.json", Data: raw}},
	}
	hashes, err := service.RetirementFingerprints(note)
	if err != nil {
		t.Fatal(err)
	}
	marker := models.Retirement{
		ID:           note.ID,
		ScopeID:      models.StableID("retired", note.Scope, ""),
		Revision:     1,
		Fingerprints: hashes,
	}
	data, err := json.Marshal(
		models.Manifest{Version: 1, Entries: []models.Entry{}, Retired: []models.Retirement{marker}},
	)
	if err != nil {
		t.Fatal(err)
	}
	retired := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: data}}}
	m, err := backup.Reconcile(old, retired, nil, false, nil)
	if err != nil || len(m.Pending) != 0 || len(m.Local.Files) != 1 ||
		!bytes.Contains(m.Local.Files[0].Data, []byte("retired")) {
		t.Fatal(m.Pending, err)
	}
	old.Files[0].Data = []byte("Independent change")
	m, err = backup.Reconcile(old, retired, nil, false, nil)
	if err != nil || !slices.Equal(m.Pending, []string{"entry/topic"}) {
		t.Fatal(m.Pending, err)
	}
	if _, err = backup.Reconcile(old, retired, nil, true, map[string]string{"entry/topic": "local"}); err == nil {
		t.Fatal("revived a retired ID")
	}
	chosen, err := backup.Reconcile(old, retired, nil, true, map[string]string{"entry/topic": "remote"})
	if err != nil || len(chosen.Pending) > 0 || chosen.Remote.Digest() != chosen.Local.Digest() {
		t.Fatal(err)
	}
	replay, err := backup.Reconcile(old, chosen.Remote, chosen.Agreement, false, nil)
	if err != nil || len(replay.Pending) != 0 || len(replay.Local.Files) != 1 {
		t.Fatal("reviewed copy returned", err)
	}
	missing, err := backup.Reconcile(old, old, chosen.Agreement, true, nil)
	if err != nil || !slices.Equal(missing.Pending, []string{"entry/topic"}) ||
		missing.Agreement["entry/topic"] != chosen.Agreement["entry/topic"] {
		t.Fatal("lost retirement protection", err)
	}
}

func TestReconcileProjects(t *testing.T) {
	t.Parallel()
	const key = "project/garden"
	const note = "personal/notes/topic.md"
	m := models.Manifest{
		Version: 1, Entries: []models.Entry{
			{
				ID:       "topic",
				Kind:     models.Note,
				Source:   models.Origin{Tool: "cairn", Format: "markdown"},
				Path:     note,
				Revision: 1,
				Updated:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		},
		Projects: []models.ProjectIdentity{
			{Project: "garden", Remote: strings.Repeat("b", 64)},
			{Project: "garden", Remote: strings.Repeat("a", 64)},
			{Project: "shop", Remote: strings.Repeat("c", 64)},
		},
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	remote := backup.Inventory{
		Files: []models.File{{Path: note, Data: []byte("New note")}, {Path: "cairn.json", Data: raw}},
	}
	auto, err := backup.Reconcile(backup.Inventory{}, remote, nil, false, nil)
	if err != nil || !slices.Equal(auto.Pending, []string{key, "project/shop"}) ||
		!slices.Equal(auto.Incoming, []string{"entry/topic"}) {
		t.Fatal("unreviewed identity", auto.Pending, auto.Incoming, err)
	}
	review, err := backup.Reconcile(auto.Local, remote, auto.Agreement, true, nil)
	if err != nil || len(review.Pending) > 0 || len(review.Incoming) != 2 {
		t.Fatal("review", err)
	}
	files, err := review.Local.ItemFiles(key)
	if err != nil || len(files) != 1 || bytes.Contains(files["cairn.json"].Data, []byte("shop")) ||
		bytes.Count(files["cairn.json"].Data, []byte("garden")) != 2 {
		t.Fatal("wrong identity diff", err)
	}
	again, err := backup.Reconcile(review.Local, remote, review.Agreement, false, nil)
	if err != nil || len(again.Incoming)+len(again.Outgoing)+len(again.Pending) > 0 {
		t.Fatal("changed an agreed project", err)
	}
}

func TestReconcileExpiry(t *testing.T) {
	t.Parallel()
	const raw = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z","expiry":{"at":"2026-12-20T12:00:00Z"}}]}`
	old := backup.Inventory{
		Files: []models.File{
			{Path: "personal/notes/a.md", Data: []byte("Temporary")},
			{Path: "cairn.json", Data: []byte(raw)},
		},
	}
	start, err := backup.Reconcile(old, old, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	newer := backup.Inventory{Files: slices.Clone(old.Files)}
	newer.Files[1].Data = []byte(
		strings.NewReplacer(`"revision":1`, `"revision":2`, "2026-12-20", "2027-03-12").Replace(raw),
	)
	m, err := backup.Reconcile(old, newer, start.Agreement, false, nil)
	if err != nil || !slices.Equal(m.Pending, []string{"entry/a"}) || m.Local.Digest() != old.Digest() {
		t.Fatal("changed the expiry without review", err)
	}
	if !strings.Contains(newer.Descriptions()["entry/a"], "2027-03-12") {
		t.Fatal("missing reviewed date")
	}
	for _, side := range []string{"local", "remote"} {
		choice := map[string]string{"entry/a": side}
		if _, err = backup.Reconcile(old, newer, nil, true, choice); err == nil {
			t.Fatal("replaced a different expiry")
		}
	}
}

func TestResolveExpiry(t *testing.T) {
	t.Parallel()
	const raw = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z","expiry":{"at":"2030-04-28T18:59:00Z","generation":"first"}}]}`
	left := backup.Inventory{Files: []models.File{
		{Path: "personal/notes/a.md", Data: []byte("Temporary")},
		{Path: "cairn.json", Data: []byte(raw)},
	}}
	for _, side := range []string{"local", "remote"} {
		choice := map[string]string{"entry/a": side}
		right := backup.Inventory{Files: slices.Clone(left.Files)}
		right.Files[1].Data = []byte(strings.Replace(raw, "first", "second", 1))
		resolved, issue := backup.Reconcile(left, right, nil, true, choice)
		if issue != nil || len(resolved.Pending) > 0 || resolved.Local.Digest() != resolved.Remote.Digest() {
			t.Fatal("equal deadline", issue)
		}
		right.Files[1].Data = []byte(strings.Replace(string(right.Files[1].Data), "18:59:00Z", "19:59:00+01:00", 1))
		resolved, issue = backup.Reconcile(left, right, nil, true, choice)
		if issue != nil || len(resolved.Deadlines) != 1 || resolved.Local.Digest() != resolved.Remote.Digest() {
			t.Fatal("equivalent offset", issue)
		}
		different := backup.Inventory{Files: slices.Clone(right.Files)}
		different.Files[1].Data = []byte(strings.Replace(string(right.Files[1].Data), "19:59:00", "19:59:01", 1))
		if _, err := backup.Reconcile(left, different, nil, true, choice); err == nil {
			t.Fatal("changed the deadline")
		}
		right.Files[1].Data = []byte(strings.Replace(string(right.Files[1].Data), "cairn", "codex", 1))
		if _, err := backup.Reconcile(left, right, nil, true, choice); err == nil {
			t.Fatal("replaced a different source")
		}
	}
}

func TestReconcileReview(t *testing.T) {
	t.Parallel()
	const raw = `{"version":2,"entries":[{"id":"b","kind":"skill","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"skills/b","revision":1,"updated":"2026-12-12T00:00:00Z"}],"plugins":[{"id":"team","repo":"team/demo","modules":[{"id":"one","enabled":true}]}]}`
	remote := backup.Inventory{Files: []models.File{
		{Path: "skills/b/SKILL.md", Data: []byte("Guide")},
		{Path: "skills/b/helper", Data: []byte("Example"), Executable: true},
		{Path: "settings.toml", Data: []byte("version=1\n")},
		{Path: "cairn.json", Data: []byte(raw)},
	}}
	preview, err := backup.Reconcile(backup.Inventory{}, remote, nil, false, nil)
	if err != nil || len(preview.Local.Files) != 0 || len(preview.Pending) != 3 {
		t.Fatal(preview.Pending, err)
	}
	approved, err := backup.Reconcile(backup.Inventory{}, remote, nil, true, nil)
	if err != nil || len(approved.Local.Files) != 4 || len(approved.Pending) != 0 ||
		len(approved.Local.References) != 1 {
		t.Fatal(approved.Pending, err)
	}
	remote.Files[1].Executable = false
	m, err := backup.Reconcile(approved.Local, remote, approved.Agreement, false, nil)
	if err != nil || !slices.Equal(m.Pending, []string{"entry/b"}) {
		t.Fatal("mode change bypassed review", err)
	}
	remote.Files = append(remote.Files, models.File{Path: "unrelated.md"})
	if _, err = backup.Reconcile(approved.Local, remote, approved.Agreement, true, nil); err == nil {
		t.Fatal("unowned file included")
	}
}
