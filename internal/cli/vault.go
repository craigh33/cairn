package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

// VaultPlan binds a read-only preview to the original local connection.
type VaultPlan struct {
	obsidian.Preview

	prefs config.Settings
	prior config.Vault
	next  config.Vault
}

// OpenVault reads local settings, including when the selected folder is offline.
func OpenVault() (VaultPlan, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return VaultPlan{}, err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return VaultPlan{}, err
	}
	v, err := prefs.Vault()
	return VaultPlan{prefs: prefs, prior: v, next: v}, err
}

// Connected reports whether there is a saved folder.
func (p VaultPlan) Connected() bool { return p.prior.Folder != "" }

// HasSelection reports whether the user chose notes for import or review.
func (p VaultPlan) HasSelection() bool { return p.Connected() && len(p.prior.Notes) > 0 }

// Folder returns the current local path for the private folder picker.
func (p VaultPlan) Folder() string { return p.prior.Folder }

func vaultFolder(prefs config.Settings, dir string) (string, error) {
	if dir == "" || checkNotePath(dir) != nil {
		return "", errors.New("selected Obsidian folder unavailable or linked")
	}
	resolved, err := canonical(dir)
	if err != nil {
		return "", errors.New("choose an existing Obsidian folder")
	}
	return resolved, prefs.CheckVault(resolved)
}

// Destination selects a folder for reviewed publishing without scanning its contents.
func (p VaultPlan) Destination(dir string) (VaultPlan, error) {
	if strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return VaultPlan{}, errors.New("cannot resolve home")
		}
		dir = filepath.Join(home, dir[2:])
	}
	folder, err := vaultFolder(p.prefs, dir)
	if err != nil {
		return VaultPlan{}, err
	}
	p.next.Folder = folder
	p.next.Project, p.next.Repository = "", ""
	p.next.Storage = p.prefs.StorageID()
	p.next.Notes = nil
	p.next.Bindings = nil
	p.Preview = obsidian.Preview{}
	if err = obsidian.CheckFolder(folder); err != nil {
		return VaultPlan{}, err
	}
	return p, nil
}

// Browse discovers available Markdown, with no default grant even on reconnect.
func (p VaultPlan) Browse(ctx context.Context, dir string) (VaultPlan, error) {
	p, err := p.Destination(dir)
	if err != nil {
		return VaultPlan{}, err
	}
	p.Preview, err = obsidian.Scan(ctx, p.next.Folder, nil)
	return p, err
}

// Select freezes the reviewed paths and optionally binds search to this repository.
func (p VaultPlan) Select(names []string, project string, here, agents bool) (VaultPlan, error) {
	p.next.Repository = ""
	if here || agents {
		w, err := currentProject(p.prefs, "")
		if err != nil {
			return VaultPlan{}, err
		}
		if !here && project != w.Project {
			return VaultPlan{}, errors.New("use --here for agent search in this project")
		}
		project = w.Project
		if agents {
			p.next.Repository = w.Repo
		}
	}
	if project != "" && !models.ValidName(project) {
		return VaultPlan{}, errors.New("choose a valid project")
	}
	p.next.Project = project
	return p.selectPaths(names, agents)
}

func (p VaultPlan) selectPaths(names []string, agents bool) (VaultPlan, error) {
	p.next.Notes = nil
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[name] = true
	}
	for _, f := range p.Files {
		if names == nil || wanted[f.Path] {
			p.next.Notes = append(p.next.Notes, f.Path)
			delete(wanted, f.Path)
		}
	}
	if len(wanted) > 0 || len(p.next.Notes) == 0 && (names == nil || agents) {
		return VaultPlan{}, errors.New("select at least one eligible note using its exact relative path")
	}
	if len(p.next.Notes) == 0 {
		p.Preview = obsidian.Preview{}
	}
	return p, nil
}

// Label distinguishes otherwise identical filenames.
func (p VaultPlan) Label(name string) string {
	if p.Duplicates[strings.ToLower(path.Base(name))] {
		return name + " (duplicate title)"
	}
	return name
}

// Details shows the scope and exposure of a selection without absolute paths or content.
func (p VaultPlan) Details() string {
	v := p.next
	scope := "Personal"
	if v.Project != "" {
		scope = "Project " + v.Project
	}
	if len(v.Notes) == 0 && p.Skipped == nil {
		return scope + " · Publish only. No imports or agent access. Review each write separately."
	}
	lines := []string{fmt.Sprintf("%s · %d selected · read-only refresh", scope, len(v.Notes))}
	if p.prefs.Config.Driver != config.SQLite {
		lines = append(lines, "The configured PostgreSQL server receives the complete notes, including properties.")
	}
	if v.Repository != "" {
		lines = append(
			lines,
			"Any agent with project recall in the selected repository can search the body. Matches may reach a hosted model.",
		)
	} else {
		lines = append(lines, "Agent search off. Private copies only.")
	}
	for _, name := range v.Notes {
		lines = append(lines, p.Label(name))
	}
	for _, reason := range slices.Sorted(maps.Keys(p.Skipped)) {
		lines = append(lines, fmt.Sprintf("Skipped %d · %s", p.Skipped[reason], reason))
	}
	return strings.Join(lines, "\n")
}

