package filesystem

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// List returns immediate files matching a suffix without following directory links.
func (p *Plan) List(dir, suffix string) ([]string, error) {
	return p.list(dir, suffix, false)
}

// Directories lists immediate, unlinked child directories.
func (p *Plan) Directories(dir string) ([]string, error) { return p.list(dir, "", true) }

func (p *Plan) list(dir, suffix string, dirs bool) ([]string, error) {
	if !models.ValidPath(dir) {
		return nil, errors.New("invalid directory")
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, errors.New("cannot open selected root")
	}
	defer root.Close()
	for part := dir; part != "."; part = path.Dir(part) {
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !info.IsDir() || path.Base(part) == ".git" {
			return nil, errors.New("unsafe directory")
		}
	}
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return nil, errors.New("cannot enumerate directory")
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() == dirs && strings.HasSuffix(entry.Name(), suffix) && entry.Name() != ".git" {
			names = append(names, path.Join(dir, entry.Name()))
		}
	}
	return names, nil
}

// Exists returns true for existing or inaccessible entries to prevent fallback on errors.
func (p *Plan) Exists(name string) bool {
	if !models.ValidPath(name) {
		return false
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	defer root.Close()
	_, err = root.Lstat(name)
	return !errors.Is(err, fs.ErrNotExist)
}
