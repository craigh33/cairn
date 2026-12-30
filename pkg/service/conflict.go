package service

import (
	"errors"
	"math"
	"reflect"
	"slices"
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
	key, err := SourceFingerprint(source)
	if err != nil {
		return c, err
	}
	if !c.compatible() {
		c.Reason = "scope, origin or restrictions changed"
		c.Blocked = true
		return c, nil
	}
	if key != prior.Accepted && local.Expiry != nil && !local.Expiry.Allows(source.Expiry) {
		if c.topicEdit() {
			c.Reason = "Claude topic changed, local expiry will be kept"
			return c, nil
		}
		c.Reason = "review the local expiry before changing this condition"
		c.Blocked = true
		return c, nil
	}
	// A checkout can move back to a matching version and then replay an
	// obsolete edit. Check its revision before accepting matching content.
	if c.staleRevision(key, legacy) {
		c.Reason = "source revision did not advance"
		return c, nil
	}
	if local.ID != "" && equivalent(source, local) {
		// Keep the next private edit publishable even after a source revert.
		// Native topics have no revision and private resolutions can be ahead.
		if source.Revision > local.Revision {
			c.Change = &Change{Memory: source, Expected: local.Revision}
		}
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

// Claude topics have no portable revision or expiry. Only the text may
// differ from the last agreed source when the private copy has an expiry.
func (c Comparison) topicEdit() bool {
	n := c.Incoming
	if n.Source.Tool != "claude" || n.Source.Format != "auto-memory" || n.Revision != 0 || !n.Updated.IsZero() ||
		n.Expiry != nil {
		return false
	}
	return c.Local.Expiry != nil && c.History.Accepted != "" && reflect.DeepEqual(n.Entry, c.History.Base.Entry)
}

func (c Comparison) staleRevision(key, legacy string) bool {
	if c.Incoming.Revision == 0 {
		return false
	}
	if c.History.Accepted != "" {
		return key != c.History.Accepted && c.Incoming.Revision <= c.History.Base.Revision
	}
	// A legacy fingerprint identifies the accepted copy but has no clock.
	// Keep the private revision guard unless that exact copy is still present.
	return legacy != "" && key != legacy && c.Incoming.Revision < c.Local.Revision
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
			if local.Revision == math.MaxInt64 {
				c.Reason = "memory revision limit reached"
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

// MatchesRetirement checks an exact copy, or a native source without a stable clock.
func MatchesRetirement(marker models.Retirement, n models.Memory) bool {
	if marker.ID != n.ID || n.Revision > marker.Revision || marker.ScopeID != models.StableID("retired", n.Scope, "") {
		return false
	}
	hashes, err := RetirementFingerprints(n)
	return err == nil && slices.ContainsFunc(hashes, func(hash string) bool {
		return slices.Contains(marker.Fingerprints, hash)
	})
}

// RetirementFingerprints recognises a first native import even if its local timestamp changes.
func RetirementFingerprints(n models.Memory) ([]string, error) {
	hash, err := SourceFingerprint(n)
	if err != nil {
		return nil, err
	}
	if n.Revision != 1 || n.Source.Tool == localTool {
		return []string{hash}, nil
	}
	n.Revision, n.Updated = 0, time.Time{}
	native, err := SourceFingerprint(n)
	return []string{hash, native}, err
}

// SourceFingerprint compares native topics without inventing a new timestamp on each read.
func SourceFingerprint(n models.Memory) (string, error) {
	if n.Revision == 0 && n.Updated.IsZero() {
		n.Revision = 1
		n.Updated = time.Unix(0, 0).UTC()
	}
	return Fingerprint(n)
}

// ResolveMemory accepts a source version privately. Nil keeps the local text
// or deletion. A text decision cannot discard a tighter incoming expiry.
func (c Comparison) ResolveMemory(text *string) (Comparison, error) {
	if c.Reason == "" || c.Blocked {
		return c, errors.New("review the source and scope first")
	}
	key, err := SourceFingerprint(c.Incoming)
	if err != nil {
		return c, err
	}
	c.Next = Agreement{Base: c.Incoming, Accepted: key}
	// Keep the native agreement unmodified so the next refresh recognises it.
	expiry := c.Incoming.Expiry
	if c.topicEdit() {
		expiry = c.Local.Expiry
	}
	mine := text == nil
	if mine {
		if c.Local.ID == "" {
			c.Next.Base = models.Memory{}
			c.Next.Deleted = max(1, c.History.Deleted)
			return c, nil
		}
		if reflect.DeepEqual(c.Local.Expiry, expiry) && c.Local.Revision > c.Incoming.Revision {
			return c, nil
		}
		text = &c.Local.Content
	}
	if strings.TrimSpace(*text) == "" || strings.ContainsRune(*text, 0) {
		return c, errors.New("provide a nonempty text memory")
	}
	n := c.Incoming
	if (mine || *text != n.Content) && c.Local.ID != "" {
		n = c.Local
	}
	n.Expiry = expiry
	revision := max(c.Local.Revision, c.History.Deleted)
	if *text != c.Incoming.Content || n.Revision <= revision {
		revision = max(revision, c.Incoming.Revision)
		if revision == math.MaxInt64 {
			return c, errors.New("memory revision limit reached")
		}
		n.Content = *text
		n.Revision = revision + 1
		n.Updated = time.Now().UTC()
	}
	if _, err = Fingerprint(n); err != nil {
		return c, err
	}
	c.Change = &Change{Memory: n, Expected: c.Local.Revision}
	return c, nil
}

// CompareGuidance compares a single provider block with its last approved copy.
// Only an explicit export can commit the result. The private note never changes.
func CompareGuidance(note models.Memory, prior Agreement, current, proposed string) Comparison {
	c := Comparison{Local: note, History: prior, Next: Agreement{Base: note, Accepted: proposed}}
	switch {
	case prior.Deleted > 0:
		c.Reason = "The previous memory was deleted. Review this destination again."
	case prior.Base.ID != "" && !sameSyncIdentity(note.Entry, prior.Base.Entry):
		c.Reason = "The memory origin, scope or restrictions changed. Review this destination again."
	case current == "" && prior.Accepted != "":
		c.Reason = "The previously shared block is missing. Confirm before restoring it."
	case current != "" && prior.Accepted == "":
		c.Reason = "This store has no record of the existing block. Check who wrote it."
	case current != prior.Accepted:
		c.Reason = "The last approved block was replaced. Check the changes."
	}
	return c
}
