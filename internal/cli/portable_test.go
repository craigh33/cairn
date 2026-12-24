package cli_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

func portableStore(t *testing.T) (config.Settings, *repository.Notes) {
	t.Helper()
	privateHome(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), prefs.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.DB.Close(); err != nil {
			t.Error(err)
		}
	})
	return prefs, db
}

func TestPortableSync(t *testing.T) {
	prefs, db := portableStore(t)
	ctx, root := t.Context(), prefs.Config.Root
	memories := service.NewMemories(db)
	personal, err := memories.Add(ctx, models.Scope{}, "Keep changes focused")
	if err != nil {
		t.Fatal(err)
	}
	project, err := memories.Add(ctx, models.Scope{Project: "garden"}, "Test the project")
	if err != nil {
		t.Fatal(err)
	}
	p, err := cli.PreparePortableSync(ctx, prefs, db, nil)
	if err != nil || len(p.Notes) != 2 || p.Changed != 2 || p.Skipped != 0 {
		t.Fatal("expected both notes in the preview", err)
	}
	if _, err = os.Stat(filepath.Join(root, "cairn.json")); !os.IsNotExist(err) {
		t.Fatal("preview wrote a manifest")
	}
	if err = p.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, n := range []models.Memory{personal, project} {
		digest, digestErr := service.Fingerprint(n)
		baseline, readErr := db.Baseline(ctx, root, n.ID)
		if digestErr != nil || readErr != nil || baseline != digest {
			t.Fatal("portable baseline missing", digestErr, readErr)
		}
	}
	project, err = memories.Update(ctx, project.ID, project.Revision, "Test all modules")
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []int{1, 0} {
		p, err = cli.PreparePortableSync(ctx, prefs, db, nil)
		if err != nil || len(p.Notes) != 2 || p.Changed != changed || p.Skipped != 0 {
			t.Fatal("expected current and revised notes", err)
		}
		if err = p.Apply(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	copies := (cli.Workspace{Root: root}).PortableCopies(ctx, []models.Memory{personal, project})
	if copies[personal.ID] != cli.CopyCurrent || copies[project.ID] != cli.CopyCurrent {
		t.Fatal("copies did not preserve the complete private records")
	}
}

func TestPortableSyncExclusions(t *testing.T) {
	prefs, db := portableStore(t)
	ctx, root := t.Context(), prefs.Config.Root
	var changes []service.Change
	for _, id := range []string{"ok", "vault", "target", "directory", "conflict", "secret", "metadata", "native", "binary"} {
		n := models.Memory{Entry: models.Entry{
			ID: id, Kind: models.Note, Revision: 1, Updated: time.Now().UTC(),
			Source: models.Origin{Tool: "cairn", Format: "markdown"},
		}, Content: "Review"}
		switch id {
		case "vault":
			n.Source.Tool = obsidian.Tool
		case "target":
			n.Targets = []string{"claude"}
		case "directory":
			n.Scope = models.Scope{Project: "garden", Directory: "src"}
		case "secret":
			n.Content = "token=SYNTHETIC_PRIVATE"
		case "metadata":
			n.Extensions = map[string]string{"private.token": "SYNTHETIC_PRIVATE"}
		case "native":
			n.Extensions = map[string]string{"native.path": ".env"}
		case "binary":
			n.Content += "\x00"
		}
		n.Path = n.Scope.Prefix() + "/notes/" + id + ".md"
		changes = append(changes, service.Change{Memory: n})
	}
	if err := db.Save(ctx, changes); err != nil {
		t.Fatal(err)
	}
	p, err := cli.PreparePortableSync(ctx, prefs, db, []string{"conflict"})
	if err != nil || len(p.Notes) != 1 || p.Notes[0].ID != "ok" || p.Skipped != len(changes)-1 {
		t.Fatal("unexpected portable selection", err)
	}
	if err = p.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	m, _, err := dotfiles.Load(filesystem.NewPlan(root))
	if err != nil || len(m.Entries) != 1 || m.Entries[0].ID != "ok" {
		t.Fatal("an excluded note was shared", err)
	}
}

func publishedNote(t *testing.T, prefs config.Settings, db *repository.Notes) models.Memory {
	t.Helper()
	ctx := t.Context()
	a, err := service.NewMemories(db).Add(ctx, models.Scope{}, "Keep this copy")
	if err != nil {
		t.Fatal(err)
	}
	p, err := cli.PreparePortableSync(ctx, prefs, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestPortableSyncRemoved(t *testing.T) {
	prefs, db := portableStore(t)
	ctx, root := t.Context(), prefs.Config.Root
	n := publishedNote(t, prefs, db)
	if err := os.Remove(filepath.Join(root, n.Path)); err != nil {
		t.Fatal(err)
	}
	write(t, root, "cairn.json", `{"version":1,"entries":[]}`)
	if _, err := service.NewMemories(db).Add(ctx, models.Scope{}, "Independent note"); err != nil {
		t.Fatal(err)
	}
	p, err := cli.PreparePortableSync(ctx, prefs, db, nil)
	if err != nil || p.Skipped != 1 || p.Changed != 1 || len(p.Notes) != 1 || p.Notes[0].ID == n.ID {
		t.Fatal("expected only the independent note", err)
	}
	if err = p.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, n.Path)); !os.IsNotExist(err) {
		t.Fatal("recreated a removed copy")
	}
}

func TestPortableSyncDrift(t *testing.T) {
	for _, change := range []string{"edited", "deleted", "manifest", "copy", "baseline"} {
		t.Run(change, func(t *testing.T) {
			prefs, db := portableStore(t)
			ctx, root := t.Context(), prefs.Config.Root
			memories := service.NewMemories(db)
			a := publishedNote(t, prefs, db)
			b, err := memories.Add(ctx, models.Scope{}, "New private note")
			if err != nil {
				t.Fatal(err)
			}
			p, err := cli.PreparePortableSync(ctx, prefs, db, nil)
			if err != nil || p.Changed != 1 {
				t.Fatal("missing pending write", err)
			}
			switch change {
			case "edited":
				_, err = memories.Update(ctx, a.ID, a.Revision, "Private edit")
			case "deleted":
				err = db.Delete(ctx, a.ID, a.Revision)
			case "manifest":
				write(t, root, "cairn.json", "changed")
			case "copy":
				write(t, root, a.Path, "changed")
			case "baseline":
				err = db.RecordBaseline(ctx, root, b)
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Apply(ctx, db) == nil {
				t.Fatal("accepted a stale selection")
			}
			if _, err = os.Stat(filepath.Join(root, b.Path)); !os.IsNotExist(err) {
				t.Fatal("wrote another note before checking the batch")
			}
		})
	}
}

func TestPortableSyncRetirementDrift(t *testing.T) {
	prefs, db := portableStore(t)
	ctx := t.Context()
	svc := service.NewMemories(db)
	n, err := svc.Add(ctx, models.Scope{}, "Retired")
	if err != nil {
		t.Fatal(err)
	}
	m, err := db.RetirementMarker(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.RestoreMemories(ctx, nil, []models.Retirement{m}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Add(ctx, models.Scope{}, "New note"); err != nil {
		t.Fatal(err)
	}
	p, err := cli.PreparePortableSync(ctx, prefs, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Revision++
	if err = db.RestoreMemories(ctx, nil, []models.Retirement{m}); err != nil {
		t.Fatal(err)
	}
	if p.Apply(ctx, db) == nil {
		t.Fatal("published a stale retirement")
	}
	if _, err = os.Stat(filepath.Join(prefs.Config.Root, "cairn.json")); !os.IsNotExist(err) {
		t.Fatal("wrote another note before checking retirements")
	}
}
