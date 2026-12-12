package codex

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/codex"
	"github.com/craigh33/cairn/pkg/models"
)

// WithHome selects a Codex profile independently of the project root.
func (p Provider) WithHome(home string) Provider { p.home = home; return p }

func (p Provider) profile() string {
	if p.home != "" {
		return p.home
	}
	return filepath.Join(p.root, ".codex")
}

// Instructions inventories effective user or project documents without truncating them.
func (p Provider) Instructions(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if err := p.CheckPath(p.root); err != nil {
		return nil, err
	}
	if scope.Project == "" {
		return documents(ctx, filesystem.NewPlan(p.profile()), scope, nil)
	}
	cfg, err := p.config()
	if err != nil {
		return nil, err
	}
	const defaultBudget = 32768
	budget := defaultBudget
	if cfg.Budget != nil {
		budget = *cfg.Budget
	}
	var items []models.Artifact
	for _, dir := range directories(p.root, scope.Directory, cfg.Markers) {
		level := scope
		level.Directory = dir
		selected, err := documents(ctx, filesystem.NewPlan(p.root), level, cfg.Fallback)
		if err != nil {
			return nil, err
		}
		for _, item := range selected {
			budget -= len(item.Files[0].Data)
			if budget < 0 {
				item.Warnings = append(
					item.Warnings,
					"Project budget exceeded. Codex may split UTF-8 text. Review the complete document before transfer.",
				)
			}
			items = append(items, item)
		}
	}
	return items, nil
}

func directories(root, dir string, markers []string) []string {
	if markers == nil {
		markers = []string{".git"}
	}
	levels := []string{dir}
	for dir != "" {
		dir = path.Dir(dir)
		if dir == "." {
			dir = ""
		}
		levels = append([]string{dir}, levels...)
	}
	for i, level := range slices.Backward(levels) {
		for _, marker := range markers {
			if !models.ValidPath(marker) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(root, level, marker)); err == nil {
				return levels[i:]
			}
		}
	}
	return levels[len(levels)-1:]
}

func documents(
	ctx context.Context,
	plan *filesystem.Plan,
	scope models.Scope,
	fallback []string,
) ([]models.Artifact, error) {
	var items []models.Artifact
	var warnings []string
	for _, name := range append([]string{"AGENTS.override.md", "AGENTS.md"}, fallback...) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !models.ValidPath(name) || strings.Contains(name, "/") {
			return nil, errors.New("unsafe Codex fallback name")
		}
		file := path.Join(scope.Directory, name)
		data, found, err := plan.Read(file)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if len(bytes.TrimSpace(data)) == 0 {
			if scope.Project != "" && len(items) == 0 {
				return nil, errors.New(
					"empty project candidate " + file + " hides lower-priority guidance on Codex 0.172.0-alpha.2, review before importing",
				)
			}
			warnings = append(warnings, "Empty candidate: "+file)
			continue
		}
		if len(items) > 0 {
			warnings = append(warnings, "Shadowed: "+file)
			continue
		}
		items = append(items, markdown.Document("codex", file, scope, models.Guidance, data))
	}
	if len(items) > 0 {
		items[0].Warnings = warnings
	}
	return items, nil
}

func (p Provider) config() (native.Config, error) {
	var cfg native.Config
	data, found, err := filesystem.NewPlan(p.profile()).Read("config.toml")
	if err != nil {
		return cfg, err
	}
	if found && toml.Unmarshal(data, &cfg) != nil {
		return cfg, errors.New("invalid Codex configuration")
	}
	return cfg, nil
}

func (p Provider) disabled(item models.Artifact, settings []native.SkillSetting) bool {
	file := filepath.Join(p.root, item.Extensions["native.path"], "SKILL.md")
	absolute, err := filepath.Abs(file)
	if err != nil {
		return true
	}
	disabled := false
	for _, setting := range settings {
		if setting.Enabled == nil {
			continue
		}
		if setting.Name == path.Base(item.Path) ||
			setting.Path != "" &&
				(filepath.Clean(setting.Path) == absolute || filepath.Clean(setting.Path) == filepath.Dir(absolute)) {
			disabled = !*setting.Enabled
		}
	}
	return disabled
}
