package repository_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestAgreementTransaction(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkAgreementTransaction(t, open(t, driver))
		})
	}
}

func TestCommitComparison(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			n, err := service.NewMemories(db).Add(ctx, models.Scope{Project: uuid.NewString()}, "initial")
			if err != nil {
				t.Fatal(err)
			}
			h := repository.History{Channel: repository.PortableSource, Root: t.TempDir(), ID: n.ID}
			c, err := service.CompareMemory(n, models.Memory{}, h.Agreement, "")
			if err != nil || c.Change == nil {
				t.Fatal(err)
			}
			if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
				t.Fatal(err)
			}
			if db.CommitComparison(ctx, h, c) == nil {
				t.Fatal("new checkout ignored a concurrent deletion")
			}
			command := repository.History{Channel: repository.CommandSource, Root: "command", ID: n.ID}
			if db.CommitComparison(ctx, command, c) == nil {
				t.Fatal("remember ignored a concurrent deletion")
			}
			if _, err = db.Get(ctx, n.ID); err == nil {
				t.Fatal("stale comparison restored the note")
			}
		})
	}
}

func TestPortablePullScope(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db, root := t.Context(), open(t, driver), t.TempDir()
			scope := models.Scope{Project: "garden-" + uuid.NewString(), Directory: "src"}
			n, err := service.NewMemories(db).Add(ctx, scope, "local")
			if err != nil {
				t.Fatal(err)
			}
			samePath := n
			samePath.ID, samePath.Scope.Directory = uuid.NewString(), "docs"
			if db.PullPortable(ctx, root, samePath, "") == nil {
				t.Fatal("accepted another ID at the same portable path")
			}
			samePath.Scope.Project = strings.ToUpper(scope.Project)
			samePath.Path = strings.Replace(n.Path, scope.Project, samePath.Scope.Project, 1)
			if db.PullPortable(ctx, root, samePath, "") == nil {
				t.Fatal("accepted an alias under a different project spelling")
			}
			sameID := n
			sameID.Scope, sameID.Path = models.Scope{}, "personal/notes/alpha.md"
			if db.PullPortable(ctx, root, sameID, "") == nil {
				t.Fatal("accepted the same ID in another scope")
			}
			if err = db.PullPortable(ctx, root, n, ""); err != nil {
				t.Fatal(err)
			}
			if h := sourceHistory(t, db, n.ID); h.Root != root || h.Version != 1 {
				t.Fatal("missing agreement after convergence")
			}
		})
	}
}

func TestPortablePullAfterLibraryMove(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkPortablePullAfterLibraryMove(t, open(t, driver))
		})
	}
}

func checkPortablePullAfterLibraryMove(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	root, moved := t.TempDir(), t.TempDir()
	scope := models.Scope{Project: uuid.NewString()}
	n, err := service.NewMemories(db).Add(ctx, scope, "initial")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmPortable(ctx, root, n); err != nil {
		t.Fatal(err)
	}
	if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
		t.Fatal(err)
	}
	changed := n
	changed.Revision++
	changed.Content = "changed in the moved library"
	for _, incoming := range []models.Memory{n, changed} {
		err = db.PullPortable(ctx, moved, incoming, "")
		if err == nil || err.Error() != "local note was deleted, review before restoring" {
			t.Errorf("pull revision %d should require review, got %v", incoming.Revision, err)
		}
	}
	if notes, err := db.List(ctx, scope); err != nil || len(notes) != 0 {
		t.Fatal("pull restored a deleted note", err)
	}
	if digest, err := db.Baseline(ctx, moved, n.ID); err != nil || digest != "" {
		t.Fatal("pull recorded a baseline for the moved library", err)
	}
	if h := sourceHistory(t, db, n.ID); h.Root != root || h.Agreement.Deleted != n.Revision {
		t.Fatal("pull changed the original deletion")
	}
}

func TestPortableDeletions(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkPortableDeletions(t, open(t, driver))
		})
	}
}

func checkPortableDeletions(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	n, err := service.NewMemories(db).Add(ctx, models.Scope{Project: uuid.NewString()}, "private")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmVaultAgreement(ctx, t.TempDir(), n); err != nil {
		t.Fatal(err)
	}
	n, err = service.NewMemories(db).Update(ctx, n.ID, n.Revision, "edited")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Delete(ctx, n.ID, n.Revision); err != nil {
		t.Fatal(err)
	}
	deleted, err := db.PortableDeletions(ctx, n.ID)
	if err != nil || deleted[n.ID].Revision != n.Revision || len(deleted[n.ID].Fingerprints) != 0 {
		t.Fatal("expected a local deletion without the vault fingerprint", err)
	}
	if err = db.RecordBaseline(ctx, t.TempDir(), n); err != nil {
		t.Fatal(err)
	}
	deleted, err = db.PortableDeletions(ctx, "")
	if err != nil || deleted[n.ID].Revision != n.Revision || len(deleted[n.ID].Fingerprints) != 1 {
		t.Fatal("expected one legacy portable fingerprint", err)
	}
	if err = db.Save(ctx, []service.Change{{Memory: n}}); err != nil {
		t.Fatal(err)
	}
	if deleted, e := db.PortableDeletions(ctx, n.ID); e != nil || len(deleted) != 0 {
		t.Fatal("a restored note still counted as deleted", e)
	}
}

