package service_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestThreeWayMemory(t *testing.T) {
	t.Parallel()
	source := syncNote()
	first, err := service.CompareMemory(source, models.Memory{}, service.Agreement{}, "")
	if err != nil || first.Change == nil {
		t.Fatal(err)
	}
	local := first.Change.Memory
	local.Revision++
	local.Content = "local edit"
	if c, e := service.CompareMemory(source, local, first.Next, ""); e != nil || c.Change != nil || c.Reason != "" {
		t.Fatal("private edit prompted", e)
	}
	source.Content = local.Content
	same, err := service.CompareMemory(source, local, first.Next, "")
	if err != nil || same.Next.Accepted == first.Next.Accepted || same.Change != nil {
		t.Fatal("convergence not recorded", err)
	}
	source.Content = "newer"
	c, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || c.Change == nil || c.Change.Memory.Revision != 3 {
		t.Fatal("clean copy failed to refresh", err)
	}
	source.Targets = []string{"other"}
	blocked, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || !blocked.Blocked {
		t.Fatal("changed target restriction accepted", err)
	}
	if _, err = blocked.ResolveMemory(&source.Content); err == nil {
		t.Fatal("review bypassed restriction")
	}
	source.Targets = nil
	local.Expiry = &models.Expiry{At: "2031-02-01T15:00:00Z"}
	expiry, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || expiry.Blocked || expiry.Reason == "" || expiry.Change != nil {
		t.Fatal("topic edit skipped review", err)
	}
	for _, text := range []string{source.Content, "merged"} {
		decision, e := expiry.ResolveMemory(&text)
		if e != nil || decision.Change == nil || decision.Change.Memory.Expiry == nil ||
			*decision.Change.Memory.Expiry != *local.Expiry ||
			decision.Next.Base.Expiry != nil {
			t.Fatal("resolution lost the local expiry or changed the native agreement", e)
		}
	}
	source.Revision, source.Updated = local.Revision+1, time.Now().UTC()
	portable, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || !portable.Blocked {
		t.Fatal("portable revision could remove expiry", err)
	}
	if _, err = portable.ResolveMemory(&source.Content); err == nil {
		t.Fatal("resolution discarded expiry")
	}
}

func TestLegacyMemoryAgreement(t *testing.T) {
	t.Parallel()
	source := syncNote()
	local := source
	local.Revision, local.Updated = 1, time.Now().UTC()
	old := fingerprint(t, local)
	source.Content = "new version"
	clean, err := service.CompareMemory(source, local, service.Agreement{}, old)
	if err != nil || clean.Change == nil || clean.Next.Base.Content != source.Content {
		t.Fatal("legacy upgrade failed", err)
	}
	local.Revision++
	local.Content = "private"
	changed, err := service.CompareMemory(source, local, service.Agreement{}, old)
	if err != nil || changed.Reason == "" || changed.Change != nil {
		t.Fatal("unsafe legacy import", err)
	}
}

func TestCompareMemoryExpiry(t *testing.T) {
	t.Parallel()
	local := syncNote()
	local.Revision, local.Updated = 2, time.Now().UTC()
	local.Expiry = &models.Expiry{At: "2035-04-04T03:15:00Z", Generation: "local"}
	prior := service.Agreement{Base: local, Accepted: fingerprint(t, local)}
	incoming := local
	incoming.Revision++
	incoming.Expiry = &models.Expiry{At: "2035-03-01T00:00:00Z", Generation: "shorter"}
	c, err := service.CompareMemory(incoming, local, prior, "")
	if err != nil || c.Change == nil || c.Change.Memory.Expiry == nil || *c.Change.Memory.Expiry != *incoming.Expiry {
		t.Fatal("clean copy rejected earlier deadline", err)
	}
	for name, expiry := range map[string]*models.Expiry{
		"removed":     nil,
		"extended":    {At: "2036-04-04T03:15:00Z"},
		"regenerated": {At: local.Expiry.At, Generation: "different"},
	} {
		incoming.Expiry = expiry
		blocked, e := service.CompareMemory(incoming, local, prior, "")
		if e != nil || !blocked.Blocked || blocked.Change != nil {
			t.Errorf("%s changed local deadline: %v", name, e)
		}
	}
}

