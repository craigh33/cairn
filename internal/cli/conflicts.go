package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	mergeChoice    = "merge"
	incomingChoice = "incoming"
)

type sourceKey struct{ channel, root, id string }

// topicSpellings indexes each spelling by scope-qualified stable ID.
// A live observation in any profile takes precedence over a deletion.
type topicSpellings map[string]map[string]bool

type comparisonSet struct {
	preview       bool
	history       map[sourceKey]repository.History
	deleted       map[string]repository.PortableDeletion
	topics        map[string]topicSpellings
	removedTopics map[string]repository.PortableDeletion
	retired       map[string]repository.Retirement
	seen          map[sourceKey]bool
	pending       []MemoryConflict
	cfg           config.Config
}

func newComparisons(history []repository.History, preview bool, prefs config.Settings) *comparisonSet {
	set := &comparisonSet{
		preview:       preview,
		history:       map[sourceKey]repository.History{},
		topics:        map[string]topicSpellings{},
		removedTopics: map[string]repository.PortableDeletion{},
		seen:          map[sourceKey]bool{},
		cfg:           prefs.Config,
	}
	for _, h := range history {
		set.history[sourceKey{h.Channel, h.Root, h.ID}] = h
		if h.Channel == claudeTool && h.Topic != "" {
			key := filesystem.PortablePathKey(h.Topic)
			if set.topics[key] == nil {
				set.topics[key] = topicSpellings{}
			}
			ids := set.topics[key][h.Topic]
			if ids == nil {
				ids = map[string]bool{}
				set.topics[key][h.Topic] = ids
			}
			ids[h.ID] = ids[h.ID] || h.Agreement.Deleted == 0
		}
		if h.Agreement.Deleted > 0 {
			set.recordDeletion(h)
		}
	}
	return set
}

// A deletion belongs to the ID, but only Claude observations acknowledge
// native text. Multiple profiles may have acknowledged different versions.
func (set *comparisonSet) recordDeletion(h repository.History) {
	d := set.removedTopics[h.ID]
	if h.Agreement.Deleted < d.Revision {
		return
	}
	if h.Agreement.Deleted > d.Revision {
		d = repository.PortableDeletion{Revision: h.Agreement.Deleted}
	}
	if h.Channel == claudeTool && h.Agreement.Accepted != "" {
		d.Fingerprints = append(d.Fingerprints, h.Agreement.Accepted)
	}
	set.removedTopics[h.ID] = d
}

func (r *refresh) observe(ctx context.Context, channel, root string, n models.Memory) error {
	dir, err := filepath.Abs(root)
	if err != nil {
		return errors.New("cannot identify memory source")
	}
	key := sourceKey{channel, dir, n.ID}
	set := r.comparisons
	if record, ok := set.retired[n.ID]; ok {
		set.seen[key] = true
		r.compareRetired(repository.History{ID: n.ID, Channel: channel, Root: dir}, record.Marker, n)
		return ctx.Err()
	}
	h, legacy, err := r.sourceHistory(ctx, key, n)
	if err != nil {
		return err
	}
	// An approved vault move can change the private native path while
	// the exact, previously accepted portable export stays at the old path.
	if channel == repository.PortableSource &&
		unchangedVaultExport(n, r.byID[n.ID], cmp.Or(h.Agreement.Accepted, legacy)) {
		set.seen[key] = true
		r.Unchanged++
		return nil
	}
	c, err := service.CompareMemory(n, r.byID[n.ID], h.Agreement, legacy)
	if err != nil {
		// Leave excluded versions unseen. reportMissing can flag a prior
		// agreement without exposing the rejected source in the review.
		r.Skipped++
		return ctx.Err()
	}
	set.seen[key] = true
	// Reserve incoming destinations in the provider preview even if a path
	// conflict below prevents the transfer. Both owners must be withheld.
	if set.preview && c.Change != nil {
		r.incoming = append(r.incoming, n)
	}
	if r.paths.Conflicts(n.Entry) {
		c.Reason = "path belongs to another memory"
		c.Blocked = true
	}
	if c.Reason != "" {
		r.pending(h, c)
		return nil
	}
	if set.preview {
		return nil
	}
	if c.Change == nil {
		r.Unchanged++
		if reflect.DeepEqual(c.Next, h.Agreement) {
			return nil
		}
	}
	if err = r.db.CommitComparison(ctx, h, c); err != nil {
		return err
	}
	if c.Change != nil {
		r.byID[n.ID] = c.Change.Memory
		r.paths.Reserve(n.Entry)
		if c.Change.Expected == 0 {
			r.New++
		} else {
			r.Updated++
		}
	}
	return nil
}

