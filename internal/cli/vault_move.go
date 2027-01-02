package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

// CanRelink reports whether the reviewed path was absent and has a retained private revision.
func (c *VaultChange) CanRelink() bool { return c.missing && c.HasPrivateCopy() }

func (c *VaultChange) checkMissing() error {
	root, err := os.OpenRoot(c.plan.prior.Folder)
	if err != nil {
		return errors.New("vault unavailable")
	}
	defer root.Close()
	if _, err = root.Lstat(filepath.FromSlash(c.Path)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot confirm the old path is missing")
	}
	return nil
}

// Relink previews an explicit replacement path. Preserve any divergent
// private revision, and require fresh agent consent for the changed selection.
func (c *VaultChange) Relink(ctx context.Context, name string) (VaultResolution, error) {
	v := c.plan.prior
	if !c.CanRelink() || slices.Contains(v.Notes, name) {
		return VaultResolution{}, errors.New("choose a missing import and an unselected replacement path")
	}
	if err := c.plan.verify(); err != nil {
		return VaultResolution{}, err
	}
	if err := c.checkMissing(); err != nil {
		return VaultResolution{}, err
	}
	files, err := obsidian.Scan(ctx, v.Folder, []string{name})
	if err != nil || len(files.Files) != 1 {
		return VaultResolution{}, errors.New("choose an eligible relative Markdown path")
	}
	next := c.movedSelection(name)
	moved := *c
	moved.source = vaultMemory(next, files.Files[0])
	r := VaultResolution{change: moved, choice: KeepVault, movedTo: name}
	if moved.local.Content != moved.source.Content {
		r.choice = KeepBoth
	}
	if err = r.inbound(); err != nil {
		return VaultResolution{}, err
	}
	r.details = "Relink " + c.Path + " to " + name + ". Turn off agent search for this folder.\n" + r.details
	r.token = r.approval()
	return r, nil
}

func (c *VaultChange) movedSelection(name string) config.Vault {
	v := c.plan.prior
	v.Notes = slices.Clone(v.Notes)
	v.Notes[slices.Index(v.Notes, c.Path)] = name
	v.Bindings = maps.Clone(v.Bindings)
	if v.Bindings == nil {
		v.Bindings = map[string]string{}
	}
	delete(v.Bindings, c.Path)
	v.Bindings[name] = c.ID
	v.Relinks = maps.Clone(v.Relinks)
	if v.Relinks == nil {
		v.Relinks = map[string]string{}
	}
	delete(v.Relinks, vaultRelinkKey(v, c.Path))
	v.Relinks[vaultRelinkKey(v, name)] = c.ID
	v.Repository = ""
	return v
}

func (r *VaultResolution) previewAgain(ctx context.Context, open OpenStore, c VaultChange) (VaultResolution, error) {
	if r.movedTo != "" {
		return c.Relink(ctx, r.movedTo)
	}
	return c.Resolve(ctx, open, r.choice)
}

func (r *VaultResolution) inboundDiff() string {
	if r.movedTo != "" {
		return udiff.Unified("private", r.movedTo, r.change.local.Content, r.change.source.Content)
	}
	return r.change.Diff()
}
