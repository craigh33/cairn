// Package claude discovers local Claude Code content.
package claude

import (
	"context"
	"os"
	"path"
	"path/filepath"

	"github.com/craigh33/cairn/internal/agentskills"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// Provider reads from an explicit home or repository root.
type Provider struct{ root, config string }

// New selects a root without reading any files or opening a database.
func New(root string) Provider { return Provider{root: root} }

// Skills returns authored bundles in the selected scope.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	base, dir := p.root, ".claude/skills"
	if p.config != "" && scope.Project == "" {
		base, dir = p.config, "skills"
	}
	items, err := agentskills.Ancestors(ctx, base, "claude", dir, scope)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if p.config != "" && scope.Project == "" {
			name := path.Base(items[i].Path)
			relative := path.Join(".claude/skills", name)
			items[i].ID = models.StableID("claude", scope, relative)
			items[i].Extensions["native.path"] = relative
		}
		if err := mapper.ApplyPolicy(&items[i]); err != nil {
			return nil, err
		}
	}
	if scope.Project != "" && p.config != "" {
		p.warnPersonal(items)
	}
	return items, nil
}

// WithConfigDir selects an explicit personal configuration directory.
func (p Provider) WithConfigDir(dir string) Provider { p.config = dir; return p }

func (p Provider) warnPersonal(items []models.Artifact) {
	for i, item := range items {
		name := path.Base(item.Path)
		if info, err := os.Lstat(
			filepath.Join(p.config, "skills", name, "SKILL.md"),
		); err == nil &&
			info.Mode().IsRegular() {
			items[i].Warnings = append(
				items[i].Warnings,
				"A personal skill has the same name and can shadow this project skill.",
			)
		}
	}
}
