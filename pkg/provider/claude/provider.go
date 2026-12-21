// Package claude discovers local Claude Code content.
package claude

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/craigh33/cairn/internal/agentskills"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// Provider reads from an explicit home or repository root.
type Provider struct {
	root, config string
	diagnostics  io.Writer
}

// New selects a root without reading any files or opening a database.
func New(root string) Provider { return Provider{root: root} }

// Skills returns authored bundles in the selected scope, skipping unsupported
// top-level links without following them or accepting links inside a bundle.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	base, dir := p.root, ".claude/skills"
	if p.config != "" && scope.Project == "" {
		base, dir = p.config, "skills"
	}
	items, skipped, err := agentskills.Ancestors(ctx, base, "claude", dir, scope)
	if err != nil {
		return nil, err
	}
	if skipped > 0 && p.diagnostics != nil {
		const warning = "Skipped Claude skill links (%d). Review the original folders and scan their provider.\n"
		if _, err = fmt.Fprintf(p.diagnostics, warning, skipped); err != nil {
			return nil, errors.New("cannot write Claude diagnostics")
		}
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

// WithDiagnostics reports skipped skill links without exposing their paths or targets.
func (p Provider) WithDiagnostics(w io.Writer) Provider { p.diagnostics = w; return p }

func (p Provider) warnPersonal(items []models.Artifact) {
	for i, item := range items {
		dir := filepath.Join(p.config, "skills", path.Base(item.Path))
		if !safeDirectory(dir) {
			continue
		}
		if info, err := os.Lstat(filepath.Join(dir, "SKILL.md")); err == nil && info.Mode().IsRegular() {
			items[i].Warnings = append(
				items[i].Warnings,
				"A personal skill has the same name and can shadow this project skill.",
			)
		}
	}
}
