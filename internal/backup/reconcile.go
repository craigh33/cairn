package backup

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const chooseRemote = "remote"

// Merge retains each unresolved item on its original side of the exchange.
type Merge struct {
	Local, Remote               Inventory
	Agreement                   map[string]string
	Incoming, Outgoing, Pending []string
	PathConflicts               []string
	Deadlines                   map[string]DeadlineChange
}

// DeadlineChange binds a reviewed generation change to both exact note revisions.
type DeadlineChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// Replay rebuilds only the approved outgoing items after the merged library
// was installed locally. Resolving the same conflict twice would advance its revision.
func (m *Merge) Replay(base map[string]string) error {
	left, err := splitInventory(m.Local)
	if err != nil {
		return err
	}
	right, err := splitInventory(m.Remote)
	if err != nil {
		return err
	}
	for _, key := range m.Outgoing {
		item := left.items[key]
		if item.digest() != m.Agreement[key] || item.retired == nil && strings.HasPrefix(base[key], "retired/") {
			return errors.New("outgoing Git sync item changed, review again")
		}
		right.items[key] = item
	}
	m.Remote, err = right.inventory(len(m.Outgoing) > 0)
	return err
}

// A skill and its assets move together. A marker occupies its original note's key.
type syncItem struct {
	projects []models.ProjectIdentity
	entry    *models.Entry
	retired  *models.Retirement
	module   *models.Plugin
	files    []models.File
}

type syncTree struct {
	items    map[string]syncItem
	original Inventory
	version  int
}

// ResumeRemovals omits unchanged settings and leftover assets from reviewed
// deletions. Edits to other entries remain independent.
func ResumeRemovals(local Inventory, removals, agreement map[string]string) Inventory {
	if len(removals) == 0 {
		return local
	}
	tree, err := splitInventory(local)
	if err != nil {
		return local
	}
	omit := map[string]bool{
		config.PreferencesFile: local.settingsHash != "" && removals[config.PreferencesFile] == local.settingsHash &&
			agreement["settings"] == "",
	}
	for key, item := range tree.items {
		if item.entry == nil || item.entry.Kind != models.Bundle {
			continue
		}
		var leftovers []string
		kept := item.files[:0]
		for _, f := range item.files {
			if hash, ok := removals[f.Path]; ok && hash == fmt.Sprintf("%x", sha256.Sum256(f.Data)) {
				leftovers = append(leftovers, f.Path)
				continue
			}
			kept = append(kept, f)
		}
		item.files = kept
		if len(leftovers) == 0 || item.digest() != agreement[key] {
			continue
		}
		for _, name := range leftovers {
			omit[name] = true
		}
	}
	local.Files = slices.DeleteFunc(slices.Clone(local.Files), func(f models.File) bool { return omit[f.Path] })
	return local
}

// Reconcile merges two checked portable inventories using their last per-item
// agreement. Only an explicit review may select a side of a conflict.
func Reconcile(
	local, remote Inventory,
	agreement map[string]string,
	review bool,
	choices map[string]string,
) (Merge, error) {
	left, err := splitInventory(local)
	if err != nil {
		return Merge{}, err
	}
	right, err := splitInventory(remote)
	if err != nil {
		return Merge{}, err
	}
	m := Merge{Agreement: make(map[string]string), Deadlines: make(map[string]DeadlineChange)}
	maps.Copy(m.Agreement, agreement)
	keys := make(map[string]bool)
	for k := range left.items {
		keys[k] = true
	}
	for k := range right.items {
		keys[k] = true
	}
	for k := range agreement {
		keys[k] = true
	}
	for k, v := range choices {
		if !review || !keys[k] || v != "local" && v != chooseRemote {
			return Merge{}, errors.New("invalid Git sync choice")
		}
	}
	conflicts := left.pathConflicts(right)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if conflicts[key] && left.items[key].retired == nil && right.items[key].retired == nil {
			if choices[key] != "" {
				return Merge{}, errors.New("move or retire an entry to resolve the Git sync path conflict")
			}
			m.Pending = append(m.Pending, key)
			m.PathConflicts = append(m.PathConflicts, key)
			continue
		}
		if err = m.reconcileItem(key, left, right, agreement[key], review, choices[key]); err != nil {
			return Merge{}, err
		}
	}
	m.Local, err = left.inventory(len(m.Incoming) > 0)
	if err != nil {
		return Merge{}, err
	}
	m.Remote, err = right.inventory(len(m.Outgoing) > 0)
	return m, err
}

func (t syncTree) pathConflicts(other syncTree) map[string]bool {
	owners := make(map[string]string)
	blocked := make(map[string]bool)
	for _, side := range []syncTree{t, other} {
		for key, item := range side.items {
			if item.entry == nil {
				continue
			}
			name := filesystem.PortablePathKey(item.entry.Path)
			if owner := owners[name]; owner != "" && owner != key {
				blocked[owner], blocked[key] = true, true
			}
			owners[name] = key
		}
	}
	for name, key := range owners {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if owner := owners[parent]; owner != "" && owner != key {
				blocked[owner], blocked[key] = true, true
			}
		}
	}
	return blocked
}

