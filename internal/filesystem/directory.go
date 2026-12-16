package filesystem

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

type directory struct {
	path    string
	info    os.FileInfo
	pinned  *os.Root
	missing []string
}

// BindRoot ties a preview to the selected directory, following an existing
// dotfiles link. On first use, remember the nearest existing parent instead.
// Call Release when the preview is discarded or no longer needed.
func (p *Plan) BindRoot() error {
	if p.anchor != nil {
		return errors.New("checkout already bound")
	}
	d := &directory{path: p.root}
	for {
		root, err := os.OpenRoot(d.path)
		if err == nil {
			// Stat the open directory. On Windows os.Stat(path) can defer
			// looking up the file ID until after a checkout replacement.
			d.info, err = root.Stat(".")
			if err != nil {
				_ = root.Close()
				return errors.New("cannot identify checkout directory")
			}
			// Pin the inode until review ends. An empty directory can be
			// deleted and recreated under the same inode immediately.
			// A Windows directory handle prevents renaming the checkout.
			if runtime.GOOS == "windows" {
				_ = root.Close()
			} else {
				d.pinned = root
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

// Release drops the directory handle retained for a pending review.
func (p *Plan) Release() {
	if p != nil && p.anchor != nil && p.anchor.pinned != nil {
		_ = p.anchor.pinned.Close()
	}
}

func (d *directory) matches(info os.FileInfo) bool {
	if d.pinned != nil {
		pinned, err := d.pinned.Stat(".")
		return err == nil && os.SameFile(pinned, info)
	}
	return os.SameFile(d.info, info)
}

// CheckRoot rejects replacement or unexpected creation before reading the
// checkout again. Apply independently checks its open directory handle.
func (p *Plan) CheckRoot() error {
	next := NewPlan(p.root)
	defer next.Release()
	if p.anchor == nil || next.BindRoot() != nil || next.anchor.path != p.anchor.path ||
		!p.anchor.matches(next.anchor.info) {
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
	if err != nil || !d.matches(info) {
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
