package agentskills

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
)

// Discover inventories user-owned bundles at a single scope.
func Discover(ctx context.Context, base, tool, dir string, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, errors.New("cannot open selected skill root")
	}
	defer root.Close()
	prefix := path.Join(scope.Directory, dir)
	if err := validateParents(root, prefix); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), prefix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("cannot enumerate skills")
	}
	var result []models.Artifact
	for _, entry := range entries {
		if tool == "claude" && entry.Name() == "synced" {
			continue
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil, errors.New("skill directory link requires review")
		}
		if !entry.IsDir() {
			continue
		}
		relative := path.Join(prefix, entry.Name())
		files, meta, err := Read(ctx, root, relative)
		if err != nil {
			return nil, fmt.Errorf("skill %s: %w", entry.Name(), err)
		}
		item := models.Artifact{Entry: models.Entry{
			ID:    models.StableID(tool, scope, relative),
			Kind:  models.Bundle,
			Scope: scope,
			Source: models.Origin{
				Tool:   tool,
				Format: "agent-skills",
			},
			Path: path.Join(scope.Prefix(), "skills", scope.Directory, meta.Name),
		}, Files: files}
		if meta.Compatibility != "" {
			item.Warnings = append(item.Warnings, "Check requirements: "+meta.Compatibility)
		}
		if slices.ContainsFunc(files, func(file models.File) bool { return file.Executable }) {
			item.Warnings = append(item.Warnings, "Contains executable assets. Review before installation.")
		}
		result = append(result, item)
	}
	return result, nil
}

func validateParents(root *os.Root, prefix string) error {
	for parent := prefix; parent != "."; parent = path.Dir(parent) {
		info, statErr := root.Lstat(parent)
		if errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		if statErr != nil || !info.IsDir() {
			return errors.New("unsafe skill root")
		}
	}
	return nil
}
