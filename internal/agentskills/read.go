package agentskills

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// Read loads a selected bundle without following symlinks or executing files.
func Read(ctx context.Context, root *os.Root, dir string) ([]models.File, Metadata, error) {
	return ReadNative(ctx, root, dir, "")
}

// ReadNative allows the documented Antigravity name fallback.
func ReadNative(ctx context.Context, root *os.Root, dir, tool string) ([]models.File, Metadata, error) {
	if !models.ValidPath(dir) {
		return nil, Metadata{}, errors.New("invalid skill directory")
	}
	if err := validateParents(root, dir); err != nil {
		return nil, Metadata{}, err
	}
	info, err := root.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, Metadata{}, errors.New("expected skill directory")
	}
	sub, err := root.OpenRoot(dir)
	if err != nil {
		return nil, Metadata{}, errors.New("cannot open skill")
	}
	defer sub.Close()
	files, err := collect(ctx, sub)
	if err != nil {
		return nil, Metadata{}, err
	}
	for _, file := range files {
		if file.Path == "SKILL.md" {
			meta, err := parse(path.Base(dir), file.Data, tool == "antigravity")
			return files, meta, err
		}
	}
	return nil, Metadata{}, errors.New("missing SKILL.md")
}

func collect(ctx context.Context, root *os.Root) ([]models.File, error) {
	const maxBytes = 32 << 20
	const maxFiles = 1024
	const executable = 0o111
	var files []models.File
	remaining := int64(maxBytes)
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("cannot enumerate skill")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return errors.New("unsafe skill file")
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || !models.ValidPath(name) || strings.EqualFold(d.Name(), ".env") {
			return errors.New("unsafe skill file")
		}
		if info.Size() > remaining || len(files) >= maxFiles {
			return errors.New("skill exceeds size or file count limit")
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return errors.New("cannot read skill asset")
		}
		remaining -= int64(len(data))
		files = append(files, models.File{Path: name, Data: data, Executable: info.Mode()&executable != 0})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read skill: %w", err)
	}
	return files, nil
}
