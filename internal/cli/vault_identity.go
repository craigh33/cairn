package cli

import (
	"context"
	"errors"
	"slices"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

const nativePath = "native.path"

func vaultMemory(v config.Vault, f models.File) models.Memory {
	n := obsidian.Memory(vaultSource(v), models.Scope{Project: v.Project}, f)
	if id := v.Bindings[f.Path]; id != "" {
		n.ID = id
		n.Path = n.Scope.Prefix() + "/notes/obsidian/" + id + ".md"
	}
	return n
}

func vaultRelinkKey(v config.Vault, name string) string {
	return models.StableID(obsidian.Tool, models.Scope{Project: v.Project}, v.Storage+"\x00"+v.Folder+"\x00"+name)
}

func sameVaultOrigin(n, expected models.Memory) bool {
	return n.Source == expected.Source && n.Scope == expected.Scope && n.Path == expected.Path &&
		n.Extensions[nativePath] == expected.Extensions[nativePath] && slices.Equal(n.Targets, expected.Targets)
}

// Reuse a restored portable ID only on explicit connect. Never infer a
// relationship from a basename, or copy a machine's consent to another.
func bindRestored(
	ctx context.Context,
	p *VaultPlan,
	db *repository.Notes,
	current []models.Memory,
	files []models.File,
) error {
	v := &p.next
	v.Bindings = map[string]string{}
	byPath := map[string][]models.Memory{}
	byID := map[string]string{}
	for _, n := range current {
		if n.Source.Tool == obsidian.Tool && n.Source.Format != "snapshot" {
			byPath[n.Extensions[nativePath]] = append(byPath[n.Extensions[nativePath]], n)
			byID[n.ID] = n.Extensions[nativePath]
		}
	}
	for _, f := range files {
		if v.Folder == p.prior.Folder && v.Project == p.prior.Project && v.Storage == p.prior.Storage &&
			p.prior.Bindings[f.Path] != "" {
			v.Bindings[f.Path] = p.prior.Bindings[f.Path]
			continue
		}
		if err := p.matchRestored(ctx, db, byPath[f.Path], f); err != nil {
			return err
		}
	}
	return allocateVaultIDs(ctx, db, *v, files, byID)
}

// Reserve reviewed moves before assigning replacements, even when a deleted
// private copy is absent from the current selection.
func allocateVaultIDs(
	ctx context.Context,
	db *repository.Notes,
	v config.Vault,
	files []models.File,
	byID map[string]string,
) error {
	for name, id := range v.Bindings {
		byID[id] = name
	}
	for _, id := range v.Relinks {
		if _, present := byID[id]; present {
			continue
		}
		base, err := db.Baseline(ctx, vaultRoot(v), id)
		if err != nil {
			return err
		}
		if base != "" {
			byID[id] = ""
		}
	}
	for _, f := range files {
		if v.Bindings[f.Path] != "" {
			continue
		}
		n := vaultMemory(v, f)
		for owner, ok := byID[n.ID]; ok && owner != f.Path; owner, ok = byID[n.ID] {
			n.ID = models.StableID(obsidian.Tool, n.Scope, "replacement\x00"+n.ID)
			v.Bindings[f.Path] = n.ID
		}
		byID[n.ID] = f.Path
	}
	return checkUniqueIDs(v, files)
}

func checkUniqueIDs(v config.Vault, files []models.File) error {
	seen := map[string]bool{}
	for _, f := range files {
		id := vaultMemory(v, f).ID
		if seen[id] {
			return errors.New("duplicate Obsidian identity, review the selected paths")
		}
		seen[id] = true
	}
	return nil
}

func (p VaultPlan) matchRestored(
	ctx context.Context,
	db *repository.Notes,
	candidates []models.Memory,
	f models.File,
) error {
	v := p.next
	// A reviewed move takes precedence over a previous occupant of the path.
	// Require the vault agreement in this database, even after local deletion.
	if id := v.Relinks[vaultRelinkKey(v, f.Path)]; id != "" {
		base, err := db.Baseline(ctx, vaultRoot(v), id)
		if err != nil {
			return err
		}
		if base != "" {
			v.Bindings[f.Path] = id
			return nil
		}
	}
	// Ordinary notes need no binding. With multiple candidates the derived
	// ID alone cannot tell us which copy a user previously relinked.
	if len(candidates) == 1 && candidates[0].ID == vaultMemory(v, f).ID {
		return nil
	}
	var match string
	for _, n := range candidates {
		v.Bindings[f.Path] = n.ID
		expected := vaultMemory(v, f)
		delete(v.Bindings, f.Path)
		if !sameVaultOrigin(n, expected) {
			continue
		}
		base, err := p.restoredAgreement(ctx, db, n.ID)
		if err != nil {
			return err
		}
		if base == "" {
			continue
		}
		if match != "" {
			return errors.New("ambiguous restored Obsidian notes, review private copies before connecting")
		}
		match = n.ID
	}
	if match != "" {
		v.Bindings[f.Path] = match
	}
	return nil
}

func (p VaultPlan) restoredAgreement(ctx context.Context, db *repository.Notes, id string) (string, error) {
	base, err := db.Baseline(ctx, p.prefs.Config.Root, id)
	if err != nil || base != "" {
		return base, err
	}
	return db.Baseline(ctx, vaultRoot(p.next), id)
}

// An unchanged portable export must not keep conflicting after a vault edit.
func unchangedVaultExport(n, old models.Memory, baseline string) bool {
	if n.Source.Tool != obsidian.Tool || n.Revision == 0 || old.Revision <= n.Revision || baseline == "" {
		return false
	}
	fingerprint, err := service.Fingerprint(n)
	return err == nil && fingerprint == baseline
}

func (r *refresh) confirmVault(ctx context.Context, root string, old models.Memory, baseline string) error {
	raw, err := r.db.SourceDigest(ctx, root, old.ID)
	if err != nil {
		return err
	}
	fp, err := service.Fingerprint(old)
	if err != nil {
		return err
	}
	if fp == baseline && raw == string(digest([]byte(old.Content))) {
		return nil
	}
	return r.db.ConfirmVaultAgreement(ctx, root, old)
}
