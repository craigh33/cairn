// Package filesystem applies confined, reviewable changes to a selected root.
package filesystem

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

// ErrFileAlias means that two paths in a plan resolve to the same file.
var ErrFileAlias = errors.New("multiple paths refer to the same file")

// Plan holds an immutable snapshot of expected and proposed file contents.
type Plan struct {
	root         string
	changes      []change
	destinations map[string]bool
	identities   map[string]string
	anchor       *directory
}

type change struct {
	file               models.File
	previous           []byte
	exists             bool
	previousExecutable *bool
}

// NewPlan selects a root. Planning never creates or changes files.
func NewPlan(root string) *Plan { return &Plan{root: root} }

// RequireDistinctFiles rejects subsequent reads of one file under different names.
func (p *Plan) RequireDistinctFiles() {
	if p.identities == nil {
		p.identities = make(map[string]string)
	}
}

// Read reads a regular file without following links below the chosen root.
func (p *Plan) Read(name string) ([]byte, bool, error) {
	return p.ReadLimit(name, 0)
}

// ReadLimit confines reads like Read and rejects files over the given byte limit.
// A zero limit keeps the original unrestricted read.
func (p *Plan) ReadLimit(name string, limit int64) ([]byte, bool, error) {
	if limit < 0 || limit == math.MaxInt64 {
		return nil, false, errors.New("invalid read limit")
	}
	if !models.ValidPath(name) {
		return nil, false, errors.New("unsafe relative path")
	}
	root, err := os.OpenRoot(p.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, errors.New("cannot open selected root")
	}
	defer root.Close()
	return readLimit(root, name, limit, p.identities)
}

func read(root *os.Root, name string) ([]byte, bool, error) {
	return readLimit(root, name, 0, nil)
}

func readLimit(root *os.Root, name string, limit int64, identities map[string]string) ([]byte, bool, error) {
	if _, err := regularFile(root, name); err != nil {
		return nil, false, err
	}
	return readFile(root, name, limit, identities)
}

// HasRegularFile checks a confined path without reading its contents.
func (p *Plan) HasRegularFile(name string) (bool, error) {
	if !models.ValidPath(name) {
		return false, errors.New("unsafe relative path")
	}
	root, err := os.OpenRoot(p.root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, errors.New("cannot open selected root")
	}
	defer root.Close()
	return regularFile(root, name)
}

func regularFile(root *os.Root, name string) (bool, error) {
	if slices.Contains(strings.Split(name, "/"), ".git") {
		return false, errors.New("refusing Git metadata path")
	}
	var exists bool
	for element := name; element != "."; element = path.Dir(element) {
		info, err := root.Lstat(element)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			return false, errors.New("unsafe link or inaccessible file")
		}
		if element == name {
			if !info.Mode().IsRegular() {
				return false, errors.New("expected regular file")
			}
			exists = true
		}
	}
	return exists, nil
}

