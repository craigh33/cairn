package filesystem

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

type directory struct {
	path    string
	info    os.FileInfo
	missing []string
}

// BindRoot ties a preview to the selected directory, following an existing
// dotfiles link. On first use, remember the nearest existing parent instead.
func (p *Plan) BindRoot() error {
	d := &directory{path: p.root}
	for {
		root, err := os.OpenRoot(d.path)
		if err == nil {
			// Stat the open directory. On Windows os.Stat(path) can defer
			// looking up the file ID until after a checkout replacement.
			d.info, err = root.Stat(".")
			_ = root.Close()
			if err != nil {
				return errors.New("cannot identify checkout directory")
			}
			slices.Reverse(d.missing)
			p.anchor = d
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(d.path) == d.path || d.path == "" {
			return errors.New("cannot identify checkout directory")
		}
		parent, name := filepath.Split(d.path)
		if name == "" {
			d.path = d.path[:len(d.path)-1]
			continue
		}
		d.missing = append(d.missing, name)
		d.path = cmp.Or(parent, ".")
	}
}

// CheckRoot rejects replacement or unexpected creation before reading the
// checkout again. Apply independently checks its open directory handle.
func (p *Plan) CheckRoot() error {
	next := NewPlan(p.root)
	if p.anchor == nil || next.BindRoot() != nil || next.anchor.path != p.anchor.path ||
		!os.SameFile(next.anchor.info, p.anchor.info) {
		return errors.New("checkout changed, review the selection again")
	}
	return nil
}

func (d *directory) open() (*os.Root, error) {
	const dirMode = 0o700
	root, err := os.OpenRoot(d.path)
	if err != nil {
		return nil, errors.New("cannot open checkout directory")
	}
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(info, d.info) {
		_ = root.Close()
		return nil, errors.New("checkout changed since preview")
	}
	// Each missing directory must still be absent. Create it relative to
	// the verified parent and confine all subsequent writes to its handle.
	for _, name := range d.missing {
		if err = root.Mkdir(name, dirMode); err != nil {
			_ = root.Close()
			return nil, errors.New("cannot create reviewed checkout directory")
		}
		next, openErr := root.OpenRoot(name)
		_ = root.Close()
		if openErr != nil {
			return nil, errors.New("cannot open new checkout directory")
		}
		root = next
	}
	return root, nil
}
