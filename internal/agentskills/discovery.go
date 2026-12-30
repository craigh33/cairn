package agentskills

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

type discovery struct {
	tool    string
	scope   models.Scope
	roots   []string
	aliases map[string]string
	omit    func(relative, reason string)
	skipped Skipped
}

func (d *discovery) scan(ctx context.Context, base, dir string) ([]models.Artifact, error) {
	scope, tool := d.scope, d.tool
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
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		skip, err := d.skipEntry(root, prefix, entry)
		if err != nil {
			return nil, err
		}
		if skip {
			continue
		}
		relative := path.Join(prefix, entry.Name())
		// Unrelated folders (including macOS metadata) are not skill bundles.
		if _, err := root.Lstat(path.Join(relative, "SKILL.md")); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		item, err := Bundle(ctx, root, tool, relative, scope)
		// Bundle prefixes its error with the untrusted directory name.
		if cause := errors.Unwrap(err); cause != nil && d.omit != nil && ctx.Err() == nil {
			d.skipped.Bundles++
			d.omit(relative, cause.Error())
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (d *discovery) skipEntry(root *os.Root, prefix string, entry fs.DirEntry) (bool, error) {
	claude := d.tool == "claude"
	if claude && entry.Name() == "synced" {
		return true, nil
	}
	if entry.Type()&fs.ModeSymlink == 0 {
		return !entry.IsDir(), nil
	}
	err := d.checkAlias(root, prefix, entry.Name())
	if claude && err != nil {
		// Claude can link to skills owned by a different provider.
		// Report these separately without reading the linked bundle.
		d.skipped.Links++
		if d.omit != nil {
			d.omit(path.Join(prefix, entry.Name()), "linked skill outside the scan or unavailable target")
		}
		err = nil
	}
	return true, err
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

// Never traverse a link. A direct alias must name a real directory in this scan.
func (d *discovery) checkAlias(root *os.Root, prefix, name string) error {
	alias := path.Join(prefix, name)
	target, err := root.Readlink(alias)
	if err != nil {
		return errors.New("cannot inspect skill alias")
	}
	if models.ValidName(target) && target != "synced" {
		info, err := root.Lstat(path.Join(prefix, target))
		if err != nil || !info.IsDir() {
			return errors.New("skill link cycle or missing target")
		}
		return nil
	}
	for _, dir := range d.roots {
		other := path.Join(d.scope.Directory, dir)
		if (d.tool == "kiro" || d.tool == "cursor") && other != prefix && models.ValidName(name) &&
			target == "../../"+dir+"/"+name {
			d.aliases[path.Join(other, name)] = alias
			return nil
		}
	}
	return errors.New("skill link leaves the selected directory or needs review")
}

func warnShared(item *models.Artifact, name string) {
	const message = "Shared skill directory. Codex, Cursor, Kiro and Antigravity may discover this skill."
	if strings.Contains("/"+name, "/.agents/skills/") && !slices.Contains(item.Warnings, message) {
		item.Warnings = append(item.Warnings, message)
	}
}

func warn(item *models.Artifact, meta Metadata) {
	if err := ValidateReferences(item.Files); err != nil {
		item.Warnings = append(item.Warnings, err.Error())
	}
	if meta.Compatibility != "" {
		item.Warnings = append(item.Warnings, "Review skill compatibility requirements before installation.")
	}
	if slices.ContainsFunc(item.Files, func(file models.File) bool { return file.Executable }) {
		item.Warnings = append(item.Warnings, "Contains executable assets. Review before installation.")
	}
}

// Bundle reads one explicitly named directory from an approved discovery root.
func Bundle(ctx context.Context, root *os.Root, tool, relative string, scope models.Scope) (models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return models.Artifact{}, err
	}
	files, meta, err := ReadNative(ctx, root, relative, tool)
	if err != nil {
		return models.Artifact{}, fmt.Errorf("skill %s: %w", path.Base(relative), err)
	}
	item := models.Artifact{Entry: models.Entry{
		ID:         models.StableID(tool, scope, relative),
		Extensions: map[string]string{"native.path": relative},
		Kind:       models.Bundle,
		Scope:      scope,
		Source: models.Origin{
			Tool:   tool,
			Format: "agent-skills",
		},
		Path: path.Join(scope.Prefix(), "skills", scope.Directory, meta.Name),
	}, Files: files}
	warn(&item, meta)
	warnShared(&item, relative)

	return item, nil
}