func checkAgreementTransaction(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx, root := t.Context(), t.TempDir()
	svc := service.NewMemories(db)
	n, err := svc.Add(ctx, models.Scope{}, "initial")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmPortable(ctx, root, n); err != nil {
		t.Fatal(err)
	}
	h := sourceHistory(t, db, n.ID)
	src := n
	src.Revision++
	src.Content = "changed"
	c, err := service.CompareMemory(src, n, h.Agreement, "")
	if err != nil || c.Change == nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, n.ID, n.Revision, "concurrent"); err != nil {
		t.Fatal(err)
	}
	if db.CommitComparison(ctx, h, c) == nil {
		t.Fatal("lost concurrent edit")
	}
	if after := sourceHistory(
		t,
		db,
		n.ID,
	); after.Version != h.Version ||
		after.Agreement.Accepted != h.Agreement.Accepted {
		t.Fatal("baseline advanced after rollback")
	}
	if err = db.Delete(ctx, n.ID, 2); err != nil {
		t.Fatal(err)
	}
	if db.CommitComparison(ctx, h, c) == nil {
		t.Fatal("stale history accepted")
	}
	deleted := sourceHistory(t, db, n.ID)
	if deleted.Agreement.Deleted != 2 || deleted.Agreement.Base.Content != "" {
		t.Fatal("retained deleted text or lost revision")
	}
	roots, err := db.SourceRoots(ctx, repository.PortableSource)
	if live, ok := roots[root]; err != nil || !ok || live {
		t.Fatal("expected a retired source", err)
	}
}

func sourceHistory(t *testing.T, db *repository.Notes, id string) repository.History {
	t.Helper()
	list, err := db.SourceHistories(t.Context(), repository.PortableSource, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Fatal("expected one portable comparison")
	}
	return list[0]
}

func TestRefreshHistories(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkRefreshHistories(t, open(t, driver))
		})
	}
}

func checkRefreshHistories(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx, root := t.Context(), t.TempDir()
	svc := service.NewMemories(db)
	add := func(scope models.Scope) string {
		t.Helper()
		n, err := svc.Add(ctx, scope, "project decision")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.ConfirmPortable(ctx, root, n); err != nil {
			t.Fatal(err)
		}
		return n.ID
	}
	scope := models.Scope{Project: uuid.NewString()}
	active, deleted := add(scope), add(scope)
	other := add(models.Scope{Project: uuid.NewString()})
	nested := add(models.Scope{Project: scope.Project, Directory: "tools"})
	if err := db.Delete(ctx, deleted, 1); err != nil {
		t.Fatal(err)
	}
	roots, err := db.SourceRoots(ctx, repository.PortableSource)
	if err != nil || !roots[root] {
		t.Fatal("a deleted note hid a live source", err)
	}
	// A reviewed source may share the note's ID with a portable export.
	if _, err := db.DB.ExecContext(ctx, `INSERT INTO cairn_memory_history
 (channel,checkout,id,version,deleted,accepted,payload)
 VALUES($1,$2,$3,1,0,'','invalid')`, repository.ReviewedFilePrefix+"codex", root, active); err != nil {
		t.Fatal(err)
	}
	list, err := db.RefreshHistories(ctx, scope.Project)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]service.Agreement{}
	for _, h := range list {
		if h.Root == root {
			found[h.ID] = h.Agreement
		}
	}
	if len(found) != 2 || found[active].Base.ID != active || found[deleted].Deleted != 1 {
		t.Fatal("project refresh needs its exact scope and deletion fingerprints")
	}
	all, err := db.RefreshHistories(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range all {
		if h.Root == root {
			found[h.ID] = h.Agreement
		}
	}
	if found[other].Base.ID != other || found[nested].Base.ID != nested {
		t.Fatal("full refresh missed other scopes")
	}
}

func TestDeleteHistory(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, db := t.Context(), open(t, driver)
			scope := models.Scope{Project: uuid.NewString()}
			const name = "memory/Plan.md"
			id := models.StableID("claude", scope, name)
			topic := models.Memory{
				Entry: models.Entry{
					ID: id, Scope: scope, Kind: models.Note, Path: scope.Prefix() + "/notes/" + id + ".md",
					Source:     models.Origin{Tool: "claude", Format: "auto-memory"},
					Extensions: map[string]string{"native.path": name},
				},
				Content: "Original",
			}
			h := repository.History{Channel: "claude", Root: t.TempDir(), ID: id}
			c, err := service.CompareMemory(topic, models.Memory{}, h.Agreement, "")
			if err != nil {
				t.Fatal(err)
			}
			if err = db.CommitComparison(ctx, h, c); err != nil {
				t.Fatal(err)
			}
			if err = db.Delete(ctx, id, 1); err != nil {
				t.Fatal(err)
			}
			list, err := db.SourceHistories(ctx, "claude", id)
			if err != nil || len(list) != 1 || list[0].Topic != name || list[0].Agreement.Deleted != 1 ||
				list[0].Agreement.Base.Content != "" || list[0].Agreement.Accepted != c.Next.Accepted {
				t.Fatal("expected only the topic spelling, revision and fingerprint", err)
			}
		})
	}
}
