package modules_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPublicationModeChange(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("executable file modes unavailable")
	}
	source, err := modules.Check(t.Context(), fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	p := modules.Publication{Dir: t.TempDir(), ID: "review", Entries: source.Modules[1].Entries[1:]}
	publish(t, p)
	for _, executable := range []bool{true, false} {
		p.Entries[0].Files[1].Executable = executable
		publish(t, p)
		got, err := modules.Check(t.Context(), p.Dir)
		if err != nil || len(got.Modules) != 1 || len(got.Modules[0].Entries) != 1 {
			t.Fatal("invalid published skill", got, err)
		}
		if got.Modules[0].Entries[0].Files[1].Executable != executable {
			t.Fatal("did not publish changed executable bit")
		}
	}
}

func publish(t *testing.T, p modules.Publication) {
	t.Helper()
	d, err := p.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err = d.Apply(t.Context(), d.Code); err != nil {
		t.Fatal(err)
	}
}

func TestPublication(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "team")
	p := modules.Publication{Dir: dir, ID: "team"}
	publish(t, p)
	s, err := modules.Check(t.Context(), fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	q := modules.Publication{Dir: dir, ID: "migration", Entries: s.Modules[1].Entries}
	publish(t, q)
	first, err := modules.Check(t.Context(), dir)
	if err != nil || len(first.Modules) != 2 || len(first.Modules[1].Entries) != 2 {
		t.Fatal(first, err)
	}
	publish(t, q)
	second, err := modules.Check(t.Context(), dir)
	if err != nil || first.Commit != second.Commit {
		t.Fatal("repeated export changed files", err)
	}
	name := filepath.Join(dir, "modules/migration/memories/decision.md")
	replace(t, name, "Add", "Create")
	if second, err = modules.Check(t.Context(), dir); err != nil || len(second.Modules[1].Warnings) != 1 {
		t.Fatal("stale revision", err)
	}
	q.Entries = nil
	q.Repair = true
	publish(t, q)
	third, err := modules.Check(t.Context(), dir)
	if err != nil || third.Modules[1].Entries[0].Revision != 2 || third.Modules[1].Entries[1].Revision != 1 {
		t.Fatal("wrong revision", err)
	}
	q.Remove = []string{"decision"}
	publish(t, q)
	if _, err = os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("retained removed file")
	}
}

func TestPublicationRemove(t *testing.T) {
	t.Parallel()
	source, err := modules.Check(t.Context(), fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		files int
	}{{"single", 1}, {"nested", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			skill := source.Modules[1].Entries[1]
			if tc.files == 1 {
				skill.Files = []models.File{
					{
						Path: "SKILL.md",
						Data: []byte(
							"---\nname: check-migrations\ndescription: Check the proposed migration.\n---\nCheck it.\n",
						),
					},
				}
			}
			p := modules.Publication{Dir: t.TempDir(), ID: "review", Entries: []models.Artifact{skill}}
			remove := modules.Publication{Dir: p.Dir, ID: p.ID, Remove: []string{skill.ID}}
			publish(t, p)
			publish(t, remove)
			publish(t, p)
			got, err := modules.Check(t.Context(), p.Dir)
			if err != nil || len(got.Modules) != 1 || len(got.Modules[0].Entries) != 1 ||
				len(got.Modules[0].Entries[0].Files) != tc.files {
				t.Fatal("incomplete skill", got, err)
			}
			publish(t, remove)
			name := filepath.Join(p.Dir, "modules/review", skill.Path, "personal.md")
			if err = os.WriteFile(name, []byte("private"), 0o600); err != nil {
				t.Fatal(err)
			}
			if draft, issue := p.Prepare(t.Context()); issue == nil {
				draft.Close()
				t.Fatal("accepted an occupied destination")
			}
			if data, readErr := os.ReadFile(name); readErr != nil || string(data) != "private" {
				t.Fatal("changed a personal file", readErr)
			}
		})
	}
}

func TestPublicationRevisions(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	before, err := modules.Check(t.Context(), dir)
	if err != nil || len(before.Modules) != 3 || len(before.Modules[1].Entries) != 2 {
		t.Fatal(before, err)
	}
	module := before.Modules[1]
	p := modules.Publication{Dir: dir, ID: module.ID, Entries: module.Entries[:1]}
	publish(t, p)
	after, err := modules.Check(t.Context(), dir)
	if err != nil || len(after.Modules) != 3 || len(after.Modules[1].Entries) != 2 {
		t.Fatal(after, err)
	}
	for i, old := range module.Entries {
		got := after.Modules[1].Entries[i]
		if got.ID != old.ID || got.Revision != old.Revision || !got.Updated.Equal(old.Updated) {
			t.Fatal("changed an untouched entry", got.ID, got.Revision, got.Updated)
		}
	}
	replace(t, filepath.Join(dir, module.Path, module.Entries[0].Path), "Add", "Create")
	p.Entries = nil
	if draft, issue := p.Prepare(t.Context()); issue == nil {
		draft.Close()
		t.Fatal("missed manual edit")
	}
}

func TestDraftApply(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	p := modules.Publication{Dir: dir, ID: "onboarding", Name: "First day"}
	d, err := p.Prepare(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err = d.Apply(t.Context(), "wrong"); err == nil {
		t.Fatal("accepted stale review")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = d.Apply(ctx, d.Code); err == nil {
		t.Fatal("accepted cancelled review")
	}
	replace(t, filepath.Join(dir, "modules/onboarding/memories/decision.md"), "local", "temporary")
	if err = d.Apply(t.Context(), d.Code); err == nil {
		t.Fatal("accepted edited file")
	}
	p.Entries = []models.Artifact{
		{
			Entry: models.Entry{
				ID:     "entry",
				Kind:   models.Note,
				Path:   "memories/decision.md",
				Source: models.Origin{Tool: "manual", Format: "markdown"},
			},
			Files: []models.File{{Path: "decision.md", Data: []byte("new")}},
		},
	}
	if _, err = p.Prepare(t.Context()); err == nil {
		t.Fatal("accepted path collision")
	}
	p.Entries[0].Path = "memories/new.md"
	p.Entries[0].Files[0].Data = []byte("password=sanitised")
	if _, err = p.Prepare(t.Context()); err == nil {
		t.Fatal("accepted sensitive content")
	}
}
