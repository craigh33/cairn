package service_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func syncNote() models.Memory {
	entry := noteCandidate("alpha").Entry
	entry.Source = models.Origin{Tool: "claude", Format: "auto-memory"}
	entry.Extensions = map[string]string{"native.path": "memory/alpha.md"}
	return models.Memory{Entry: entry, Content: "Initial topic"}
}

func fingerprint(t *testing.T, n models.Memory) string {
	t.Helper()
	digest, err := service.Fingerprint(n)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestReconcileRoundTrip(t *testing.T) {
	t.Parallel()
	for _, native := range []bool{false, true} {
		incoming := syncNote()
		if !native {
			incoming.Revision = 1
			incoming.Updated = time.Now().UTC()
		}
		first, err := service.Reconcile(incoming, models.Memory{}, "")
		if err != nil || first == nil || first.Expected != 0 || first.Memory.Revision != 1 {
			t.Fatalf("initial import: %v, %v", first, err)
		}
		current := first.Memory
		before := fingerprint(t, current)
		if repeat, err := service.Reconcile(incoming, current, before); err != nil || repeat != nil {
			t.Fatal("repeat changed note", err)
		}
		incoming.Content = "Revised topic"
		if !native {
			incoming.Revision++
			incoming.Updated = time.Now().UTC()
		}
		next, err := service.Reconcile(incoming, current, before)
		if err != nil || next == nil || next.Expected != 1 || next.Memory.Revision != 2 ||
			next.Memory.Content != incoming.Content {
			t.Fatal("source refresh failed", err)
		}
		if !native && !next.Memory.Updated.Equal(incoming.Updated) {
			t.Fatal("portable timestamp lost")
		}
		if repeat, err := service.Reconcile(
			incoming,
			next.Memory,
			fingerprint(t, next.Memory),
		); err != nil ||
			repeat != nil {
			t.Fatal("repeated update changed note", err)
		}
	}
}

func TestReconcileProtectsLocalState(t *testing.T) {
	t.Parallel()
	original := syncNote()
	original.Revision, original.Updated = 1, time.Now().UTC()
	base := fingerprint(t, original)
	incoming := syncNote()
	incoming.Content = "Changed upstream"
	local := original
	local.Revision++
	local.Content = "Private edit"
	maxed := original
	maxed.Revision = math.MaxInt64
	temporary := original
	temporary.Expiry = &models.Expiry{At: "2031-02-01T15:00:00Z"}
	for name, test := range map[string]struct {
		source, current models.Memory
		baseline        string
	}{
		"unknown origin":    {incoming, original, ""},
		"both edited":       {incoming, local, base},
		"local edit":        {syncNote(), local, base},
		"local deletion":    {incoming, models.Memory{}, base},
		"expiry removed":    {incoming, temporary, fingerprint(t, temporary)},
		"stale portable":    {original, local, fingerprint(t, local)},
		"revision overflow": {incoming, maxed, fingerprint(t, maxed)},
	} {
		change, err := service.Reconcile(test.source, test.current, test.baseline)
		if change != nil || !errors.Is(err, service.ErrSyncConflict) {
			t.Errorf("%s: expected protected conflict, got %v", name, err)
		}
	}
}

func TestReconcileRejectsChangedRestrictions(t *testing.T) {
	t.Parallel()
	original := syncNote()
	original.Revision, original.Updated = 1, time.Now().UTC()
	base := fingerprint(t, original)
	for name, edit := range map[string]func(*models.Memory){
		"id":          func(n *models.Memory) { n.ID = "other" },
		"path":        func(n *models.Memory) { n.Path = "personal/notes/other.md" },
		"native path": func(n *models.Memory) { n.Extensions["native.path"] = "memory/other.md" },
		"scope":       func(n *models.Memory) { n.Scope.Project = "demo"; n.Path = "projects/demo/notes/alpha.md" },
		"tool":        func(n *models.Memory) { n.Source.Tool = "kiro" },
		"targets":     func(n *models.Memory) { n.Targets = []string{"claude"} },
	} {
		source := syncNote()
		source.Revision, source.Updated = original.Revision+1, original.Updated
		edit(&source)
		change, err := service.Reconcile(source, original, base)
		if change != nil || !errors.Is(err, service.ErrSyncConflict) {
			t.Errorf("%s: change in restrictions was not protected: %v", name, err)
		}
	}
}

func TestReconcileEarlierExpiry(t *testing.T) {
	t.Parallel()
	current := syncNote()
	current.Revision, current.Updated = 2, time.Now().UTC()
	current.Expiry = &models.Expiry{At: "2035-01-01T00:00:00Z"}
	base := fingerprint(t, current)
	incoming := current
	incoming.Expiry = &models.Expiry{At: "2034-01-01T00:00:00Z"}
	if _, err := service.Reconcile(incoming, current, base); !errors.Is(err, service.ErrSyncConflict) {
		t.Fatal("stale revision changed expiry", err)
	}
	incoming.Revision++
	if _, err := service.Reconcile(incoming, current, ""); !errors.Is(err, service.ErrSyncConflict) {
		t.Fatal("unknown source changed expiry", err)
	}
	c, err := service.Reconcile(incoming, current, base)
	if err != nil || c == nil || c.Memory.Expiry == nil || *c.Memory.Expiry != *incoming.Expiry {
		t.Fatal("earlier deadline not applied", err)
	}
}

func TestReconcileSkipsInvalidCandidates(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*models.Memory){
		"secret":        func(n *models.Memory) { n.Content = "password: example" },
		"binary":        func(n *models.Memory) { n.Content = "binary\x00fixture" },
		"malformed":     func(n *models.Memory) { n.Content = "\xff" },
		"empty":         func(n *models.Memory) { n.Content = " " },
		"hidden":        func(n *models.Memory) { n.Extensions["native.path"] = "memory/.env.md" },
		"active":        func(n *models.Memory) { n.Activation = "always" },
		"missing clock": func(n *models.Memory) { n.Revision = 1 },
	} {
		source := syncNote()
		edit(&source)
		change, err := service.Reconcile(source, models.Memory{}, "")
		if change != nil || err == nil || errors.Is(err, service.ErrSyncConflict) {
			t.Errorf("%s: unsafe candidate offered for import or review", name)
		}
	}
}
