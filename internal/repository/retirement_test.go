package repository_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRetirementMarker(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			db := open(t, driver)
			text := "Old decision " + uuid.NewString()
			id := models.StableID("command", models.Scope{}, strings.ToLower(text))
			n := models.Memory{Entry: models.Entry{
				ID: id, Kind: models.Note, Path: "personal/notes/" + id + ".md",
				Source: models.Origin{Tool: "codex", Format: "cairn-command"}, Revision: 1, Updated: time.Now().UTC(),
			}, Content: text}
			h := repository.History{Channel: repository.ReviewedFilePrefix + "command", Root: "command", ID: id}
			c := service.Comparison{Change: &service.Change{Memory: n}, Next: service.Agreement{Accepted: id}}
			if err := db.CommitComparison(ctx, h, c); err != nil {
				t.Fatal(err)
			}
			m, err := db.RetirementMarker(ctx, n)
			if err != nil || !service.MatchesRetirement(m, n) {
				t.Fatal("legacy command agreement blocked retirement", err)
			}
			h.Channel = "claude"
			c.Change, c.Local = nil, n
			if err = db.CommitComparison(ctx, h, c); err != nil {
				t.Fatal(err)
			}
			if _, err = db.RetirementMarker(ctx, n); err == nil {
				t.Fatal("ignored an invalid ordinary agreement")
			}
		})
	}
}

func TestRetire(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkRetire(t, open(t, driver))
		})
	}
}

func checkRetire(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	svc := service.NewMemories(db)
	n, err := svc.Add(ctx, models.Scope{}, "First choice")
	if err != nil {
		t.Fatal(err)
	}
	m, err := db.RetirementMarker(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	next, err := svc.Update(ctx, n.ID, n.Revision, "Second choice")
	if err != nil {
		t.Fatal(err)
	}
	if db.Retire(ctx, repository.Retirement{Marker: m}, n, false) == nil {
		t.Fatal("a stale retirement deleted the edit")
	}
	m, err = db.RetirementMarker(ctx, next)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Retire(ctx, repository.Retirement{Marker: m}, next, false); err != nil {
		t.Fatal(err)
	}
	if err = db.Save(ctx, []service.Change{{Memory: n}}); err == nil {
		t.Fatal("a stale save revived the retired ID")
	}
	if err = db.RestoreMemories(ctx, []service.Change{{Memory: next}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Get(ctx, n.ID); err == nil {
		t.Fatal("a backup revived the retired ID")
	}
}

func TestClearRetiredHistory(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := open(t, "sqlite")
	svc := service.NewMemories(db)
	old, err := svc.Add(ctx, models.Scope{}, "Old decision")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, stream := range []string{"", "team/library"} {
		_, err = db.DB.ExecContext(ctx, `INSERT INTO cairn_revisions (stream,id,version,recorded,reason,payload)
			VALUES ($1,$2,1,'','Upgrade',$3) ON CONFLICT DO NOTHING`, stream, old.ID, string(raw))
		if err != nil {
			t.Fatal(err)
		}
	}
	n, err := svc.Update(ctx, old.ID, 1, "Current")
	if err != nil {
		t.Fatal(err)
	}
	m, err := db.RetirementMarker(ctx, n)
	if err != nil || !service.MatchesRetirement(m, old) {
		t.Fatal("missing prior revision", err)
	}
	if err = db.Retire(ctx, repository.Retirement{Marker: m}, n, false); err != nil {
		t.Fatal(err)
	}
	if err = db.ClearRetiredHistory(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err = db.RestoreMemories(ctx, []service.Change{{Memory: old}}, nil); err != nil {
		t.Fatal(err)
	}
	old.Content = "Independent edit"
	if err = db.RestoreMemories(ctx, []service.Change{{Memory: old}}, nil); err == nil {
		t.Fatal("ignored an independent edit")
	}
	var stream string
	var count int
	if err = db.DB.QueryRowContext(ctx, "SELECT MIN(stream),COUNT(*) FROM cairn_revisions WHERE id=$1", n.ID).
		Scan(&stream, &count); err != nil || count != 1 ||
		stream != "team/library" {
		t.Fatal("cleared the wrong history", err)
	}
}

func TestRestoreMemories(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			db := open(t, driver)
			ctx := t.Context()
			m := models.Retirement{
				ID: uuid.NewString(), ScopeID: models.StableID("retired", models.Scope{}, ""),
				Revision: 1, Fingerprints: []string{strings.Repeat("a", 64)},
			}
			r := repository.Retirement{Marker: m, Pending: "active", ManagedPath: "choice.md", ManagedHash: "digest"}
			if err := db.Retire(ctx, r, models.Memory{}, false); err != nil {
				t.Fatal(err)
			}
			later := m
			later.Revision = 2
			later.Fingerprints = []string{strings.Repeat("b", 64)}
			if err := db.RestoreMemories(ctx, nil, []models.Retirement{later}); err != nil {
				t.Fatal(err)
			}
			if err := db.FinishRetirement(ctx, r); err == nil {
				t.Fatal("a stale publication cleared pending cleanup")
			}
			later.ScopeID = models.StableID("retired", models.Scope{Project: "other"}, "")
			if err := db.RestoreMemories(ctx, nil, []models.Retirement{later}); err == nil {
				t.Fatal("merged a different scope")
			}
			records, err := db.Retirements(ctx)
			r.Marker.Revision = 2
			r.Marker.Fingerprints = append(r.Marker.Fingerprints, later.Fingerprints...)
			if err != nil || !reflect.DeepEqual(records[m.ID], r) {
				t.Fatal(records[m.ID], err)
			}
		})
	}
}

func TestRestoreMemoriesPaths(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			scope := models.Scope{Project: uuid.NewString()}
			root := scope.Prefix() + "/notes/"
			original := models.Memory{Entry: models.Entry{
				ID: uuid.NewString(), Kind: models.Note, Scope: scope, Path: root + "saved/café.md",
				Source: models.Origin{Tool: "codex", Format: "markdown"}, Revision: 1, Updated: time.Now().UTC(),
			}, Content: "First decision"}
			if err := db.RestoreMemories(ctx, []service.Change{{Memory: original}}, nil); err != nil {
				t.Fatal(err)
			}
			other, clash := original, original
			other.ID, other.Path = uuid.NewString(), root+"other.md"
			clash.ID, clash.Source.Tool, clash.Content = uuid.NewString(), "claude", "Second decision"
			for _, name := range []string{
				original.Path, original.Path + "/nested.md", root + "saved",
				root + "SAVED/café.md", root + "saved/cafe\u0301.md",
			} {
				clash.Path = name
				err := db.RestoreMemories(ctx, []service.Change{{Memory: other}, {Memory: clash}}, nil)
				if !errors.Is(err, repository.ErrRestorePath) {
					t.Fatal("accepted overlapping path", name, err)
				}
				got, err := db.List(ctx, scope)
				if err != nil || !reflect.DeepEqual(got, []models.Memory{original}) {
					t.Fatal("partial restore", err)
				}
			}
			clash.Path = root + "Other.md"
			if err := db.RestoreMemories(ctx, []service.Change{{Memory: other}, {Memory: clash}}, nil); err != nil {
				t.Fatal("clean retry", err)
			}
		})
	}
}

