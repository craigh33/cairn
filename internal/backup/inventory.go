// Package backup selects the portable files shared by a new config and a Git backup.
package backup

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const manifestName = "cairn.json"

// OmittedPreferences explains how to include project copies in a separate backup.
const OmittedPreferences = "Project preference copies are excluded. Use cairn config export DIR --all to back them up."

// Selection never includes private rows implicitly, including when All is set.
type Selection struct {
	All, Local, Settings, References, Sync bool
	Entries, Modules, Private, Corrections []string
	Pin, Share                             bool
	Accepted                               map[string]string
	Reviewed                               map[string]string // Private entry fingerprints selected in the picker.
}

// CheckSharing keeps implicit selections and private material out of shared pins.
func (s Selection) CheckSharing(extra int) error {
	if s.Share &&
		(s.All || s.Local || s.Settings || s.References || len(s.Modules) == 0 || len(s.Entries)+len(s.Private)+len(s.Corrections)+extra > 0) {
		return errors.New("pin for sharing requires explicit alias/module references only")
	}
	return nil
}

// Inventory holds only reviewed file bytes and references, never source snapshots.
type Inventory struct {
	Disclosure   string          `json:"disclosure,omitempty"`
	Files        []models.File   `json:"files"`
	Repositories []string        `json:"repositories,omitempty"`
	Skipped      int             `json:"skipped"`
	SkippedItems []string        `json:"skipped_items,omitempty"`
	References   []models.Plugin `json:"references,omitempty"`
	Private      []string        `json:"private,omitempty"`
	Corrections  []string        `json:"corrections,omitempty"`
	settingsHash string
}

// Build takes explicit private copies separately from the portable files on disk.
func Build(ctx context.Context, prefs config.Settings, choice Selection, extra []models.Memory) (Inventory, error) {
	out := Inventory{Private: slices.Clone(choice.Private), Corrections: slices.Clone(choice.Corrections)}
	if err := choice.CheckSharing(len(extra)); err != nil {
		return Inventory{}, err
	}
	root := prefs.Config.Root
	plan := filesystem.NewPlan(root)
	m, raw, err := dotfiles.Load(plan)
	if err != nil {
		return Inventory{}, err
	}
	if raw == nil && choice.All {
		return Inventory{}, errors.New("initialise a library before selecting all portable files")
	}
	paths := entryPaths(m.Entries, nil)
	selected, err := out.selectEntries(ctx, root, m.Entries, paths, choice)
	if err != nil {
		return Inventory{}, err
	}
	m.Entries = selected
	if !choice.All {
		m.Retired = nil
		m.Projects = nil
	}
	m.Plugins, err = out.selectModules(m.Plugins, choice)
	if err != nil {
		return Inventory{}, err
	}
	if choice.Share {
		m = models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: m.Plugins}
		out.prepareSharing(m.Plugins)
	}
	out.References = m.Plugins
	for _, note := range extra {
		if _, err = service.Fingerprint(note); err != nil {
			return Inventory{}, err
		}
		if err = out.addEntry(note.Entry, []models.File{{Data: []byte(note.Content)}}); err != nil {
			return Inventory{}, err
		}
		m.Entries = append(m.Entries, note.Entry)
	}
	if err = m.Validate(); err != nil {
		return Inventory{}, err
	}
	if err = out.selectPreferences(ctx, plan, prefs, paths, choice); err != nil {
		return Inventory{}, err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Inventory{}, errors.New("cannot encode portable configuration")
	}
	slices.SortFunc(out.Files, func(a, b models.File) int { return cmp.Compare(a.Path, b.Path) })
	out.Files = append(out.Files, models.File{Path: manifestName, Data: append(data, '\n')})
	if err = out.validate(); err != nil {
		return Inventory{}, err
	}
	return out, ctx.Err()
}

func entryPaths(entries []models.Entry, roots map[string]string) map[string]int {
	paths := make(map[string]int)
	for key := range roots {
		for name := key; name != "."; name = path.Dir(name) {
			paths[name]++
		}
	}
	for _, entry := range entries {
		for name := strings.ToLower(entry.Path); name != "."; name = path.Dir(name) {
			paths[name]++
		}
	}
	return paths
}