func (r *refresh) compareRetired(h repository.History, marker models.Retirement, n models.Memory) {
	if service.MatchesRetirement(marker, n) {
		r.Unchanged++
		return
	}
	r.pending(h, service.Comparison{Incoming: n, Blocked: true, Reason: retiredSource})
}

func (r *refresh) sourceHistory(
	ctx context.Context,
	key sourceKey,
	n models.Memory,
) (repository.History, string, error) {
	set := r.comparisons
	if h, ok := set.history[key]; ok {
		return h, "", nil
	}
	h := repository.History{Channel: key.channel, Root: key.root, ID: key.id}
	if key.channel == claudeTool && r.byID[key.id].ID == "" {
		if d := set.removedTopics[key.id]; d.Revision > 0 {
			return deletedHistory(h, n, d)
		}
	}
	if key.channel != repository.PortableSource || r.byID[key.id].ID != "" {
		legacy, err := r.db.Baseline(ctx, key.root, key.id)
		return h, legacy, err
	}
	// A new checkout inherits only the deletion. A previously seen copy stays
	// quiet, while any other version of the same ID needs a fresh decision.
	if set.deleted == nil {
		var err error
		set.deleted, err = r.db.PortableDeletions(ctx, "")
		if err != nil {
			return h, "", err
		}
	}
	d, ok := set.deleted[key.id]
	if !ok {
		return h, "", nil
	}
	return deletedHistory(h, n, d)
}

func deletedHistory(
	h repository.History,
	n models.Memory,
	d repository.PortableDeletion,
) (repository.History, string, error) {
	hash, err := service.SourceFingerprint(n)
	if err != nil {
		return h, "", err
	}
	h.Agreement.Deleted = d.Revision
	if slices.Contains(d.Fingerprints, hash) {
		h.Agreement.Accepted = hash
	}
	return h, "", nil
}

func (r *refresh) reportMissing(prefs config.Settings) {
	set := r.comparisons
	root, _ := filepath.Abs(prefs.Config.Root)
	for key, h := range set.history {
		if _, retired := set.retired[h.ID]; retired || set.seen[key] || h.Agreement.Deleted > 0 {
			continue
		}
		switch h.Channel {
		case repository.PortableSource:
			if key.root != root {
				continue
			}
		case claudeTool:
			if !prefs.Portable.ImportsClaudeTopics() {
				continue
			}
		default:
			continue
		}
		r.pending(
			h,
			service.Comparison{
				History: h.Agreement,
				Local:   r.byID[h.ID],
				Reason:  "source unavailable or excluded",
				Blocked: true,
			},
		)
	}
	slices.Sort(r.Conflicts)
}

func (r *refresh) pending(h repository.History, c service.Comparison) {
	r.Conflicts = append(r.Conflicts, h.ID)
	if !r.comparisons.preview {
		return
	}
	m := MemoryConflict{
		ID:         h.ID,
		Source:     h.Channel,
		Reason:     c.Reason,
		Blocked:    c.Blocked,
		history:    h,
		comparison: c,
		cfg:        r.comparisons.cfg,
	}
	m.Key = models.StableID(h.Channel, models.Scope{}, h.Root+"\x00"+h.ID)
	r.comparisons.pending = append(r.comparisons.pending, m)
}

// MemoryConflict exposes a redacted summary. Only a selected detail view
// reads out the private versions.
type MemoryConflict struct {
	Key        string `json:"key"`
	ID         string `json:"id"`
	Source     string `json:"source"`
	Reason     string `json:"reason"`
	Blocked    bool   `json:"blocked"`
	history    repository.History
	comparison service.Comparison
	cfg        config.Config
	store      string
	file       ReviewedInput
}

// ReviewedInput is an explicitly supplied Markdown excerpt for this review only.
type ReviewedInput struct{ Path, Tool, Project string }

// Conflicts re-discovers the configured sources without importing or creating files.
func Conflicts(ctx context.Context, open OpenStore, file ReviewedInput) ([]MemoryConflict, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return nil, err
	}
	if open == nil {
		return nil, errors.New("private storage unavailable")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer db.DB.Close()
	notes, err := db.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	r := newRefresh(db, notes, Workspace{})
	if file.Path != "" {
		err = r.compareFile(ctx, prefs, file)
	} else {
		err = r.compareSources(ctx, prefs, true)
	}
	if err != nil {
		return nil, err
	}
	list := r.comparisons.pending
	if len(list) == 0 {
		return []MemoryConflict{}, ctx.Err()
	}
	store, err := db.StoreID(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].store = store
	}
	slices.SortFunc(list, func(a, b MemoryConflict) int { return strings.Compare(a.Key, b.Key) })
	return list, ctx.Err()
}

