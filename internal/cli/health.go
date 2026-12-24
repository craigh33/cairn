package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Health checks and local decisions for the reviewed versions only.
const (
	HealthDuplicate = service.HealthDuplicate
	HealthConflict  = service.HealthConflict
	HealthStale     = service.HealthStale
	HealthKeep      = "keep"
	HealthDismiss   = "dismiss"
)

// HealthItem includes the private, qualified memory and its eligible agents.
type HealthItem struct {
	Note   models.Memory
	Module string
	Agents []string
}

// HealthFinding is a private review. The command only reports group counts.
type HealthFinding struct {
	Kind, Reason, Decision string
	Items                  []HealthItem `json:"-"`
	incoming               models.Memory
	key                    string
}

type healthReview struct {
	findings  []HealthFinding
	path      string
	raw       []byte
	decisions map[string]string
}

// LibraryHealth reads the complete current library without using the offline cache.
func LibraryHealth(ctx context.Context, prefs config.Settings, open OpenStore) ([]HealthFinding, error) {
	var review healthReview
	if err := review.scan(ctx, prefs, open); err != nil {
		return nil, err
	}
	return review.findings, nil
}

func (h *healthReview) scan(ctx context.Context, prefs config.Settings, open OpenStore) error {
	if open == nil {
		return errors.New("private storage unavailable")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	access, prior, err := readAccess(prefs)
	if err != nil {
		return err
	}
	inventory, err := access.inventory(ctx, prefs, db)
	if err != nil {
		return err
	}
	if inventory.store == "" {
		if len(prior)+len(inventory.records)+len(inventory.library.items)+len(inventory.library.manifest.Entries) > 0 {
			return errors.New("cannot verify private store, run cairn sync and retry")
		}
		return ctx.Err()
	}
	preview := newRefresh(db, inventory.local, Workspace{})
	if err = preview.compareSources(ctx, prefs, true); err != nil {
		return err
	}
	if err = h.readDecisions(prefs, inventory.store); err != nil {
		return err
	}
	h.collect(inventory, &preview)
	return ctx.Err()
}

func (h *healthReview) readDecisions(prefs config.Settings, store string) error {
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(prefs.Config.Root); !errors.Is(statErr, os.ErrNotExist) {
		storage, err = syncStorage(prefs)
		if err != nil {
			return err
		}
	}
	h.path = "health/" + digestJSON([]string{store, storage}) + ".json"
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(h.path)
	if err != nil {
		return err
	}
	h.raw, h.decisions = raw, map[string]string{}
	if found && (json.Unmarshal(raw, &h.decisions) != nil || h.decisions == nil) {
		return errors.New("cannot read private health decisions")
	}
	for _, choice := range h.decisions {
		if choice != HealthKeep && choice != HealthDismiss {
			return errors.New("invalid private health decision")
		}
	}
	return nil
}

func (h *healthReview) collect(inventory memoryInventory, preview *refresh) {
	notes := make([]models.Memory, 0, len(inventory.records))
	items := make(map[string]HealthItem, len(inventory.records))
	bindings := make(map[string]string)
	for _, sub := range inventory.library.items {
		bindings[sub.key()] = sub.binding()
	}
	for _, record := range inventory.records {
		n := record.Qualified()
		if inventory.status[n.ID].Expiry.Withheld {
			continue
		}
		notes = append(notes, n)
		d := inventory.status[n.ID]
		agents := slices.Concat(d.Active, d.Ready, d.Deferred)
		slices.Sort(agents)
		items[n.ID] = HealthItem{Note: n, Agents: agents, Module: cmp.Or(record.Module, LocalModule)}
	}
	slices.SortFunc(notes, func(a, b models.Memory) int { return strings.Compare(a.ID, b.ID) })
	for _, check := range service.CheckMemories(notes, time.Now()) {
		f := HealthFinding{Kind: check.Kind, Reason: check.Reason}
		for _, id := range check.IDs {
			f.Items = append(f.Items, items[id])
		}
		h.findings = append(h.findings, f)
	}
	h.sources(items, preview, inventory.library)
	for i := range h.findings {
		f := &h.findings[i]
		evidence := []any{h.path, f.Kind, f.Reason, f.incoming, f.key}
		for _, item := range f.Items {
			evidence = append(evidence, item, bindings[item.Module])
		}
		f.key = digestJSON(evidence)
		f.Decision = h.decisions[f.key]
	}
}

func (h *healthReview) sources(items map[string]HealthItem, preview *refresh, library moduleLibrary) {
	var changes []HealthFinding
	for _, conflict := range preview.comparisons.pending {
		if n, ok := items[conflict.ID]; ok {
			changes = append(changes, HealthFinding{
				Kind: HealthStale, Reason: conflict.Source + " · " + conflict.Reason,
				Items: []HealthItem{n}, incoming: conflict.comparison.Incoming,
				key: digestJSON(conflict.history),
			})
		}
	}
	for _, in := range preview.incoming {
		if n, ok := items[in.ID]; ok && n.Note.Content != in.Content {
			changes = append(changes, HealthFinding{
				Kind: HealthStale, Reason: "Source changed since the last sync",
				Items: []HealthItem{n}, incoming: in,
			})
		}
	}
	for _, sub := range library.items {
		for id, change := range sub.State.Pending {
			if n, ok := items[sub.key()+"/"+id]; ok {
				text := "Module update awaiting review"
				if change.Kind == "" {
					text = "Module removed this memory. Review the retained copy."
				}
				changes = append(changes, HealthFinding{
					Kind: HealthStale, Reason: text, Items: []HealthItem{n},
					incoming: models.Memory{Entry: change.Entry, Content: change.Content},
				})
			}
		}
	}
	slices.SortFunc(changes, func(a, b HealthFinding) int {
		return cmp.Or(
			strings.Compare(a.Items[0].Note.ID, b.Items[0].Note.ID),
			strings.Compare(a.Reason, b.Reason),
			strings.Compare(a.key, b.key),
		)
	})
	h.findings = append(h.findings, changes...)
}

// Diff renders only the selected private comparison, with terminal controls escaped.
func (f HealthFinding) Diff() string {
	if len(f.Items) == 0 {
		return ""
	}
	first, other := f.Items[0].Note, f.incoming
	label := "Source"
	if len(f.Items) > 1 {
		other = f.Items[1].Note
		label = other.ID
	}
	body := first.Content
	if other.Content != "" && other.Content != first.Content {
		body = udiff.Unified(first.ID, label, first.Content+"\n", other.Content+"\n")
	}
	return reviewText(f.Reason + "\n\n" + body)
}

// Decide records a private choice for exactly this evidence. An empty choice
// reopens a reviewed finding without changing any note or delivery setting.
func (f HealthFinding) Decide(ctx context.Context, prefs config.Settings, open OpenStore, decision string) error {
	if f.key == "" || decision != "" && decision != HealthKeep && decision != HealthDismiss {
		return errors.New("choose a valid review decision")
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "health.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	current, err := config.ReadSettings("")
	if err != nil || current.StorageID() != prefs.StorageID() || current.PrivateDir != prefs.PrivateDir {
		return errors.New("storage changed, review library health again")
	}
	var review healthReview
	if err = review.scan(ctx, current, open); err != nil {
		return err
	}
	if !slices.ContainsFunc(review.findings, func(next HealthFinding) bool {
		return next.key == f.key && next.Decision == f.Decision
	}) {
		return errors.New("library or decision changed, review library health again")
	}
	if decision == "" {
		delete(review.decisions, f.key)
	} else {
		review.decisions[f.key] = decision
	}
	data, err := json.Marshal(review.decisions)
	if err != nil {
		return err
	}
	plan := filesystem.NewPlan(current.PrivateDir)
	if err = plan.Add(models.File{Path: review.path, Data: data}, review.raw); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return applyPlan(plan)
}

func memoryHealth(ctx context.Context, args []string, out, diagnostics io.Writer, open OpenStore) int {
	if len(args) > 1 || len(args) == 1 && args[0] != "--json" {
		_, _ = fmt.Fprintln(diagnostics, "Usage: cairn memory health [--json]")
		return 2
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return report(diagnostics, err)
	}
	findings, err := LibraryHealth(ctx, prefs, open)
	if err != nil {
		return report(diagnostics, errors.New("cannot check library health, verify private storage and sources"))
	}
	counts := map[string]int{HealthDuplicate: 0, HealthConflict: 0, HealthStale: 0, HealthKeep: 0, HealthDismiss: 0}
	for _, f := range findings {
		counts[cmp.Or(f.Decision, f.Kind)]++
	}
	if len(args) == 1 {
		err = json.NewEncoder(out).Encode(counts)
	} else {
		_, err = fmt.Fprintf(
			out,
			"Duplicate groups %d · Possible conflicts %d · Stale %d · Kept %d · Dismissed %d\n",
			counts[HealthDuplicate],
			counts[HealthConflict],
			counts[HealthStale],
			counts[HealthKeep],
			counts[HealthDismiss],
		)
	}
	if err != nil {
		return report(diagnostics, err)
	}
	return 0
}
