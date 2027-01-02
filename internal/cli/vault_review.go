package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	// KeepLocal publishes the reviewed Cairn body.
	KeepLocal = "local"
	// KeepVault accepts the selected disk version.
	KeepVault = "vault"
	// KeepBoth also retains an inactive copy of the private edit.
	KeepBoth = "both"
	// DeferVault leaves both sides pending.
	DeferVault = "defer"
	// StopTracking removes only this path from the local selection.
	StopTracking = "unselect"
	upToDate     = "up to date"
	reviewAgain  = "vault review changed, preview again"
)

// VaultChange describes one selected path at the instant of review.
type VaultChange struct {
	ID, Path, State string
	plan            VaultPlan
	folder          os.FileInfo
	local, source   models.Memory
	base, raw       string
	missing         bool
}

// Changes reads the existing selection without triggering an import.
func (p VaultPlan) Changes(ctx context.Context, open OpenStore) ([]VaultChange, error) {
	if !p.Connected() || open == nil {
		return nil, errors.New("connect an Obsidian folder first")
	}
	if err := p.verify(); err != nil {
		return nil, err
	}
	folder, err := p.checkFolder()
	if err != nil {
		return nil, err
	}
	v := p.prior
	preview, err := scanConnection(ctx, p.prefs, v)
	if err != nil {
		return nil, err
	}
	cfg := p.prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer db.DB.Close()
	notes, err := db.List(ctx, models.Scope{Project: v.Project})
	if err != nil {
		return nil, err
	}
	files := map[string]models.File{}
	for _, f := range preview.Files {
		files[f.Path] = f
	}
	records := newRefresh(db, notes, Workspace{})
	changes := make([]VaultChange, 0, len(v.Notes))
	for _, name := range v.Notes {
		f := files[name]
		f.Path = name
		n := vaultMemory(v, f)
		c := VaultChange{ID: n.ID, Path: name, plan: p, folder: folder, source: n, local: records.byID[n.ID]}
		if err = c.compare(ctx, db); err != nil {
			return nil, err
		}
		changes = append(changes, c)
	}
	return changes, ctx.Err()
}

func (c *VaultChange) compare(ctx context.Context, db *repository.Notes) error {
	root := vaultRoot(c.plan.prior)
	var err error
	c.base, err = db.Baseline(ctx, root, c.ID)
	if err != nil {
		return err
	}
	c.raw, err = db.SourceDigest(ctx, root, c.ID)
	if err != nil {
		return err
	}
	if c.local.ID != "" && !sameVaultOrigin(c.local, c.source) {
		return errors.New("review the selected memory origin and scope")
	}
	// An unreadable or excluded file still occupies its path. Never stat it
	// during rendering, and always check again when previewing the relink.
	c.missing = !c.HasVaultCopy() && c.checkMissing() == nil
	c.State = c.status()
	return nil
}

// HasVaultCopy reports whether the selected Markdown was readable at review time.
func (c *VaultChange) HasVaultCopy() bool { return c.source.Content != "" }

// HasPrivateCopy reports whether the review includes a local revision.
func (c *VaultChange) HasPrivateCopy() bool { return c.local.ID != "" }

func (c *VaultChange) status() string {
	switch {
	case !c.HasVaultCopy():
		return "missing, unreadable or excluded"
	case !c.HasPrivateCopy():
		return "private copy absent"
	case c.source.Content == c.local.Content:
		return upToDate
	}
	current, err := service.Fingerprint(c.local)
	if err != nil || c.base == "" || c.raw == "" {
		return "no shared baseline"
	}
	if current == c.base {
		return "vault changed"
	}
	if c.raw == string(digest([]byte(c.source.Content))) {
		return "local changed"
	}
	return "both changed"
}

// Pending reports whether this path needs attention.
func (c *VaultChange) Pending() bool { return c.State != upToDate }

// Diff compares the private copy to the selected Markdown.
func (c *VaultChange) Diff() string {
	if !c.HasVaultCopy() {
		return "No readable note. Check the drive or use unselect to stop tracking this path. No deletion inferred."
	}
	return udiff.Unified("private", c.Path, c.local.Content, c.source.Content)
}

// VaultResolution binds the exact effect of a choice to a reviewed pair of revisions.
type VaultResolution struct {
	change                          VaultChange
	choice, details, token, movedTo string
	publication                     VaultPublication
	copyNote                        *models.Memory
}

// Details prints the pending changes without exposing the absolute folder.
func (r *VaultResolution) Details() string { return r.details }

// Resolve prepares one choice. It never modifies the private store or the vault.
func (c *VaultChange) Resolve(ctx context.Context, open OpenStore, choice string) (VaultResolution, error) {
	r := VaultResolution{change: *c, choice: choice}
	if err := r.prepare(ctx, open); err != nil {
		return VaultResolution{}, err
	}
	r.details = fmt.Sprintf("%s · %s\n%s", c.Path, c.State, r.details)
	r.token = r.approval()
	return r, nil
}

