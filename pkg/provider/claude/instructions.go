package claude

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

const userDoc = ".claude/CLAUDE.md"

// Instructions inventories ancestor scopes in order within the selected root.
func (p Provider) Instructions(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var all []models.Artifact
	for _, level := range scope.Levels() {
		items, err := p.level(ctx, level)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
	}
	return all, nil
}

func (p Provider) level(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	names := []string{userDoc}
	if scope.Project != "" {
		names = append([]string{"CLAUDE.md"}, names...)
	}
	plan := filesystem.NewPlan(p.root)
	var items []models.Artifact
	for _, name := range names {
		relative := path.Join(scope.Directory, name)
		data, found, err := plan.Read(relative)
		if err != nil {
			return nil, err
		}
		if found && len(bytes.TrimSpace(data)) > 0 {
			item := markdown.Document("claude", relative, scope, models.Guidance, data)
			if bytes.Contains(data, []byte("@")) {
				item.Warnings = append(item.Warnings, "Review references. External files were not read.")
			}
			items = append(items, item)
		}
	}
	rules, err := p.rules(ctx, scope)
	if err != nil {
		return nil, err
	}
	items = append(items, rules...)
	if len(items) > 0 && scope.Project != "" {
		for _, name := range []string{"CLAUDE.local.md", "AGENTS.md"} {
			if _, err := os.Lstat(filepath.Join(p.root, scope.Directory, name)); err == nil {
				items[0].Warnings = append(
					items[0].Warnings,
					"Review possible private or fallback influence from "+name+".",
				)
			}
		}
	}
	return items, nil
}

func (p Provider) rules(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, errors.New("cannot open Claude root")
	}
	defer root.Close()
	base := path.Join(scope.Directory, ".claude/rules")
	var rules []models.Artifact
	err = fs.WalkDir(root.FS(), base, func(name string, d fs.DirEntry, walkErr error) error {
		if name == base && errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}
		if walkErr != nil {
			return errors.New("cannot enumerate rules")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(name, ".md") {
			return nil
		}
		data, found, readErr := filesystem.NewPlan(p.root).Read(name)
		if readErr != nil || !found {
			return errors.New("unreadable rule")
		}
		rule, mapErr := mapper.Rule(name, scope, data)
		if mapErr != nil {
			return mapErr
		}
		rules = append(rules, rule)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read Claude rules: %w", err)
	}
	return rules, nil
}
