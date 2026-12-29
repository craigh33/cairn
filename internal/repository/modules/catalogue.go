// Package modules reads and publishes inert versioned Cairn catalogues.
package modules

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	indexFile    = "cairn.modules.json"
	manifestFile = "cairn.json"
	maxFile      = 4 << 20
	maxTotal     = 64 << 20
	maxFiles     = 4096
	maxModules   = 256
)

// Snapshot identifies a single revision of a source. A folder has no Git ref.
type Snapshot struct {
	Commit    string   `json:"commit"`
	Ref       string   `json:"ref"`
	Modules   []Module `json:"modules"`
	ancestors map[string]bool
}

// IsAncestor reports whether the selected Git revision contains the prior commit.
// A folder digest only matches itself.
func (s Snapshot) IsAncestor(commit string) bool {
	return commit != "" && (s.Commit == commit || s.ancestors[commit])
}

// Module holds a catalogue declaration and the verified entries of a selected module.
// Failed entries are excluded and reported by relative path.
type Module struct {
	Notes    int               `json:"notes,omitempty"`
	Skills   int               `json:"skills,omitempty"`
	Projects []string          `json:"projects,omitempty"`
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Path     string            `json:"path"`
	Entries  []models.Artifact `json:"entries,omitempty"`
	Warnings []string          `json:"warnings,omitempty"`
	Rejected []models.Artifact `json:"-"`
}

// Select applies the same subscription filters to verified entries and rejected declarations.
func (m Module) Select(commit string, choice models.ModuleSelection) service.ModuleVersion {
	return service.SelectModule(commit, slices.Concat(m.Entries, m.Rejected), choice)
}

type catalogue struct {
	Version int           `json:"version"`
	Modules []declaration `json:"modules"`
}

type declaration struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type reader struct {
	author      bool
	ctx         context.Context
	dir         string
	base        string
	git         *gitTree
	sum         hash.Hash
	files, size int
}

// Source reads catalogues from one resolved Git revision or a local folder.
type Source struct {
	dir      string
	git      *gitTree
	deadline time.Time
}

// Open resolves a repository and ref once. Call Close after the last catalogue.
func Open(ctx context.Context, repo, ref string) (*Source, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	address, local, err := repository(repo)
	if err != nil {
		return nil, err
	}
	if local && !gitSource(address) {
		if ref != "" {
			return nil, errors.New("a folder has no Git ref")
		}
		return &Source{dir: address}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	tree, err := fetchGit(ctx, address, ref, local)
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	return &Source{dir: filepath.Join(tree.dir, "selected"), git: tree, deadline: deadline}, nil
}

// Close releases temporary Git storage. A user's local folder is never removed.
func (s *Source) Close() error {
	s.dir = ""
	if s.git != nil {
		return os.RemoveAll(s.git.dir)
	}
	return nil
}

// Read verifies one catalogue independently within the original fetch deadline.
func (s *Source) Read(ctx context.Context, subdir string, selected []string) (Snapshot, error) {
	if s.dir == "" || subdir != "" && !safePath(subdir) {
		return Snapshot{}, errors.New("invalid catalogue directory")
	}
	if s.git != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, s.deadline)
		defer cancel()
	}
	return (&reader{ctx: ctx, dir: s.dir, base: subdir, git: s.git}).read(selected)
}

// Fetch lists the declared modules and reads only selected IDs. Use ["*"] for
// all modules and nil for the catalogue and manifest counts alone. A Git source reads committed
// bytes. Use Check to inspect an author's uncommitted files.
func Fetch(ctx context.Context, repo, ref, subdir string, selected []string) (Snapshot, error) {
	if subdir != "" && !safePath(subdir) {
		return Snapshot{}, errors.New("invalid catalogue subdirectory")
	}
	source, err := Open(ctx, repo, ref)
	if err != nil {
		return Snapshot{}, err
	}
	defer source.Close()
	return source.Read(ctx, subdir, selected)
}

