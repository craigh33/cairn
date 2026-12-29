package claude

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// MemoryRoots lists existing per-project memory directories and a distinct
// user-level override. The count covers inaccessible or unsafe locations.
// Repository settings and project directory contents are never consulted.
func (p Provider) MemoryRoots(ctx context.Context, home string) ([]string, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	config := p.config
	if config == "" {
		config = filepath.Join(home, ".claude")
	}
	if !filepath.IsAbs(home) || !filepath.IsAbs(config) || inside(config, home) {
		return nil, 0, errors.New("choose a dedicated Claude configuration directory")
	}
	config = filepath.Clean(config)
	if err := checkDirectory(config); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 1, nil
	}
	projects := filepath.Join(config, "projects")
	roots, skipped, err := projectRoots(ctx, projects)
	if err != nil {
		return nil, 0, err
	}
	override, err := memorySetting(config, home)
	if err != nil {
		skipped++
	}
	if override == "" || slices.Contains(roots, override) {
		return roots, skipped, nil
	}
	target := safeOverride(override, home, projects)
	if target == nil {
		return roots, skipped + 1, nil
	}
	for _, dir := range roots {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return roots, skipped + 1, ctx.Err()
		}
		if os.SameFile(info, target) {
			return roots, skipped, nil
		}
	}
	return append(roots, override), skipped, nil
}

func projectRoots(ctx context.Context, projects string) ([]string, int, error) {
	if err := checkDirectory(projects); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 1, nil
	}
	entries, err := os.ReadDir(projects)
	var skipped int
	if err != nil {
		skipped++
	}
	var roots []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			skipped++
			continue
		}
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(projects, entry.Name(), "memory")
		if err := checkDirectory(dir); err == nil {
			roots = append(roots, dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			skipped++
		}
	}
	return roots, skipped, nil
}

// macOS can expose one directory through both /var and /private/var,
// or through differently cased paths on a case-insensitive volume.
func safeOverride(dir, home, projects string) fs.FileInfo {
	if filepath.Dir(dir) == dir || inside(dir, home) || inside(dir, projects) || !safeDirectory(dir) {
		return nil
	}
	target, err := os.Lstat(dir)
	if err != nil {
		return nil
	}
	for _, parent := range []string{home, projects, filepath.Dir(projects)} {
		if info, err := os.Lstat(parent); err == nil && os.SameFile(info, target) {
			return nil
		}
	}
	return target
}