func splitInventory(i Inventory) (syncTree, error) {
	t := syncTree{original: i, items: map[string]syncItem{}}
	if len(i.Private)+len(i.Corrections)+i.Skipped > 0 {
		return t, errors.New("git sync needs a complete portable library without private selections")
	}
	if len(i.Files) == 0 {
		return t, nil
	}
	if err := i.validate(); err != nil {
		return t, err
	}
	var manifest models.Manifest
	files := make(map[string]models.File)
	for _, f := range i.Files {
		switch f.Path {
		case manifestName:
			decoder := json.NewDecoder(bytes.NewReader(f.Data))
			decoder.DisallowUnknownFields()
			if f.Executable || !json.Valid(f.Data) || decoder.Decode(&manifest) != nil {
				return t, errors.New("invalid Git sync manifest")
			}
		case config.PreferencesFile:
			t.items["settings"] = syncItem{files: []models.File{f}}
		default:
			files[f.Path] = f
		}
	}
	if err := manifest.Validate(); err != nil {
		return t, err
	}
	t.version = manifest.Version
	slices.SortFunc(manifest.Projects, func(a, b models.ProjectIdentity) int {
		return cmp.Compare(a.Remote, b.Remote)
	})
	for _, identity := range manifest.Projects {
		key := "project/" + identity.Project
		item := t.items[key]
		item.projects = append(item.projects, identity)
		t.items[key] = item
	}
	for _, ref := range manifest.Plugins {
		t.items["module/"+ref.ID] = syncItem{module: &ref}
	}
	for _, r := range manifest.Retired {
		t.items["entry/"+r.ID] = syncItem{retired: &r}
	}
	if err := t.entries(manifest.Entries, files); err != nil {
		return t, err
	}
	return t, nil
}

func (t syncTree) entries(entries []models.Entry, files map[string]models.File) error {
	owners := map[string]string{}
	for _, e := range entries {
		owners[e.Path] = e.ID
		t.items["entry/"+e.ID] = syncItem{entry: &e}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		id := owners[name]
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if owner := owners[parent]; owner != "" {
				if id != "" {
					return errors.New("overlapping Git sync entries")
				}
				id = owner
			}
		}
		key := "entry/" + id
		item := t.items[key]
		if item.entry == nil || (item.entry.Kind == models.Bundle) == (item.entry.Path == name) {
			return errors.New("unowned Git sync file")
		}
		item.files = append(item.files, files[name])
		t.items[key] = item
	}
	for _, e := range entries {
		if len(t.items["entry/"+e.ID].files) == 0 {
			return errors.New("missing Git sync entry")
		}
	}
	return nil
}

func (i syncItem) digest() string {
	if i.retired == nil && i.module == nil && i.entry == nil && len(i.projects)+len(i.files) == 0 {
		return ""
	}
	files := Inventory{Files: i.files}
	data, err := json.Marshal([]any{i.entry, i.retired, i.module, i.projects, files.Digest()})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if i.retired != nil {
		return "retired/" + digest
	}
	return digest
}

func (m *Merge) reconcileItem(key string, left, right syncTree, base string, review bool, choice string) error {
	l, r := left.items[key], right.items[key]
	ld, rd := l.digest(), r.digest()
	next, hold, err := l.merge(r, ld, rd, base, review, choice)
	if err != nil {
		return err
	}
	if hold {
		if ld != "" || rd != "" {
			m.Pending = append(m.Pending, key)
		}
		return nil
	}
	if choice != "" && l.entry != nil && next.entry != nil && l.entry.Expiry != nil &&
		next.entry.Expiry != nil && *l.entry.Expiry != *next.entry.Expiry {
		before, e := service.Fingerprint(models.Memory{Entry: *l.entry, Content: string(l.files[0].Data)})
		if e != nil {
			return e
		}
		after, e := service.Fingerprint(models.Memory{Entry: *next.entry, Content: string(next.files[0].Data)})
		if e != nil {
			return e
		}
		m.Deadlines[l.entry.ID] = DeadlineChange{Before: before, After: after}
	}
	digest := next.digest()
	if digest != "" {
		m.Agreement[key] = digest
	} else {
		delete(m.Agreement, key)
	}
	if ld != digest {
		m.Incoming = append(m.Incoming, key)
		left.items[key] = next
	}
	if rd != digest {
		m.Outgoing = append(m.Outgoing, key)
		right.items[key] = next
	}
	return nil
}

func (i syncItem) merge(r syncItem, ld, rd, base string, review bool, choice string) (syncItem, bool, error) {
	if ld == rd {
		if choice != "" {
			return i, false, errors.New("git sync choice is no longer needed")
		}
		if strings.HasPrefix(base, "retired/") && i.retired == nil {
			return i, true, nil
		}
		return i, false, nil
	}
	if i.retired != nil || r.retired != nil {
		return i.mergeRetirement(r, choice)
	}
	if strings.HasPrefix(base, "retired/") {
		return i, true, nil
	}
	conflict := ld != base && rd != base || base != "" && (rd == "" || ld == "")
	source, target := r, i
	if rd == base {
		source, target = i, r
	}
	if source.entry != nil && target.entry != nil && source.entry.Kind == models.Note &&
		source.entry.Revision <= target.entry.Revision {
		conflict = true
	}
	if conflict {
		return i.resolve(r, choice)
	}
	if choice != "" {
		return i, false, errors.New("review this one-sided Git sync change without selecting a winner")
	}
	if !review && !source.automatic(target) {
		return i, true, nil
	}
	return source, false, nil
}