// Check validates a local catalogue or a standalone module including uncommitted edits.
func Check(ctx context.Context, dir string) (Snapshot, error) {
	return CheckAt(ctx, dir, "")
}

// CheckAt validates a catalogue below dir without following subdirectory links.
func CheckAt(ctx context.Context, dir, subdir string) (Snapshot, error) {
	if subdir != "" && !safePath(subdir) {
		return Snapshot{}, errors.New("invalid catalogue subdirectory")
	}
	return (&reader{ctx: ctx, dir: dir, base: subdir}).read([]string{"*"})
}

func (r *reader) read(selected []string) (Snapshot, error) {
	r.sum = sha256.New()
	list, err := r.index()
	if err != nil {
		return Snapshot{}, err
	}
	var result Snapshot
	for _, d := range list.Modules {
		if err = r.ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		mod := Module{ID: d.ID, Name: d.Name, Path: d.Path}
		if len(selected) == 0 {
			r.inventory(&mod)
		} else if slices.Contains(selected, "*") || slices.Contains(selected, d.ID) {
			r.readModule(&mod)
		}
		result.Modules = append(result.Modules, mod)
	}
	if r.git == nil {
		result.Commit = hex.EncodeToString(r.sum.Sum(nil))
	} else {
		result.Commit, result.Ref, result.ancestors = r.git.commit, r.git.ref, r.git.ancestors
	}
	return result, r.ctx.Err()
}

func (r *reader) index() (catalogue, error) {
	data, exists, err := r.file(indexFile)
	if err != nil {
		return catalogue{}, errors.New("cannot read safe cairn.modules.json")
	}
	if !exists {
		return r.legacy()
	}
	var list catalogue
	if !decode(data, &list) || service.Sensitive(models.File{Data: data}) || list.Version != 1 ||
		len(list.Modules) == 0 ||
		len(list.Modules) > maxModules {
		return catalogue{}, errors.New("invalid cairn.modules.json, expected a v1 catalogue")
	}
	ids, paths := map[string]bool{}, map[string]string{}
	for _, d := range list.Modules {
		id := strings.ToLower(d.ID)
		if !models.ValidName(d.ID) || ids[id] || strings.TrimSpace(d.Name) == "" || !printable(d.Name) ||
			!safePath(d.Path) || strings.EqualFold(strings.Split(d.Path, "/")[0], indexFile) {
			return catalogue{}, errors.New("cairn.modules.json needs unique IDs, names and safe relative module paths")
		}
		if !reserve(paths, d.Path) {
			return catalogue{}, errors.New("cairn.modules.json contains duplicate or nested module paths")
		}
		ids[id] = true
	}
	return list, nil
}

func (r *reader) legacy() (catalogue, error) {
	_, direct, err := r.file(manifestFile)
	_, nested, nestedErr := r.file(".cairn/" + manifestFile)
	if err != nil || nestedErr != nil || direct == nested {
		return catalogue{}, errors.New("select one unambiguous cairn.json or provide cairn.modules.json")
	}
	dir := "."
	if nested {
		dir = ".cairn"
	}
	return catalogue{Version: 1, Modules: []declaration{{ID: "default", Name: "Default", Path: dir}}}, nil
}

func printable(name string) bool {
	return utf8.ValidString(name) && strings.IndexFunc(name, func(c rune) bool { return !unicode.IsPrint(c) }) < 0
}

func safePath(name string) bool {
	if !models.ValidPath(name) || !printable(name) || strings.ContainsAny(name, `<>"|?*`) {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(part, ".git") || strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part {
			return false
		}
	}
	return true
}

// Store each directory's exact spelling and reserve the empty value for leaves.
func reserve(used map[string]string, name string) bool {
	key := strings.ToLower(name)
	if _, ok := used[key]; ok {
		return false
	}
	for p := path.Dir(name); p != "."; p = path.Dir(p) {
		parent := strings.ToLower(p)
		if prior, ok := used[parent]; ok && prior != p {
			return false
		}
		used[parent] = p
	}
	used[key] = ""
	return true
}