func readFile(root *os.Root, name string, limit int64, identities map[string]string) ([]byte, bool, error) {
	if limit == 0 && identities == nil {
		data, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, errors.New("cannot read existing file")
		}
		return data, true, nil
	}
	f, err := root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, errors.New("cannot read existing file")
	}
	defer f.Close()
	if identities != nil {
		id, idErr := directoryID(f)
		if idErr != nil {
			return nil, false, errors.New("cannot identify file")
		}
		if previous, seen := identities[id]; seen && previous != name {
			return nil, false, ErrFileAlias
		}
		identities[id] = name
	}
	var reader io.Reader = f
	if limit > 0 {
		reader = io.LimitReader(f, limit+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil || (limit > 0 && int64(len(data)) > limit) {
		return nil, false, errors.New("cannot read existing file within size limit")
	}
	return data, true, nil
}

// Add stages a file against an explicitly supplied baseline. Nil means absent.
func (p *Plan) Add(file models.File, baseline []byte) error {
	if p.destinations[file.Path] {
		return errors.New("duplicate destination")
	}
	old, exists, err := p.Read(file.Path)
	if err != nil {
		return err
	}
	if exists && bytes.Equal(old, file.Data) {
		return nil
	}
	if exists != (baseline != nil) || !bytes.Equal(old, baseline) {
		return fmt.Errorf("conflict at %s", file.Path)
	}
	p.stage(change{file: file, previous: old, exists: exists})
	return nil
}

// ReplaceAsset checks the reviewed bytes and executable bit of an existing skill file.
func (p *Plan) ReplaceAsset(file, previous models.File) error {
	if !models.ValidPath(file.Path) || previous.Path != file.Path || p.destinations[file.Path] {
		return errors.New("invalid or duplicate asset destination")
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return errors.New("cannot open selected root")
	}
	defer root.Close()
	if err := checkAsset(root, file.Path, previous); err != nil {
		return err
	}
	if bytes.Equal(previous.Data, file.Data) && previous.Executable == file.Executable {
		return nil
	}
	p.stage(
		change{
			file:               file,
			previous:           bytes.Clone(previous.Data),
			exists:             true,
			previousExecutable: &previous.Executable,
		},
	)
	return nil
}

func (p *Plan) stage(c change) {
	c.file.Data = bytes.Clone(c.file.Data)
	if p.destinations == nil {
		p.destinations = make(map[string]bool)
	}
	p.destinations[c.file.Path] = true
	p.changes = append(p.changes, c)
}

// Paths lists writes in application order.
func (p *Plan) Paths() []string {
	result := make([]string, 0, len(p.changes))
	for _, item := range p.changes {
		result = append(result, item.file.Path)
	}
	return result
}

// Preview returns a copy of proposed files for explicit user review.
func (p *Plan) Preview() []models.File {
	files := make([]models.File, 0, len(p.changes))
	for _, item := range p.changes {
		file := item.file
		file.Data = bytes.Clone(file.Data)
		files = append(files, file)
	}
	return files
}

// Apply checks for drift and stores originals outside the checkout before replacement.
func (p *Plan) Apply(backup string) error {
	if len(p.changes) == 0 {
		return nil
	}
	if p.anchor != nil {
		root, err := p.anchor.open()
		if err != nil {
			return err
		}
		defer root.Close()
		return p.applyChanges(root, backup, false)
	}
	const dirMode = 0o700
	if err := os.MkdirAll(p.root, dirMode); err != nil {
		return errors.New("cannot create destination")
	}
	return p.applyAt(backup, nil)
}

// ApplyWithReceipts rolls back unchanged writes in a bound checkout if saving the private receipts fails.
func (p *Plan) ApplyWithReceipts(backup string, receipts *Plan) error {
	if p.anchor == nil || len(p.anchor.missing) != 0 || receipts == nil {
		return errors.New("review an existing checkout and its receipts before saving")
	}
	root, err := p.anchor.open()
	if err != nil {
		return err
	}
	defer root.Close()
	if err = p.applyChanges(root, backup, false); err != nil {
		return err
	}
	if err = receipts.Apply(backup); err != nil {
		return errors.Join(err, p.rollback(root, len(p.changes)))
	}
	return nil
}

// RemoveChecked removes only the reviewed regular file in the original directory.
// A missing file is already clean when retrying an interrupted removal.
func (p *Plan) RemoveChecked(name, digest string, expected os.FileInfo) error {
	if name == "" && digest == "" {
		return nil
	}
	if !models.ValidPath(name) || expected == nil {
		return errors.New("invalid cleanup path")
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Stat(".")
	if err != nil || !os.SameFile(dir, expected) {
		return errors.New("cleanup directory changed")
	}
	data, found, err := read(root, name)
	if err != nil || !found {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return errors.New("managed file changed, check it before cleanup")
	}
	return root.Remove(name)
}

// ApplyExisting refuses to recreate a missing root or write through a swapped folder.
func (p *Plan) ApplyExisting(backup string, expected os.FileInfo) error {
	if expected == nil || !expected.IsDir() {
		return errors.New("missing destination identity")
	}
	return p.applyAt(backup, expected)
}

func (p *Plan) applyAt(backup string, expected os.FileInfo) error {
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return errors.New("cannot open destination")
	}
	defer root.Close()
	if expected != nil {
		info, err := root.Stat(".")
		if err != nil || !os.SameFile(info, expected) {
			return errors.New("destination changed since preview")
		}
	}
	return p.applyChanges(root, backup, expected != nil)
}

func (p *Plan) applyChanges(root *os.Root, backup string, existingRoot bool) error {
	for _, item := range p.changes {
		if err := item.check(root); err != nil {
			return err
		}
		if item.exists {
			if err := item.backup(backup); err != nil {
				return err
			}
		}
	}
	for i, item := range p.changes {
		if err := item.write(root, existingRoot); err != nil {
			return errors.Join(err, p.rollback(root, i))
		}
	}
	return nil
}

func (c change) check(root *os.Root) error {
	if c.previousExecutable != nil {
		return checkAsset(root, c.file.Path, models.File{Data: c.previous, Executable: *c.previousExecutable})
	}
	data, exists, err := read(root, c.file.Path)
	if err != nil || exists != c.exists || !bytes.Equal(data, c.previous) {
		return fmt.Errorf("destination changed since preview: %s", c.file.Path)
	}
	return nil
}

func (c change) backup(dir string) error {
	const dirMode = 0o700
	const fileMode = 0o600
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return errors.New("cannot create private backup directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.New("cannot open backup directory")
	}
	defer root.Close()
	name := fmt.Sprintf("%x-%x.bak", sha256.Sum256([]byte(c.file.Path)), sha256.Sum256(c.previous))
	if err := root.WriteFile(name, c.previous, fileMode); err != nil {
		return errors.New("cannot save original")
	}
	return nil
}

func (c change) write(root *os.Root, existingRoot bool) error {
	const dirMode = 0o700
	if !existingRoot {
		if err := root.MkdirAll(path.Dir(c.file.Path), dirMode); err != nil {
			return errors.New("cannot create parent directory")
		}
	}
	if err := c.check(root); err != nil {
		return err
	}
	return replace(root, c.file, &c, existingRoot && !c.exists)
}

func replace(root *os.Root, file models.File, expected *change, createOnly bool) error {
	const normal = 0o600
	const executable = 0o700
	mode := fs.FileMode(normal)
	if file.Executable {
		mode = executable
	}
	tmp := path.Join(path.Dir(file.Path), ".cairn-"+uuid.NewString())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return errors.New("cannot create temporary file")
	}
	defer func() { _ = root.Remove(tmp) }()
	_, writeErr := f.Write(file.Data)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return errors.New("cannot persist temporary file")
	}
	if expected != nil {
		if err := expected.check(root); err != nil {
			return err
		}
	}
	if createOnly {
		// Link installs a complete file only when the final name is still free.
		if err := root.Link(tmp, file.Path); err != nil {
			return errors.New("cannot create a new note without replacing a file")
		}
		return nil
	}
	if err := root.Rename(tmp, file.Path); err != nil {
		return errors.New("cannot replace destination")
	}
	return nil
}

func (p *Plan) rollback(root *os.Root, count int) error {
	var result error
	for i := count - 1; i >= 0; i-- {
		item := p.changes[i]
		if err := checkAsset(root, item.file.Path, item.file); err != nil {
			result = errors.Join(result, errors.New("rollback conflict"))
			continue
		}
		if item.exists {
			previous := models.File{Path: item.file.Path, Data: item.previous}
			if item.previousExecutable != nil {
				previous.Executable = *item.previousExecutable
			}
			result = errors.Join(result, replace(root, previous, nil, false))
		} else {
			result = errors.Join(result, root.Remove(item.file.Path))
		}
	}
	return result
}

// Baseline returns a copy of the original content for an exact change preview.
func (p *Plan) Baseline(name string) ([]byte, bool) {
	for _, item := range p.changes {
		if item.file.Path == name {
			return bytes.Clone(item.previous), item.exists
		}
	}
	return nil, false
}
