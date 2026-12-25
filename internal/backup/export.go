package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
)

// Destination identifies one new or empty directory outside the source profile.
type Destination struct {
	Path     string
	top      string
	parent   string
	existing os.FileInfo
}

// NewDestination rejects active profiles and paths redirected into the source tree.
func NewDestination(prefs config.Settings, dir string) (Destination, error) {
	target, err := filepath.Abs(dir)
	if err != nil || dir == "" || filepath.Dir(target) == target {
		return Destination{}, errors.New("choose a new configuration directory")
	}
	top := target
	for {
		parent := filepath.Dir(top)
		if _, e := os.Lstat(parent); !os.IsNotExist(e) || parent == top {
			break
		}
		top = parent
	}
	parent := filepath.Dir(top)
	actual, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return Destination{}, errors.New("cannot resolve destination directory")
	}
	relative, err := filepath.Rel(parent, target)
	if err != nil || !filepath.IsLocal(relative) {
		return Destination{}, errors.New("invalid destination directory")
	}
	target = filepath.Join(actual, relative)
	top = filepath.Join(actual, filepath.Base(top))
	if err = CheckExportPath(prefs, target); err != nil {
		return Destination{}, err
	}
	key, err := filesystem.DirectoryID(actual)
	if err != nil {
		return Destination{}, err
	}
	d := Destination{Path: target, top: top, parent: key}
	info, err := os.Lstat(top)
	if os.IsNotExist(err) {
		return d, nil
	}
	if err != nil || top != target || !info.IsDir() {
		return Destination{}, errors.New("choose an empty directory without links")
	}
	d.existing = info
	return d, d.check()
}

// CheckExportPath keeps a resolved export destination away from active and private profiles.
func CheckExportPath(prefs config.Settings, target string) error {
	for part := range strings.SplitSeq(filepath.ToSlash(target), "/") {
		if strings.EqualFold(part, ".git") {
			return errors.New("choose a folder outside Git metadata")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("cannot determine active profile")
	}
	protected := []string{
		prefs.Config.Root,
		prefs.PrivateDir,
		os.Getenv("CLAUDE_CONFIG_DIR"),
		os.Getenv("CODEX_HOME"),
		os.Getenv("KIRO_HOME"),
	}
	if prefs.Config.Driver == config.SQLite {
		protected = append(protected, prefs.Config.Database)
	}
	for _, dir := range []string{".agents", ".claude", ".codex", ".kiro", ".cursor", ".gemini", ".git"} {
		protected = append(protected, filepath.Join(home, dir))
	}
	for _, source := range protected {
		if source == "" {
			continue
		}
		resolved, e := config.ResolvePath(source)
		if e != nil || containsPath(resolved, target) || containsPath(target, resolved) {
			return errors.New("choose a directory separate from the current library and private profiles")
		}
	}
	return nil
}

func containsPath(base, name string) bool {
	relative, err := filepath.Rel(base, name)
	return err == nil && filepath.IsLocal(relative)
}

func (d Destination) check() error {
	key, err := filesystem.DirectoryID(filepath.Dir(d.top))
	if err != nil || d.parent != key {
		return errors.New("export parent changed, review again")
	}
	current, err := os.Lstat(d.top)
	if d.existing == nil && os.IsNotExist(err) {
		return nil
	}
	if err != nil || d.existing == nil || !current.IsDir() || !os.SameFile(current, d.existing) {
		return errors.New("destination changed, review again")
	}
	entries, err := os.ReadDir(d.Path)
	if err != nil || len(entries) > 0 {
		return errors.New("choose a new or empty directory")
	}
	return nil
}

// Write verifies the entire staged result before publishing the manifest last.
func (d Destination) Write(ctx context.Context, inventory Inventory) error {
	if err := d.check(); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(d.top), ".cairn-export-")
	if err != nil {
		return errors.New("cannot stage configuration")
	}
	defer os.RemoveAll(stage)
	rel, err := filepath.Rel(d.top, d.Path)
	if err != nil || !filepath.IsLocal(rel) {
		return errors.New("invalid staging path")
	}
	root := filepath.Join(stage, rel)
	if err = writeFiles(ctx, root, inventory); err != nil {
		return err
	}
	if _, err = dotfiles.Read(ctx, root); err != nil {
		return err
	}
	if _, err = config.ReadSettings(root); err != nil {
		return err
	}
	if err = d.check(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if d.existing != nil {
		return writeFiles(ctx, d.Path, inventory)
	}
	if os.Rename(stage, d.top) != nil {
		return errors.New("cannot publish the staged configuration")
	}
	return nil
}

func writeFiles(ctx context.Context, dir string, inventory Inventory) error {
	plan := filesystem.NewPlan(dir)
	if err := plan.BindRoot(); err != nil {
		return err
	}
	defer plan.Release()
	for _, f := range inventory.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := plan.Add(f, nil); err != nil {
			return err
		}
	}
	return plan.Apply("")
}