// Inventory reads declarations only. Selected content is verified during review.
func (r *reader) inventory(mod *Module) {
	name := path.Join(mod.Path, manifestFile)
	data, ok, err := r.file(name)
	var manifest models.Manifest
	if err != nil || !ok || !decode(data, &manifest) || manifest.Version != 1 || len(manifest.Entries) > maxFiles ||
		manifest.Validate() != nil ||
		service.Sensitive(models.File{Data: data}) {
		mod.Warnings = []string{name + ": review the module manifest"}
		return
	}
	for _, entry := range manifest.Entries {
		if entry.Kind == models.Note {
			mod.Notes++
		}
		if entry.Kind == models.Bundle {
			mod.Skills++
		}
		project := entry.Scope.Project
		if project == "" {
			project = "personal"
		}
		if !slices.Contains(mod.Projects, project) {
			mod.Projects = append(mod.Projects, project)
		}
	}
	slices.Sort(mod.Projects)
}

func (r *reader) readModule(mod *Module) {
	name := path.Join(mod.Path, manifestFile)
	data, ok, err := r.file(name)
	var manifest struct {
		Version int               `json:"version"`
		Entries []json.RawMessage `json:"entries"`
	}
	if err != nil || !ok || !decode(data, &manifest) || manifest.Version != 1 || manifest.Entries == nil ||
		len(manifest.Entries) > maxFiles {
		mod.Warnings = []string{name + ": supply a readable v1 content manifest"}
		return
	}
	ids, paths := map[string]bool{}, map[string]string{manifestFile: ""}
	mod.Rejected = []models.Artifact{}
	for i, raw := range manifest.Entries {
		if r.ctx.Err() != nil {
			return
		}
		entry, valid := contentEntry(raw)
		if !valid {
			// Without a reliable ID, missing entries cannot be confirmed as removals.
			mod.Rejected = append(mod.Rejected, models.Artifact{})
			mod.Warnings = append(mod.Warnings, fmt.Sprintf("%s: review invalid or sensitive entry %d", name, i+1))
			continue
		}
		key := strings.ToLower(entry.ID)
		if ids[key] || !reserve(paths, entry.Path) {
			mod.Entries = nil
			mod.Rejected = nil
			mod.Warnings = []string{name + ": resolve duplicate IDs or overlapping entry paths"}
			return
		}
		ids[key] = true
		item, readErr := r.entry(mod.Path, entry)
		if readErr != nil {
			mod.Rejected = append(mod.Rejected, models.Artifact{Entry: entry})
			mod.Warnings = append(mod.Warnings, entry.Path+": "+readErr.Error())
			continue
		}
		if !r.author && !checkDigest(&item) {
			mod.Rejected = append(mod.Rejected, models.Artifact{Entry: entry})
			mod.Warnings = append(mod.Warnings, entry.Path+": stale revision, review source init --repair")
			continue
		}
		mod.Entries = append(mod.Entries, item)
	}
}

func contentEntry(raw json.RawMessage) (models.Entry, bool) {
	var decoded struct {
		models.Entry

		Scope *models.Scope `json:"scope"`
	}
	if !decode(raw, &decoded) || decoded.Scope == nil || service.Sensitive(models.File{Data: raw}) {
		return models.Entry{}, false
	}
	entry := decoded.Entry
	entry.Scope = *decoded.Scope
	return entry, entry.Validate() == nil && safePath(entry.Path) &&
		(entry.Kind == models.Note || entry.Kind == models.Bundle) &&
		(entry.Scope.Directory == "" || safePath(entry.Scope.Directory))
}

func checkDigest(item *models.Artifact) bool {
	if expected := item.Extensions[contentKey]; expected != "" && expected != contentDigest(item.Files) {
		return false
	}
	delete(item.Extensions, contentKey)
	if len(item.Extensions) == 0 {
		item.Extensions = nil
	}
	return true
}