func (i syncItem) automatic(old syncItem) bool {
	if i.entry == nil || i.entry.Kind != models.Note || i.files[0].Executable {
		return false
	}
	if old.entry == nil {
		return len(i.entry.Targets) == 0 && i.entry.Activation == ""
	}
	return service.SamePortablePolicy(*i.entry, *old.entry)
}

func (i syncItem) resolve(r syncItem, choice string) (syncItem, bool, error) {
	if choice == "" {
		return i, true, nil
	}
	selected := i
	if choice == chooseRemote {
		selected = r
	}
	if i.entry == nil || r.entry == nil || i.entry.Kind != models.Note && r.entry.Kind != models.Note {
		return selected, false, nil
	}
	local := *i.entry
	// Keep the published generation so other machines can accept the reviewed revision.
	if local.Expiry != nil && r.entry.Expiry != nil && local.Expiry.Generation != "" &&
		r.entry.Expiry.Generation != "" && local.Expiry.At != "" && local.Expiry.At == r.entry.Expiry.At {
		local.Expiry = r.entry.Expiry
	}
	if !service.SamePortablePolicy(local, *r.entry) {
		return i, false, errors.New("resolve differing memory restrictions before Git sync")
	}
	e := *selected.entry
	e.Expiry = r.entry.Expiry
	latest := max(i.entry.Revision, r.entry.Revision)
	if latest == math.MaxInt64 {
		return i, false, errors.New("memory revision limit reached")
	}
	e.Revision = latest + 1
	if e.Updated.Before(i.entry.Updated) {
		e.Updated = i.entry.Updated
	}
	if e.Updated.Before(r.entry.Updated) {
		e.Updated = r.entry.Updated
	}
	selected.entry = &e
	return selected, false, nil
}

func (i syncItem) mergeRetirement(r syncItem, choice string) (syncItem, bool, error) {
	if i.retired != nil && r.retired != nil {
		if choice != "" {
			return i, false, errors.New("unnecessary retirement choice")
		}
		marker, err := i.retired.Merge(*r.retired)
		return syncItem{retired: &marker}, false, err
	}
	marker, other, side := i, r, "local"
	if i.retired == nil {
		marker, other, side = r, i, chooseRemote
	}
	if other.entry == nil {
		if choice != "" {
			return marker, false, errors.New("unnecessary retirement choice")
		}
		return marker, false, nil
	}
	n := models.Memory{Entry: *other.entry, Content: string(other.files[0].Data)}
	if n.Kind != models.Note || marker.retired.ScopeID != models.StableID("retired", n.Scope, "") {
		return marker, false, errors.New("incompatible retired entry")
	}
	if service.MatchesRetirement(*marker.retired, n) {
		if choice != "" {
			return marker, false, errors.New("unnecessary retirement choice")
		}
		return marker, false, nil
	}
	if choice == "" {
		return marker, true, nil
	}
	if choice != side {
		return marker, false, errors.New("save the independent edit separately before choosing retirement")
	}
	hashes, err := service.RetirementFingerprints(n)
	if err != nil {
		return marker, false, err
	}
	updated, err := marker.retired.Merge(models.Retirement{
		ID: n.ID, ScopeID: marker.retired.ScopeID, Revision: n.Revision, Fingerprints: hashes,
	})
	return syncItem{retired: &updated}, false, err
}

func (t syncTree) inventory(changed bool) (Inventory, error) {
	if !changed {
		return t.original, nil
	}
	m := models.Manifest{Version: max(t.version, 1), Entries: []models.Entry{}}
	var out Inventory
	for _, key := range slices.Sorted(maps.Keys(t.items)) {
		i := t.items[key]
		switch {
		case i.entry != nil:
			m.Entries = append(m.Entries, *i.entry)
		case i.module != nil:
			m.Version = 2
			m.Plugins = append(m.Plugins, *i.module)
		case i.retired != nil:
			m.Retired = append(m.Retired, *i.retired)
		case len(i.projects) > 0:
			m.Projects = append(m.Projects, i.projects...)
		}
		out.Files = append(out.Files, i.files...)
	}
	if err := m.Validate(); err != nil {
		return Inventory{}, err
	}
	out.References = m.Plugins
	slices.SortFunc(out.Files, func(a, b models.File) int { return cmp.Compare(a.Path, b.Path) })
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Inventory{}, err
	}
	out.Files = append(out.Files, models.File{Path: manifestName, Data: append(data, '\n')})
	if _, err = splitInventory(out); err != nil {
		return Inventory{}, err
	}
	return out, nil
}
