package codex

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// MemoryStores reports generated directories by name without opening their contents.
// Native memory writes are unsupported, even when no directories are present.
func (p Provider) MemoryStores() ([]string, error) {
	var names []string
	for _, name := range []string{"memories", "memories_v2"} {
		info, err := os.Lstat(filepath.Join(p.profile(), name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errors.New("cannot check Codex store")
		}
		if info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			names = append(names, name)
		}
	}
	return names, nil
}

// CheckPath excludes generated memory trees, including directory aliases and new descendants.
func (p Provider) CheckPath(file string) error {
	stores, err := p.MemoryStores()
	if err != nil {
		return err
	}
	for _, name := range stores {
		store, err := filepath.EvalSymlinks(filepath.Join(p.profile(), name))
		if err != nil {
			return errors.New("cannot resolve generated store")
		}
		if err := outside(store, file); err != nil {
			return err
		}
	}
	return nil
}

func outside(store, file string) error {
	for {
		target, err := filepath.EvalSymlinks(file)
		if err == nil {
			abs, absErr := filepath.Abs(target)
			base, baseErr := filepath.Abs(store)
			rel, relErr := filepath.Rel(base, abs)
			if absErr != nil || baseErr != nil || relErr != nil || filepath.IsLocal(rel) {
				return errors.New("generated memory is private, select a reviewed excerpt elsewhere")
			}
			return nil
		}
		parent := filepath.Dir(file)
		if !errors.Is(err, fs.ErrNotExist) || file == parent {
			return errors.New("cannot verify selected path")
		}
		file = parent
	}
}