func TestRestoreMemoriesDeleted(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			svc := service.NewMemories(db)
			n, err := svc.Add(ctx, models.Scope{}, "First choice")
			if err != nil {
				t.Fatal(err)
			}
			if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
				t.Fatal(err)
			}
			other := n
			other.ID = uuid.NewString()
			other.Path = "personal/notes/" + other.ID + ".md"
			batch := []service.Change{{Memory: other}, {Memory: n}}
			err = db.RestoreMemories(ctx, batch, nil)
			if !errors.Is(err, repository.ErrDeletedMemory) {
				t.Fatal("restored a deleted note", err)
			}
			if _, err = db.Get(ctx, other.ID); err == nil {
				t.Fatal("partially restored a rejected backup")
			}
			if err = db.RecordBaseline(ctx, t.TempDir(), other); err != nil {
				t.Fatal(err)
			}
			err = db.RestoreMemories(ctx, batch[:1], nil)
			if !errors.Is(err, repository.ErrDeletedMemory) {
				t.Fatal("ignored a legacy deletion", err)
			}
		})
	}
}

func TestRetireConcurrent(t *testing.T) {
	t.Parallel()
	db := open(t, "postgres")
	ctx := t.Context()
	svc := service.NewMemories(db)
	for range 12 {
		n, err := svc.Add(ctx, models.Scope{}, "Pending import")
		if err != nil {
			t.Fatal(err)
		}
		m, err := db.RetirementMarker(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
			t.Fatal(err)
		}
		saved := make(chan error, 1)
		go func() {
			saved <- db.Save(ctx, []service.Change{{Memory: n}})
		}()
		retireErr := db.Retire(ctx, repository.Retirement{Marker: m}, models.Memory{}, false)
		saveErr := <-saved
		if (saveErr == nil) == (retireErr == nil) {
			t.Fatalf("expected one successful writer, insert %v, retire %v", saveErr, retireErr)
		}
	}
}