// Details compares a single source without printing its absolute location.
func (m MemoryConflict) Details() string {
	c := m.comparison
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s · %s\n", m.Source, m.ID, m.Reason)
	writeVersion(&b, "Base", c.History.Base, "No saved base text")
	writeVersion(&b, "Mine", c.Local, "Deleted or absent")
	writeVersion(&b, "Incoming", c.Incoming, "Unavailable")
	if m.Blocked {
		b.WriteString("\nCheck the original path, project and access before retrying. No change can be applied.")
	}
	return b.String()
}

func writeVersion(b *strings.Builder, label string, n models.Memory, absent string) {
	if n.ID == "" {
		fmt.Fprintf(b, "\n%s · %s\n", label, absent)
		return
	}
	expiry := "Permanent"
	if e := n.Expiry; e != nil {
		switch {
		case e.At != "":
			expiry = "Expires at " + e.At
		case e.Release != "":
			expiry = "Expires on local release tag " + e.Release
		default:
			expiry = "Expires when " + e.Branch + " is merged into " + e.Target
		}
	}
	fmt.Fprintf(
		b,
		"\n%s · %s · %s · %s\n%s\n",
		label,
		n.Source.Tool,
		reviewScope(n.Scope),
		reviewText(expiry),
		reviewText(n.Content),
	)
}

// Display control characters without executing terminal escape sequences.
// Approval and storage always use the original text.
func reviewText(text string) string {
	return strings.Map(func(r rune) rune {
		if (r != '\n' && r != '\t' && unicode.IsControl(r)) || unicode.Is(unicode.Bidi_Control, r) {
			return unicode.ReplacementChar
		}
		return r
	}, text)
}

// Mine returns the starting point for a user-edited private merge.
func (m MemoryConflict) Mine() string { return m.comparison.Local.Content }

// Deleted reports whether the local copy is absent and can be restored.
func (m MemoryConflict) Deleted() bool { return !m.Blocked && m.comparison.Local.ID == "" }

// MemoryDecision is bound to the exact inputs reviewed by the user.
type MemoryDecision struct {
	original             MemoryConflict
	choice, merged, code string
	comparison           service.Comparison
}

// Decide previews a single private decision without writing a provider or checkout.
func (m MemoryConflict) Decide(choice, merged string) (MemoryDecision, error) {
	if m.store == "" {
		return MemoryDecision{}, errors.New("run cairn sync to upgrade private storage before deciding")
	}
	var text *string
	switch choice {
	case "mine":
	case incomingChoice:
		text = &m.comparison.Incoming.Content
	case mergeChoice:
		text = &merged
	default:
		return MemoryDecision{}, errors.New("choose mine, incoming or merge")
	}
	c, err := m.comparison.ResolveMemory(text)
	if err != nil {
		return MemoryDecision{}, err
	}
	data, err := json.Marshal(
		[]any{
			m.Key,
			m.cfg,
			m.store,
			m.history.Version,
			m.history.Agreement.Deleted,
			m.history.Agreement.Accepted,
			m.comparison,
			choice,
			merged,
		},
	)
	if err != nil {
		return MemoryDecision{}, errors.New("cannot compare these revisions")
	}
	return MemoryDecision{original: m, choice: choice, merged: merged, code: string(digest(data)), comparison: c}, nil
}

// Details includes the result and the versions being compared.
func (d MemoryDecision) Details() string {
	action := "Keep my private version"
	deleted := d.original.Deleted()
	switch {
	case d.choice == mergeChoice:
		action = "Save private merge"
	case d.choice == incomingChoice && deleted:
		action = "Restore from incoming"
	case d.choice == incomingChoice:
		action = "Use incoming version"
	case deleted:
		action = "Keep private deletion"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s · %s\nLeave all source files unchanged.\n",
		action, d.original.Source, reviewScope(d.original.Scope()))
	if d.choice == mergeChoice {
		writeVersion(&b, "Merged text", d.comparison.Change.Memory, "")
	} else if change := d.comparison.Change; change != nil && d.choice == "mine" {
		writeVersion(&b, "Result", change.Memory, "")
	}
	b.WriteString("\n" + d.original.Details())
	return b.String()
}

// Apply reloads the approved source and runs the private compare-and-save transaction.
func (d MemoryDecision) Apply(ctx context.Context, open OpenStore) error {
	list, err := Conflicts(ctx, open, d.original.file)
	if err != nil {
		return err
	}
	for _, m := range list {
		if m.Key != d.original.Key {
			continue
		}
		fresh, e := m.Decide(d.choice, d.merged)
		if e != nil || fresh.code != d.code {
			break
		}
		db, e := open(ctx, m.cfg)
		if e != nil {
			return e
		}
		defer db.DB.Close()
		store, err := db.StoreID(ctx)
		if err != nil {
			return err
		}
		if store != d.original.store {
			return errors.New(changedReview)
		}
		return db.CommitComparison(ctx, m.history, fresh.comparison)
	}
	return errors.New(changedReview)
}