func (out *Inventory) selectEntries(
	ctx context.Context,
	root string,
	entries []models.Entry,
	paths map[string]int,
	s Selection,
) ([]models.Entry, error) {
	wanted := make(map[string]bool)
	for _, id := range s.Entries {
		wanted[id] = true
	}
	selected := make([]models.Entry, 0, len(entries))
	all := s.All || s.Local
	for _, entry := range entries {
		if !all && !wanted[entry.ID] || slices.Contains(s.Private, entry.ID) {
			out.skip("Portable entry " + entry.ID)
			continue
		}
		delete(wanted, entry.ID)
		if paths[strings.ToLower(entry.Path)] > 1 {
			return nil, errors.New("separate overlapping manifest entries before export")
		}
		item, err := dotfiles.ReadEntry(ctx, root, entry)
		if err != nil {
			return nil, err
		}
		if len(item.Warnings) > 0 {
			return nil, errors.New("review the skill's references before export")
		}
		if err = out.addEntry(entry, item.Files); err != nil {
			return nil, err
		}
		selected = append(selected, entry)
	}
	if len(wanted) != 0 {
		return nil, errors.New("choose existing local entry IDs")
	}
	return selected, nil
}

func (out *Inventory) skip(label string) {
	out.Skipped++
	if service.Sensitive(models.File{Data: []byte(label)}) {
		label = "Sensitive item"
	}
	out.SkippedItems = append(out.SkippedItems, label)
}

func (out *Inventory) addEntry(entry models.Entry, files []models.File) error {
	for key, value := range entry.Extensions {
		if filepath.IsAbs(value) || service.Sensitive(models.File{Path: value, Data: []byte(key + "=" + value)}) {
			return errors.New("remove sensitive metadata before export")
		}
	}
	for _, file := range files {
		if entry.Kind == models.Bundle {
			file.Path = path.Join(entry.Path, file.Path)
		} else {
			file.Path = entry.Path
		}
		out.Files = append(out.Files, file)
	}
	return nil
}

func (out *Inventory) selectModules(plugins []models.Plugin, s Selection) ([]models.Plugin, error) {
	wanted := make(map[string]bool)
	for _, key := range s.Modules {
		wanted[key] = true
	}
	var selected []models.Plugin
	for _, plugin := range plugins {
		var keep []models.ModuleSelection
		for _, m := range plugin.Modules {
			key := plugin.ID + "/" + m.ID
			if !s.All && !s.References && !wanted[key] {
				out.skip("Reference " + key)
				continue
			}
			delete(wanted, key)
			keep = append(keep, m)
		}
		if len(keep) == 0 {
			continue
		}
		if s.Pin || s.Share {
			ref, err := acceptedRef(plugin.ID, keep, s.Accepted)
			if err != nil {
				return nil, err
			}
			plugin.Ref = ref
		}
		plugin.Modules = keep
		selected = append(selected, plugin)
		ref := plugin.Repo
		if plugin.Ref != "" {
			ref += " @ " + plugin.Ref
		}
		out.Repositories = append(out.Repositories, ref)
	}
	if len(wanted) != 0 {
		return nil, errors.New("choose existing module references as alias/module")
	}
	return selected, nil
}

func (out *Inventory) prepareSharing(plugins []models.Plugin) {
	out.Disclosure = "Even repository, project and module names can disclose confidential work. Share only references you have checked."
	out.SkippedItems = nil
	slices.Sort(out.Repositories)
	slices.SortFunc(plugins, func(a, b models.Plugin) int { return cmp.Compare(a.ID, b.ID) })
	for _, plugin := range plugins {
		slices.SortFunc(plugin.Modules, func(a, b models.ModuleSelection) int { return cmp.Compare(a.ID, b.ID) })
		for _, m := range plugin.Modules {
			slices.Sort(m.Entries)
			slices.Sort(m.Providers)
		}
	}
}

func acceptedRef(alias string, modules []models.ModuleSelection, accepted map[string]string) (string, error) {
	const sha1Digits, sha256Digits = 40, 64
	var ref string
	for _, m := range modules {
		commit := accepted[alias+"/"+m.ID]
		if _, err := hex.DecodeString(
			commit,
		); err != nil || len(commit) != sha1Digits && len(commit) != sha256Digits ||
			ref != "" && ref != commit {
			return "", errors.New("pin only modules with the same accepted repository revision and no pending changes")
		}
		ref = commit
	}
	return ref, nil
}