// Status checks availability without changing the selection or database.
func (p VaultPlan) Status(ctx context.Context) string {
	if !p.Connected() {
		return "No Obsidian folder connected"
	}
	preview, err := scanConnection(ctx, p.prefs, p.prior)
	if err != nil {
		return "Obsidian unavailable · check folder and storage\n" + p.Details()
	}
	p.Preview = preview
	return p.Details()
}

func scanConnection(ctx context.Context, prefs config.Settings, v config.Vault) (obsidian.Preview, error) {
	if v.Storage != prefs.StorageID() || v.Project != "" && !models.ValidName(v.Project) {
		return obsidian.Preview{}, errors.New("review Obsidian for the current storage")
	}
	dir, err := vaultFolder(prefs, v.Folder)
	if err != nil || dir != v.Folder {
		return obsidian.Preview{}, errors.New("selected Obsidian folder unavailable")
	}
	if len(v.Notes) == 0 {
		return obsidian.Preview{}, ctx.Err()
	}
	return obsidian.Scan(ctx, dir, v.Notes)
}

func (p VaultPlan) verify() error {
	current, err := OpenVault()
	if err != nil || !reflect.DeepEqual(current.prior, p.prior) || current.prefs.StorageID() != p.prefs.StorageID() {
		return errors.New("vault or storage changed, review again")
	}
	return nil
}

// Disconnect revokes agent access and stops refresh while retaining private notes.
func (p VaultPlan) Disconnect() error {
	if !p.Connected() {
		return nil
	}
	if err := p.verify(); err != nil {
		return err
	}
	v := p.prior
	v.Folder, v.Project, v.Repository, v.Storage = "", "", "", ""
	v.Notes = nil
	v.Bindings = nil
	return p.prefs.SaveVault(v)
}

// Apply rechecks the selected bytes and imports them before enabling automatic refresh.
func (p VaultPlan) Apply(ctx context.Context, open OpenStore) (SyncReport, error) {
	if err := p.verify(); err != nil {
		return SyncReport{}, err
	}
	preview, err := scanConnection(ctx, p.prefs, p.next)
	if err != nil {
		return SyncReport{}, err
	}
	if len(p.next.Notes) == 0 {
		return SyncReport{}, p.prefs.SaveVault(p.next)
	}
	if !p.matches(preview) {
		return SyncReport{}, errors.New("selected notes changed, review again")
	}
	if open == nil {
		return SyncReport{}, errors.New("private storage unavailable")
	}
	db, err := open(ctx, p.prefs.Config)
	if err != nil {
		return SyncReport{}, err
	}
	defer db.DB.Close()
	current, err := db.List(ctx, models.Scope{Project: p.next.Project})
	if err != nil {
		return SyncReport{}, err
	}
	if err = bindRestored(ctx, &p, db, current, preview.Files); err != nil {
		return SyncReport{}, err
	}
	r := newRefresh(db, current, Workspace{})
	if err = r.importVault(ctx, p.next, preview); err != nil {
		return r.SyncReport, err
	}
	if err = ctx.Err(); err != nil {
		return r.SyncReport, err
	}
	for _, count := range p.Skipped {
		r.Skipped += count
	}
	return r.SyncReport, p.prefs.SaveVault(p.next)
}

func (p VaultPlan) matches(preview obsidian.Preview) bool {
	if len(preview.Files) != len(p.next.Notes) {
		return false
	}
	before := map[string][]byte{}
	for _, f := range p.Files {
		before[f.Path] = f.Data
	}
	for _, f := range preview.Files {
		if !bytes.Equal(f.Data, before[f.Path]) {
			return false
		}
	}
	return true
}

func (r *refresh) vault(ctx context.Context, prefs config.Settings) error {
	v, err := prefs.Vault()
	if err == nil && (v.Folder == "" || len(v.Notes) == 0) {
		return nil
	}
	if err == nil {
		var preview obsidian.Preview
		preview, err = scanConnection(ctx, prefs, v)
		if err == nil {
			return r.importVault(ctx, v, preview)
		}
	}
	r.VaultUnavailable = true
	r.Skipped++
	return ctx.Err()
}

func vaultSource(v config.Vault) string {
	return models.StableID(obsidian.Tool, models.Scope{}, v.Folder)
}

func vaultRoot(v config.Vault) string {
	return filepath.Join(filepath.VolumeName(v.Folder)+string(filepath.Separator), obsidian.Tool, vaultSource(v))
}

func (r *refresh) importVault(ctx context.Context, v config.Vault, preview obsidian.Preview) error {
	before := len(r.Conflicts)
	root := vaultRoot(v)
	r.VaultMissing = preview.Missing
	for _, n := range preview.Skipped {
		r.Skipped += n
	}
	for _, file := range preview.Files {
		n := vaultMemory(v, file)
		if err := r.acceptVault(ctx, root, n); err != nil {
			return err
		}
		r.VaultNotes++
	}
	r.VaultConflicts = len(r.Conflicts) - before
	r.VaultPending = r.VaultConflicts + len(v.Notes) - len(preview.Files) - preview.Missing
	return ctx.Err()
}
