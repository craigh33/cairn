package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Installation stages only the reviewed portable changes against a bound local checkout.
type Installation struct {
	root          string
	dir           os.FileInfo
	plan          *filesystem.Plan
	before, after string
	backup        string
	remove        map[string]string
}

// PrepareInstall refuses to overwrite unrelated files, including untracked skill assets.
func PrepareInstall(prefs config.Settings, before, after Inventory, pending map[string]string) (*Installation, error) {
	if err := after.validate(); err != nil {
		return nil, err
	}
	p := &Installation{root: prefs.Config.Root, before: before.Digest(), after: after.Digest(),
		backup: filepath.Join(prefs.PrivateDir, "backups"), remove: map[string]string{},
		plan: filesystem.NewPlan(prefs.Config.Root)}
	if err := p.plan.BindRoot(); err != nil {
		return nil, err
	}
	dir, err := os.Stat(p.root)
	if err != nil {
		p.Close()
		return nil, err
	}
	p.dir = dir
	if err = p.stage(before, after); err != nil {
		p.Close()
		return nil, err
	}
	if len(pending) == 0 {
		return p, nil
	}
	tracked := map[string]bool{}
	for _, inventory := range []Inventory{before, after} {
		for _, f := range inventory.Files {
			tracked[strings.ToLower(f.Path)] = true
		}
	}
	for name, hash := range pending {
		if !safePath(name) || name != config.PreferencesFile &&
			!strings.HasPrefix(name, "personal/") && !strings.HasPrefix(name, "projects/") {
			p.Close()
			return nil, errors.New("invalid pending removal")
		}
		if !tracked[strings.ToLower(name)] {
			p.remove[name] = hash
		}
	}
	return p, nil
}

// Removals records the reviewed hashes before a new manifest stops tracking the old files.
func (p *Installation) Removals() map[string]string { return maps.Clone(p.remove) }

// Close releases the checkout handle after a review, cancellation or installation.
func (p *Installation) Close() { p.plan.Release() }

func (p *Installation) stage(before, after Inventory) error {
	old := map[string]models.File{}
	for _, f := range before.Files {
		old[f.Path] = f
	}
	var manifest models.File
	for _, f := range after.Files {
		if f.Path == manifestName {
			manifest = f
			continue
		}
		previous, tracked := old[f.Path]
		delete(old, f.Path)
		if tracked && bytes.Equal(previous.Data, f.Data) && previous.Executable == f.Executable {
			continue
		}
		if err := p.stageFile(f, previous, tracked); err != nil {
			return err
		}
	}
	if err := p.stageManifest(before.Files, old[manifestName], manifest); err != nil {
		return err
	}
	delete(old, manifestName)
	for name, f := range old {
		raw, found, err := p.plan.Read(name)
		hash := fmt.Sprintf("%x", sha256.Sum256(raw))
		if err != nil || !found || name == config.PreferencesFile && hash != before.settingsHash ||
			name != config.PreferencesFile && !bytes.Equal(raw, f.Data) {
			return errors.New("local item changed before removal")
		}
		p.remove[name] = hash
	}
	return nil
}

func (p *Installation) stageManifest(files []models.File, prior, manifest models.File) error {
	var m models.Manifest
	if json.Unmarshal(manifest.Data, &m) != nil || m.Validate() != nil {
		return errors.New("invalid merged library")
	}
	for _, e := range m.Entries {
		if e.Kind != models.Bundle ||
			slices.ContainsFunc(files, func(f models.File) bool { return strings.HasPrefix(f.Path, e.Path+"/") }) {
			continue
		}
		if err := p.plan.CheckBundle(e.Path, nil, false); err != nil {
			return err
		}
	}
	if bytes.Equal(manifest.Data, prior.Data) {
		return nil
	}
	return p.stageFile(manifest, prior, true)
}

func (p *Installation) stageFile(next, prior models.File, tracked bool) error {
	data, found, err := p.plan.Read(next.Path)
	if err != nil || found != tracked {
		return errors.New("local file changed or belongs to another application")
	}
	if tracked && next.Path != manifestName && next.Path != config.PreferencesFile {
		return p.plan.ReplaceAsset(next, prior)
	}
	return p.plan.Add(next, data)
}

// Check re-reads the complete portable inventory without consulting the remote.
func (p *Installation) Check(ctx context.Context, installed bool) error {
	if p.plan.CheckRoot() != nil {
		return errors.New("local checkout changed during sync")
	}
	prefs, err := config.ReadSettings(p.root)
	if err != nil {
		return err
	}
	current, err := Build(ctx, prefs, Selection{All: true, Sync: true}, nil)
	if err != nil {
		return err
	}
	expected := p.before
	if installed {
		expected = p.after
	}
	if expected != current.Digest() {
		return errors.New("local portable files changed, review sync again")
	}
	return ctx.Err()
}

// Apply commits grant withdrawals with the manifest, then removes verified old paths.
func (p *Installation) Apply(ctx context.Context, withdrawals *filesystem.Plan) error {
	if err := p.Check(ctx, false); err != nil {
		return err
	}
	if p.before != p.after {
		if err := p.plan.ApplyExclusive(p.backup, withdrawals); err != nil {
			return err
		}
	}
	for name, hash := range p.remove {
		if err := p.plan.RemoveChecked(name, hash, p.dir); err != nil {
			return fmt.Errorf(
				"move %q outside the local library to keep your edits, then retry Git sync: %w",
				name,
				err,
			)
		}
	}
	return p.Check(ctx, true)
}