func (out *Inventory) selectPreferences(
	ctx context.Context,
	plan *filesystem.Plan,
	prefs config.Settings,
	paths map[string]int,
	choice Selection,
) error {
	if choice.All || choice.Settings {
		if err := out.settings(plan, prefs); err != nil {
			return err
		}
	}
	if !choice.All || choice.Sync {
		out.Disclosure = strings.TrimSpace(out.Disclosure + " " + OmittedPreferences)
		return nil
	}

	dirs, err := plan.Directories("projects")
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if err = ctx.Err(); err != nil {
			return err
		}
		project := path.Base(dir)
		name := (dotfiles.PreferenceCopies{Project: project}).Path()
		if !models.ValidName(project) || paths[strings.ToLower(name)] > 0 || !plan.Exists(name) {
			continue
		}
		copies, _, readErr := dotfiles.ReadPreferences(plan, project)
		if readErr != nil {
			return readErr
		}
		file, encodeErr := copies.File()
		if encodeErr != nil {
			return encodeErr
		}
		out.Files = append(out.Files, file)
		out.Disclosure = "Anyone with access to this backup can read exported project preferences. Restored copies stay inactive until reviewed."
	}
	return nil
}

func (out *Inventory) settings(plan *filesystem.Plan, prefs config.Settings) error {
	raw, exists, err := plan.Read(config.PreferencesFile)
	if err != nil || !exists {
		return err
	}
	if service.Sensitive(models.File{Path: config.PreferencesFile, Data: raw}) {
		return errors.New("review potentially sensitive settings")
	}
	// Re-encode the validated allowlist. Comments and machine settings cannot travel.
	out.settingsHash = fmt.Sprintf("%x", sha256.Sum256(raw))
	data, err := toml.Marshal(prefs.Portable)
	if err != nil {
		return errors.New("invalid portable preferences")
	}
	out.Files = append(out.Files, models.File{Path: config.PreferencesFile, Data: data})
	return nil
}

func (out *Inventory) validate() error {
	names := make(map[string]bool)
	for _, f := range out.Files {
		name := strings.ToLower(f.Path)
		if !safePath(name) || names[name] || privateFile(name, f.Data) || service.Sensitive(f) {
			return errors.New("unsafe, duplicate or potentially sensitive portable file")
		}
		names[name] = true
	}
	for name := range names {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if names[dir] {
				return errors.New("overlapping portable destinations")
			}
		}
	}
	return nil
}

func privateFile(name string, data []byte) bool {
	switch path.Base(name) {
	case "credentials", "credentials.json", "auth.json", "profile.toml", "id_ed25519", "id_rsa":
		return true
	}
	switch path.Ext(name) {
	case ".bak", ".db", ".sqlite", ".sqlite3", ".sqlite-shm", ".sqlite-wal":
		return true
	}
	return bytes.HasPrefix(data, []byte("SQLite format 3\x00"))
}

func safePath(name string) bool {
	if !models.ValidPath(name) || !filepath.IsLocal(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(part, ".git") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

// Digest covers paths, contents and executable bits, including the full manifest.
func (out *Inventory) Digest() string {
	h := sha256.New()
	for _, f := range out.Files {
		fmt.Fprintf(h, "%q %t %x\n", f.Path, f.Executable, sha256.Sum256(f.Data))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Summary omits bodies, credentials and machine-specific source paths.
func (out *Inventory) Summary() string {
	var b bytes.Buffer
	fmt.Fprintf(
		&b,
		"%d files · %d skipped\nAnyone with this copy can read the selected files.\n",
		len(out.Files),
		out.Skipped,
	)
	for _, id := range out.Private {
		fmt.Fprintf(&b, "Private note · %s\n", id)
	}
	for _, key := range out.Corrections {
		fmt.Fprintf(&b, "Detached correction · %s\n", key)
	}
	if len(out.References) > 0 {
		b.WriteString("References need approval on the new machine. Repository names travel with this copy.\n")
	}
	if out.Disclosure != "" {
		b.WriteString(out.Disclosure + "\n")
	}
	states := map[bool]string{true: "enabled", false: "disabled"}
	for _, repo := range out.References {
		fmt.Fprintf(&b, "Repository reference · %s @ %s\n", repo.Repo, cmp.Or(repo.Ref, "default"))
		for _, module := range repo.Modules {
			destinations := cmp.Or(strings.Join(module.Providers, ", "), "private")
			fmt.Fprintf(&b, "%s/%s · %s · %s", repo.ID, module.ID, states[module.Enabled], destinations)
			if module.Project != "" {
				fmt.Fprintf(&b, " · project %s", module.Project)
			}
			if len(module.Entries) > 0 {
				fmt.Fprintf(&b, " · entries %s", strings.Join(module.Entries, ", "))
			}
			if module.Skills {
				b.WriteString(" · skills")
			}
			b.WriteByte('\n')
		}
	}
	for _, f := range out.Files {
		b.WriteString(f.Path)
		if f.Executable {
			b.WriteString(" (executable)")
		}
		b.WriteByte('\n')
	}
	for _, item := range out.SkippedItems {
		fmt.Fprintf(&b, "Skipped · %s\n", item)
	}
	return b.String()
}
