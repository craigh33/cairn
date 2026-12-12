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
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), suffix) {
			names = append(names, path.Join(dir, entry.Name()))
		}
	}
	return names, nil
}
