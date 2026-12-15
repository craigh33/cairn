package service

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

// Agreement records one source version in the private store. A deleted
// memory retains only the source fingerprint and the last revision.
type Agreement struct {
	Base     models.Memory `json:"base"`
	Accepted string        `json:"-"`
	Deleted  int64         `json:"-"`
}

// Comparison describes one incoming revision against its own source history.
type Comparison struct {
	Incoming, Local models.Memory
	History         Agreement
	Reason          string
	Blocked         bool
	Change          *Change
	Next            Agreement
}

// CompareMemory applies three-way comparison without deriving authority
// from timestamps. Legacy is the last full fingerprint from older databases.
func CompareMemory(source, local models.Memory, prior Agreement, legacy string) (Comparison, error) {
	c := Comparison{Incoming: source, Local: local, History: prior, Next: prior}
	if _, err := Reconcile(source, models.Memory{}, ""); err != nil {
		return c, err
	}
	key, err := sourceFingerprint(source)
	if err != nil {
		return c, err
	}
	if !c.compatible() {
		c.Reason = "scope, origin or restrictions changed"
		c.Blocked = true
		return c, nil
	}
	if local.ID != "" && equivalent(source, local) {
		c.Next = Agreement{Base: source, Accepted: key}
		return c, nil
	}
	if key == prior.Accepted {
		return c, nil
	}
	if local.ID == "" && (prior.Deleted > 0 || prior.Accepted != "" || legacy != "") {
		c.Reason = "deleted locally"
		return c, nil
	}
	return c.compareChanges(key, legacy)
}

func (c Comparison) compareChanges(key, baseline string) (Comparison, error) {
	source, local, prior := c.Incoming, c.Local, c.History
	var err error
	if prior.Accepted != "" && !equivalent(prior.Base, local) {
		c.Reason = "both changed"
		return c, nil
	}
	if prior.Accepted != "" {
		if source.Revision > 0 {
			if source.Revision <= prior.Base.Revision || local.Revision == math.MaxInt64 {
				c.Reason = "source revision did not advance"
				return c, nil
			}
			source.Revision = max(source.Revision, local.Revision+1)
		}
		baseline, err = Fingerprint(local)
		if err != nil {
			return c, err
		}
	}
	change, err := Reconcile(source, local, baseline)
	if errors.Is(err, ErrSyncConflict) {
		c.Reason = "different revisions"
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.Change = change
	c.Next = Agreement{Base: c.Incoming, Accepted: key}
	return c, nil
}

func (c Comparison) compatible() bool {
	for _, n := range []models.Memory{c.Local, c.History.Base} {
		if n.ID != "" && !sameSyncIdentity(c.Incoming.Entry, n.Entry) {
			return false
		}
	}
	return true
}

func equivalent(a, b models.Memory) bool {
	a.Revision, a.Updated = b.Revision, b.Updated
	return reflect.DeepEqual(a, b)
}

func sourceFingerprint(n models.Memory) (string, error) {
	if n.Revision == 0 && n.Updated.IsZero() {
		n.Revision = 1
		n.Updated = time.Unix(0, 0).UTC()
	}
	return Fingerprint(n)
}

// ResolveMemory accepts a source version privately. Nil text keeps the
// current record (including a deletion). A private merge remains a local edit.
func (c Comparison) ResolveMemory(text *string) (Comparison, error) {
	if c.Reason == "" || c.Blocked {
		return c, errors.New("review the source and scope first")
	}
	key, err := sourceFingerprint(c.Incoming)
	if err != nil {
		return c, err
	}
	c.Next = Agreement{Base: c.Incoming, Accepted: key}
	if text == nil {
		if c.Local.ID == "" {
			c.Next.Base = models.Memory{}
			c.Next.Deleted = max(1, c.History.Deleted)
		}
		return c, nil
	}
	if strings.TrimSpace(*text) == "" || strings.ContainsRune(*text, 0) {
		return c, errors.New("provide a nonempty text memory")
	}
	n := c.Incoming
	if *text != n.Content && c.Local.ID != "" {
		n = c.Local
	}
	n.Content = *text
	revision := max(c.Local.Revision, c.History.Deleted)
	if revision == math.MaxInt64 {
		return c, errors.New("memory revision limit reached")
	}
	n.Revision = max(revision+1, c.Incoming.Revision)
	n.Updated = time.Now().UTC()
	if _, err = Fingerprint(n); err != nil {
		return c, err
	}
	c.Change = &Change{Memory: n, Expected: c.Local.Revision}
	return c, nil
}