func (r *reader) entry(dir string, entry models.Entry) (models.Artifact, error) {
	item := models.Artifact{Entry: entry}
	name := path.Join(dir, entry.Path)
	if entry.Kind == models.Note {
		data, found, err := r.file(name)
		if err != nil || !found || len(bytes.TrimSpace(data)) == 0 || !utf8.Valid(data) ||
			bytes.ContainsRune(data, 0) ||
			!strings.EqualFold(path.Ext(name), ".md") {
			return item, errors.New("check the Markdown file, its size and any links")
		}
		item.Files = []models.File{{Path: path.Base(name), Data: data}}
	} else {
		files, err := r.skill(name, entry.Source.Tool)
		if err != nil {
			return item, err
		}
		item.Files = files
		if err = validateSkill(item); err != nil {
			return item, err
		}
	}
	if slices.ContainsFunc(item.Files, service.Sensitive) {
		return item, errors.New("redact suspected secrets or private paths")
	}
	return item, nil
}

func validateSkill(item models.Artifact) error {
	if err := agentskills.ValidateReferences(item.Files); err != nil {
		return err
	}
	switch item.Source.Tool {
	case "claude":
		return agentskills.VerifyPolicy(item, claude.ApplyPolicy)
	case "codex":
		if item.Activation != "disabled" {
			return agentskills.VerifyPolicy(item, codex.ApplyPolicy)
		}
	}
	return nil
}

func (r *reader) file(name string) ([]byte, bool, error) {
	full := path.Join(r.base, name)
	if r.ctx.Err() != nil || r.files >= maxFiles || r.size >= maxTotal {
		return nil, false, errors.New("source read interrupted or limit reached")
	}
	var data []byte
	var found bool
	var err error
	if r.git == nil {
		data, found, err = filesystem.NewPlan(r.dir).ReadLimit(full, maxFile)
	} else {
		data, found, err = r.git.file(r.ctx, full)
	}
	if err != nil || !found {
		return nil, false, err
	}
	if !r.record(full, data, false) {
		return nil, false, errors.New("source too large")
	}
	return data, true, nil
}

func (r *reader) record(name string, data []byte, executable bool) bool {
	r.files++
	r.size += len(data)
	if len(data) > maxFile || r.files > maxFiles || r.size > maxTotal {
		return false
	}
	fmt.Fprintf(r.sum, "%s\x00%t\x00%d\x00", name, executable, len(data))
	r.sum.Write(data)
	return true
}

func (r *reader) skill(name, tool string) ([]models.File, error) {
	full := path.Join(r.base, name)
	if r.git != nil {
		if err := r.git.materialize(r.ctx, full); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return nil, errors.New("cannot open skill root")
	}
	defer root.Close()
	files, _, err := agentskills.ReadNative(r.ctx, root, full, tool)
	if err != nil {
		return nil, errors.New("review missing or invalid skill files and SKILL.md")
	}
	paths := map[string]string{}
	for _, f := range files {
		if !safePath(f.Path) || !reserve(paths, f.Path) || !r.record(path.Join(full, f.Path), f.Data, f.Executable) {
			return nil, errors.New("review unsafe, duplicate or oversized skill assets")
		}
	}
	return files, nil
}

// Content manifests allow arbitrary keys only in the string extensions map.
// Reject duplicate object names before decoding, including case aliases.
func decode(data []byte, target any) bool {
	if !utf8.Valid(data) || !json.Valid(data) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil {
		return false
	}
	return unique(json.NewDecoder(bytes.NewReader(data)))
}

func unique(d *json.Decoder) bool {
	t, err := d.Token()
	if err != nil {
		return false
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, keyErr := d.Token()
			name, valid := key.(string)
			name = strings.ToLower(name)
			if keyErr != nil || !valid || seen[name] {
				return false
			}
			seen[name] = true
		}
		if !unique(d) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