func TestResolveMemory(t *testing.T) {
	t.Parallel()
	incoming := syncNote()
	incoming.Revision, incoming.Updated = 5, time.Now().UTC()
	incoming.Expiry = &models.Expiry{At: "2035-03-01T00:00:00Z", Generation: "shorter"}
	local := incoming
	local.Revision, local.Content = 3, "private"
	local.Expiry = &models.Expiry{At: "2036-03-01T00:00:00Z", Generation: "longer"}
	c := service.Comparison{Local: local, Incoming: incoming, Reason: "both changed"}
	merged := "combined"
	same := c
	same.Local.Content = incoming.Content
	same.Local.Tags = []string{"private"}
	same.Incoming.Tags = []string{"portable"}
	for name, tc := range map[string]struct {
		comparison service.Comparison
		text       *string
		want       string
	}{
		"merge":     {c, &merged, merged},
		"mine":      {c, nil, local.Content},
		"same text": {same, nil, same.Local.Content},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resolved, err := tc.comparison.ResolveMemory(tc.text)
			if err != nil || resolved.Change == nil {
				t.Fatal(err)
			}
			got := resolved.Change.Memory
			if got.Revision != 6 || got.Content != tc.want || got.Expiry == nil || *got.Expiry != *incoming.Expiry ||
				!slices.Equal(got.Tags, tc.comparison.Local.Tags) {
				t.Fatal("text decision lost metadata or reused a source revision")
			}
		})
	}
	t.Run("restore", func(t *testing.T) {
		t.Parallel()
		deleted := service.Comparison{
			Incoming: incoming,
			Reason:   "deleted locally",
			History:  service.Agreement{Deleted: 4},
		}
		resolved, err := deleted.ResolveMemory(&incoming.Content)
		if err != nil || resolved.Change == nil || fingerprint(t, resolved.Change.Memory) != fingerprint(t, incoming) {
			t.Fatal("incoming version changed", err)
		}
	})
	t.Run("limit", func(t *testing.T) {
		t.Parallel()
		full := c
		full.Incoming.Revision = math.MaxInt64
		if _, err := full.ResolveMemory(&merged); err == nil {
			t.Fatal("reused the last revision for a merge")
		}
	})
}

func TestEquivalentPortableAgreement(t *testing.T) {
	t.Parallel()
	source := syncNote()
	source.Revision, source.Updated = 5, time.Now().UTC()
	hash := fingerprint(t, source)
	prior := service.Agreement{Base: source, Accepted: hash}
	local := source
	local.Revision++
	repeat, err := service.CompareMemory(source, local, prior, hash)
	if err != nil || repeat.Change != nil || repeat.Reason != "" || repeat.Next.Accepted != hash {
		t.Fatal("repeat must preserve the ahead private revision", err)
	}

	stale := source
	stale.Revision = 1
	rollback, err := service.CompareMemory(stale, local, prior, hash)
	if err != nil || rollback.Reason == "" || rollback.Change != nil || rollback.Next.Accepted != hash {
		t.Fatal("an older matching checkout rewound the accepted revision", err)
	}
	if _, err = service.ComparePull(stale, []models.Memory{local}, prior, hash); err == nil {
		t.Fatal("pull silently accepted an older matching checkout")
	}
	stale.Revision++
	stale.Content = "historical edit"
	if _, err = service.ComparePull(stale, []models.Memory{local}, rollback.Next, hash); err == nil {
		t.Fatal("an older edit could replace the later decision")
	}
}

func TestRepairLaggingPrivateRevision(t *testing.T) {
	t.Parallel()
	source := syncNote()
	source.Revision, source.Updated = 3, time.Now().UTC()
	prior := service.Agreement{Base: source, Accepted: fingerprint(t, source)}
	local := source
	local.Revision = 1
	c, err := service.CompareMemory(source, local, prior, prior.Accepted)
	if err != nil || c.Change == nil || c.Change.Expected != 1 || c.Change.Memory.Revision != 3 {
		t.Fatal("did not reconcile a matching note behind an existing agreement", err)
	}
}

func TestLegacyPortableRevision(t *testing.T) {
	t.Parallel()
	local := syncNote()
	local.Revision, local.Updated = 5, time.Now().UTC()
	incoming := local
	incoming.Revision = 1
	if _, err := service.ComparePull(
		incoming, []models.Memory{local}, service.Agreement{}, fingerprint(t, local),
	); err == nil {
		t.Fatal("an older matching checkout replaced a legacy baseline")
	}
	c, err := service.ComparePull(incoming, []models.Memory{local}, service.Agreement{}, fingerprint(t, incoming))
	if err != nil || c.Change != nil || c.Next.Base.Revision != incoming.Revision {
		t.Fatal("a matching accepted source should upgrade the legacy baseline", err)
	}
}

func TestCompareGuidance(t *testing.T) {
	t.Parallel()
	n := syncNote()
	known := service.Agreement{Base: n, Accepted: "approved"}
	for _, tc := range []struct {
		name  string
		prior service.Agreement
		block string
		warn  bool
	}{
		{"new", service.Agreement{}, "", false},
		{"current", known, "approved", false},
		{"missing", known, "", true},
		{"replaced", known, "other", true},
		{"untracked", service.Agreement{}, "same", true},
		{"deleted", service.Agreement{Deleted: 2}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := service.CompareGuidance(n, tc.prior, tc.block, "next")
			if (c.Reason != "") != tc.warn || c.Change != nil || c.Next.Accepted != "next" || c.Next.Base.ID != n.ID {
				t.Fatal("wrong export decision")
			}
		})
	}
	restricted := n
	restricted.Targets = []string{"claude"}
	if c := service.CompareGuidance(restricted, known, "approved", "next"); c.Reason == "" {
		t.Fatal("changed restrictions went unnoticed")
	}
}
