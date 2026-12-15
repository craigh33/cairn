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
	for _, n := range current {
		if n.Source.Tool == obsidian.Tool && n.Source.Format != "snapshot" {
			byPath[n.Extensions[nativePath]] = append(byPath[n.Extensions[nativePath]], n)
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
	return checkUniqueIDs(*v, files)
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
	normal := vaultMemory(v, f)
	for _, n := range candidates {
		if n.ID == normal.ID {
			return nil
		}
	}
	for _, n := range candidates {
		v.Bindings[f.Path] = n.ID
		if !sameVaultOrigin(n, vaultMemory(v, f)) {
			delete(v.Bindings, f.Path)
			continue
		}
		base, err := db.Baseline(ctx, p.prefs.Config.Root, n.ID)
		if err != nil {
			return err
		}
		if base == "" && n.Content == normal.Content {
			base, err = db.Baseline(ctx, vaultRoot(v), n.ID)
			if err != nil {
				return err
			}
		}
		if base == "" {
			delete(v.Bindings, f.Path)
			continue
		}
		if len(candidates) > 1 {
			return errors.New("ambiguous restored Obsidian notes, review private copies before connecting")
		}
		return nil
	}
	return nil
}

// An unchanged portable export must not keep conflicting after a vault edit.
func unchangedVaultExport(n, old models.Memory, baseline string) bool {
	if n.Source.Tool != obsidian.Tool || n.Revision == 0 || old.Revision <= n.Revision || baseline == "" {
		return false
	}
	fingerprint, err := service.Fingerprint(n)
	return err == nil && fingerprint == baseline
}

func (r *refresh) confirmRefresh(ctx context.Context, root string, n, old models.Memory, baseline string) error {
	if n.Source.Tool != obsidian.Tool || n.Revision != 0 {
		if baseline == "" {
			return r.db.RecordBaseline(ctx, root, old)
		}
		return nil
	}
	raw, err := r.db.SourceDigest(ctx, root, n.ID)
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

func (r *refresh) saveRefresh(ctx context.Context, root string, n models.Memory, change service.Change) error {
	if n.Source.Tool == obsidian.Tool && n.Revision == 0 {
		return r.db.SaveVaultAgreement(ctx, root, change, nil)
	}
	return r.db.SaveSynced(ctx, root, change)
}
