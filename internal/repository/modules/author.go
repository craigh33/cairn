package modules

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// An author checksum flags edits made without updating a revision. It is
// bookkeeping for the publisher and never changes a subscriber's policy.
const contentKey = "cairn.content"

func contentDigest(files []models.File) string {
	sum := sha256.New()
	for _, f := range files {
		fmt.Fprintf(sum, "%s\x00%t\x00%d\x00", f.Path, f.Executable, len(f.Data))
		sum.Write(f.Data)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// Publication changes one named module, retaining all other declarations.
type Publication struct {
	Dir     string
	ID      string
	Name    string
	Licence string // Reviewed README terms, never written to the catalogue.
	Entries []models.Artifact
	Remove  []string
	Repair  bool
}

// Draft holds an exact reviewed publication and its previous content.
type Draft struct {
	count, total int
	Module       Module
	Directory    string
	Previous     []models.Artifact
	RemovedPaths []string
	Updating     bool
	Code         string
	plan         *filesystem.Plan
	deleted      []models.File
	input        Publication
}

// Close releases the directory held during a review.
func (d *Draft) Close() { d.plan.Release() }

// Prepare previews an addition, replacement or explicit removal. No files are created.
func (p Publication) Prepare(ctx context.Context) (Draft, error) {
	if !models.ValidName(p.ID) || !printable(p.Name) || p.Name != strings.TrimSpace(p.Name) || p.Dir == "" {
		return Draft{}, errors.New("choose a valid module ID, name and destination")
	}
	dir, err := filepath.Abs(p.Dir)
	if err != nil {
		return Draft{}, errors.New("invalid module destination")
	}
	p.Dir = dir
	d := Draft{input: p, Directory: dir, plan: filesystem.NewPlan(dir)}
	if err = d.plan.BindRoot(); err != nil {
		return Draft{}, err
	}
	anchor := dir
	for {
		if _, err = os.Stat(anchor); !os.IsNotExist(err) || filepath.Dir(anchor) == anchor {
			break
		}
		anchor = filepath.Dir(anchor)
	}
	identity, err := filesystem.DirectoryID(anchor)
	if err != nil {
		d.Close()
		return Draft{}, err
	}
	if err = d.prepare(ctx, anchor, identity); err != nil {
		d.Close()
		return Draft{}, err
	}
	for _, item := range slices.Concat(d.Previous, p.Entries) {
		for key, value := range item.Extensions {
			if filepath.IsAbs(value) || service.Sensitive(models.File{Path: value, Data: []byte(key + "=" + value)}) {
				d.Close()
				return Draft{}, errors.New("remove sensitive metadata before publishing")
			}
		}
	}
	return d, nil
}

func (d *Draft) prepare(ctx context.Context, anchor, identity string) error {
	p := d.input
	oldIndex, found, err := d.plan.ReadLimit(indexFile, maxFile)
	if err != nil {
		return err
	}
	r := reader{ctx: ctx, dir: p.Dir, sum: sha256.New(), author: true}
	list := catalogue{Version: 1}
	if found {
		list, err = r.index()
		if err != nil {
			return err
		}
	} else if d.plan.Exists(manifestFile) || d.plan.Exists(".cairn/"+manifestFile) {
		return errors.New("choose a separate directory from an existing personal library or standalone module")
	}
	loc := slices.IndexFunc(list.Modules, func(m declaration) bool { return strings.EqualFold(m.ID, p.ID) })
	if loc < 0 {
		loc = len(list.Modules)
		list.Modules = append(list.Modules, declaration{ID: p.ID, Name: p.ID, Path: "modules/" + p.ID})
	} else if list.Modules[loc].ID != p.ID {
		return errors.New("module ID differs only by case")
	}
	if p.Name != "" {
		list.Modules[loc].Name = p.Name
	}
	m := list.Modules[loc]
	d.Module = Module{ID: m.ID, Name: m.Name, Path: m.Path}
	prior, exists, err := d.plan.ReadLimit(path.Join(m.Path, manifestFile), maxFile)
	if err != nil {
		return err
	}
	if exists {
		d.Updating = true
		r.readModule(&d.Module)
		if len(d.Module.Warnings) > 0 {
			return errors.New(d.Module.Warnings[0])
		}
		d.Previous = slices.Clone(d.Module.Entries)
	}
	if err = d.merge(); err != nil {
		return err
	}
	if err = d.stage(prior); err != nil {
		return err
	}
	if err = d.stageIndex(list, oldIndex, exists); err != nil {
		return err
	}
	fields := []any{p.Dir, anchor, identity, p.ID, p.Name, p.Remove, p.Repair, p.Entries}
	if p.Licence != "" {
		fields = append(fields, p.Licence)
	}
	meta, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	r.sum.Write(meta)
	for _, entry := range p.Entries {
		r.sum.Write([]byte(contentDigest(entry.Files)))
	}
	d.Code = hex.EncodeToString(r.sum.Sum(nil))
	return ctx.Err()
}

func (d *Draft) stageIndex(list catalogue, old []byte, exists bool) error {
	paths := map[string]string{}
	for _, m := range list.Modules {
		if !reserve(paths, m.Path) {
			return errors.New("overlapping module root")
		}
	}
	if len(list.Modules) > maxModules {
		return errors.New("too many modules")
	}
	var prior catalogue
	if old != nil && decode(old, &prior) {
		declared := slices.ContainsFunc(prior.Modules, func(m declaration) bool { return m.ID == d.input.ID })
		if declared != exists {
			return errors.New("module path already occupied or declared module missing")
		}
		if slices.Equal(prior.Modules, list.Modules) {
			return nil
		}
	} else if exists {
		return errors.New("module already exists without a catalogue")
	}
	return stageJSON(d.plan, indexFile, list, old)
}

func stageJSON(plan *filesystem.Plan, name string, value any, old []byte) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil || len(data) > maxFile || service.Sensitive(models.File{Data: data}) {
		return errors.New("check manifest size, private paths and sensitive metadata")
	}
	return plan.Add(models.File{Path: name, Data: append(data, '\n')}, old)
}

func (d *Draft) merge() error {
	seen := map[string]bool{}
	for _, id := range d.input.Remove {
		idx := slices.IndexFunc(d.Module.Entries, func(a models.Artifact) bool { return a.ID == id })
		if idx < 0 {
			return errors.New("choose a known entry to remove")
		}
		seen[strings.ToLower(id)] = true
		d.Module.Entries = slices.Delete(d.Module.Entries, idx, idx+1)
	}
	for _, item := range d.input.Entries {
		id := strings.ToLower(item.ID)
		if seen[id] {
			return errors.New("choose each entry only once")
		}
		seen[id] = true
		idx := slices.IndexFunc(d.Module.Entries, func(a models.Artifact) bool { return a.ID == item.ID })
		if idx < 0 {
			if slices.ContainsFunc(
				d.Module.Entries,
				func(a models.Artifact) bool { return strings.EqualFold(a.ID, item.ID) },
			) {
				return errors.New("entry ID differs only by case")
			}
			if item.Kind == models.Bundle && (!safePath(item.Path) ||
				d.plan.CheckBundle(path.Join(d.Module.Path, item.Path), nil, false) != nil) {
				return errors.New("skill destination already occupied")
			}
			d.Module.Entries = append(d.Module.Entries, item)
			continue
		}
		prior := d.Module.Entries[idx]
		if prior.Kind != item.Kind || prior.Source != item.Source || prior.Scope != item.Scope {
			return errors.New("existing entry has another origin or scope")
		}
		item.Path = prior.Path
		d.Module.Entries[idx] = item
	}
	return nil
}

func (d *Draft) stage(prior []byte) error {
	manifest := models.Manifest{Version: 1, Entries: []models.Entry{}}
	oldFiles := map[string]models.File{}
	byID := map[string]models.Artifact{}
	for _, item := range d.Previous {
		byID[item.ID] = item
		for _, file := range item.Files {
			file.Path = d.destination(item, file.Path)
			oldFiles[file.Path] = file
		}
	}
	paths := map[string]string{manifestFile: ""}

	for i, item := range d.Module.Entries {
		if !safePath(item.Path) || !reserve(paths, item.Path) || len(item.Files) == 0 {
			return errors.New("unsafe or conflicting entry paths")
		}
		old, known := byID[item.ID]
		var err error
		item, err = revision(item, old, known, d.input.Repair)
		if err != nil {
			return err
		}
		d.Module.Entries[i] = item
		manifest.Entries = append(manifest.Entries, item.Entry)
		if err = d.stageFiles(item, oldFiles); err != nil {
			return err
		}
	}
	if err := manifest.Validate(); err != nil {
		return err
	}
	d.RemovedPaths = slices.Sorted(maps.Keys(oldFiles))
	for _, name := range d.RemovedPaths {
		d.deleted = append(d.deleted, oldFiles[name])
	}
	return stageJSON(d.plan, path.Join(d.Module.Path, manifestFile), manifest, prior)
}

func (d *Draft) stageFiles(item models.Artifact, oldFiles map[string]models.File) error {
	for _, file := range item.Files {
		d.count++
		d.total += len(file.Data)
		if !safePath(file.Path) || len(file.Data) > maxFile || d.count > maxFiles || d.total > maxTotal ||
			service.Sensitive(file) {
			return errors.New("check file limits, unsafe names and private content")
		}
		file.Path = d.destination(item, file.Path)
		previous, exists := oldFiles[file.Path]
		if !exists && d.plan.Exists(file.Path) {
			return errors.New("untracked file at module destination")
		}
		if exists && item.Kind == models.Bundle {
			if err := d.plan.ReplaceAsset(file, previous); err != nil {
				return err
			}
		} else if err := d.plan.Add(file, previous.Data); err != nil {
			return err
		}
		delete(oldFiles, file.Path)
	}
	return nil
}

func (d *Draft) destination(item models.Artifact, file string) string {
	name := path.Join(d.Module.Path, item.Path)
	if item.Kind == models.Bundle {
		return path.Join(name, file)
	}
	return name
}

func revision(item, old models.Artifact, known, repair bool) (models.Artifact, error) {
	if item.Kind == models.Note {
		if len(item.Files) != 1 || !strings.EqualFold(path.Ext(item.Path), ".md") {
			return item, errors.New("expected a Markdown note")
		}
		data := item.Files[0].Data
		if !utf8.Valid(data) || len(bytes.TrimSpace(data)) == 0 || bytes.ContainsRune(data, 0) {
			return item, errors.New("expected a nonempty Markdown note")
		}
		item.Files = []models.File{{Path: path.Base(item.Path), Data: item.Files[0].Data}}
	} else if item.Kind != models.Bundle || validateSkill(item) != nil {
		return item, errors.New("select a valid, complete skill bundle")
	}
	item.Extensions = maps.Clone(item.Extensions)
	if item.Extensions == nil {
		item.Extensions = map[string]string{}
	}
	item.Extensions[contentKey] = contentDigest(item.Files)
	if known {
		sum := contentDigest(old.Files)
		if recorded := old.Extensions[contentKey]; recorded != "" && sum != recorded && !repair {
			return item, errors.New("hand-edited module, preview --repair before updating")
		} else if recorded == "" {
			extensions := make(map[string]string, len(old.Extensions)+1)
			maps.Copy(extensions, old.Extensions)
			extensions[contentKey] = sum
			old.Extensions = extensions
		}
		if service.SamePortablePolicy(old.Entry, item.Entry) && slices.Equal(old.Tags, item.Tags) &&
			sum == item.Extensions[contentKey] {
			return old, nil
		}
		item.Revision = old.Revision + 1
	} else {
		item.Revision = max(1, item.Revision)
	}
	item.Updated = time.Now().UTC()
	return item, nil
}

// Apply rechecks the source module and writes payloads before publishing the
// manifest. Explicit removals are checked again after the manifest changes.
func (d *Draft) Apply(ctx context.Context, code string) error {
	if code == "" || code != d.Code || d.plan.CheckRoot() != nil {
		return errors.New("module changed, review again")
	}
	check, err := d.input.Prepare(ctx)
	if err != nil {
		return err
	}
	defer check.Close()
	if check.Code != code {
		return errors.New("module changed, review again")
	}
	temp, err := os.MkdirTemp("", "cairn-publish-*")
	if err != nil {
		return errors.New("cannot prepare private write")
	}
	defer os.RemoveAll(temp)
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = d.plan.Apply(temp); err != nil {
		return err
	}
	if len(d.deleted) == 0 {
		return nil
	}
	root, err := os.OpenRoot(d.input.Dir)
	if err != nil {
		return errors.New("cannot reopen reviewed root")
	}
	defer root.Close()
	for _, file := range d.deleted {
		data, ok, readErr := d.plan.ReadLimit(file.Path, maxFile)
		if readErr != nil || !ok || !bytes.Equal(data, file.Data) || root.Remove(file.Path) != nil {
			return errors.New("published manifest, review leftover untracked files")
		}
	}
	return nil
}