func (r *VaultResolution) approval() string {
	c := r.change
	data, _ := json.Marshal([]any{c.plan.prior, c.local, c.source, c.base, c.raw, r.choice, r.details})
	return string(digest(data))
}

func (r *VaultResolution) prepare(ctx context.Context, open OpenStore) error {
	c := r.change
	switch r.choice {
	case DeferVault:
		r.details = "Deferred. Both copies and the previous agreement stay unchanged."
		return nil
	case StopTracking:
		r.details = "Remove this path from refresh and agent search. Keep all existing copies."
		return nil
	}
	if !c.HasVaultCopy() || c.State == upToDate {
		return errors.New("no eligible change to resolve")
	}
	switch r.choice {
	case KeepLocal:
		if !c.HasPrivateCopy() {
			return errors.New("private copy absent, use unselect or restore from vault")
		}
		pub, err := c.plan.publication(ctx, open, c.ID, &c.local, true)
		if err != nil {
			return err
		}
		if string(pub.before) != c.source.Content || !os.SameFile(c.folder, pub.folder) {
			return errors.New(reviewAgain)
		}
		r.publication = pub
		r.details = pub.Details()
		if c.plan.prior.Repository != "" {
			r.details = "The published body will be searchable in the approved repository.\n" + r.details
		}
	case KeepVault, KeepBoth:
		if err := r.inbound(); err != nil {
			return err
		}
	default:
		return errors.New("choose local, vault, both, unselect or defer")
	}
	return nil
}

func (r *VaultResolution) inbound() error {
	c := r.change
	if _, err := service.Reconcile(c.source, models.Memory{}, ""); err != nil {
		return err
	}
	r.details = "Replace the private copy with the selected Markdown. The vault file stays unchanged.\n"
	if r.choice == KeepBoth {
		if !c.HasPrivateCopy() {
			return errors.New("no private copy to retain")
		}
		copyNote := c.local
		copyNote.ID = models.StableID(
			"obsidian",
			copyNote.Scope,
			"copy\x00"+c.ID+"\x00"+strconv.FormatInt(copyNote.Revision, 10),
		)
		copyNote.Path = copyNote.Scope.Prefix() + "/notes/obsidian/" + copyNote.ID + ".md"
		copyNote.Source.Format = "snapshot"
		copyNote.Revision = 1
		r.copyNote = &copyNote
		r.details += "Also retain this private revision as an inactive copy " + copyNote.ID + ".\n"
	}
	if c.plan.prior.Repository != "" && r.movedTo == "" {
		r.details += "The selected vault body will be searchable in the approved repository.\n"
	}
	r.details += r.inboundDiff()
	return nil
}

// Apply rechecks the connection, selected bytes, revision and both baselines.
func (r *VaultResolution) Apply(ctx context.Context, open OpenStore) error {
	if r.choice == DeferVault {
		return nil
	}
	c := r.change
	list, err := c.plan.Changes(ctx, open)
	if err != nil {
		return err
	}
	for _, fresh := range list {
		if fresh.ID != c.ID {
			continue
		}
		check, err := r.previewAgain(ctx, open, fresh)
		if err != nil || check.token != r.token || !os.SameFile(fresh.folder, c.folder) {
			return errors.New(reviewAgain)
		}
		return r.commit(ctx, open)
	}
	return errors.New(reviewAgain)
}

func (r *VaultResolution) commit(ctx context.Context, open OpenStore) error {
	c := r.change
	if err := ctx.Err(); err != nil {
		return err
	}
	switch r.choice {
	case StopTracking:
		return c.unselect()
	case KeepLocal:
		return r.publication.Apply(ctx, open)
	}
	db, err := open(ctx, c.plan.prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	src := c.source
	src.Revision = c.local.Revision + 1
	src.Updated = time.Now().UTC()
	change := service.Change{Memory: src, Expected: c.local.Revision}
	if err = db.SaveVaultAgreement(ctx, vaultRoot(c.plan.prior), change, r.copyNote); err != nil {
		return err
	}
	if r.movedTo != "" {
		if err = c.plan.prefs.SaveVault(c.movedSelection(r.movedTo)); err != nil {
			return errors.New("private copy moved but selection changed, reconnect the new path")
		}
	}
	return nil
}

func (c *VaultChange) unselect() error {
	v := c.plan.prior
	v.Bindings = maps.Clone(v.Bindings)
	delete(v.Bindings, c.Path)
	v.Notes = slices.DeleteFunc(slices.Clone(v.Notes), func(name string) bool { return name == c.Path })
	if len(v.Notes) == 0 {
		v.Repository = ""
	}
	return c.plan.prefs.SaveVault(v)
}
