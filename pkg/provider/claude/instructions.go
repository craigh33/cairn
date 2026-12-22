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
const projectDoc = "CLAUDE.md"
const sharedDoc = "AGENTS.md"
const privateDoc = "CLAUDE.local.md"
const rulesDir = ".claude/rules"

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
	if scope.Project != "" && p.usesFallback(scope) {
		return p.fallback(ctx, scope, all)
	}
	return all, nil
}

func (p Provider) level(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	names := []string{userDoc}
	if scope.Project != "" {
		names = append([]string{projectDoc}, names...)
	}
	base := p.root
	if scope.Project == "" && p.config != "" {
		base = p.config
	}
	plan := filesystem.NewPlan(base)
	var items []models.Artifact
	for _, name := range names {
		relative := path.Join(scope.Directory, name)
		file := relative
		if scope.Project == "" && p.config != "" {
			file = projectDoc
		}
		data, found, err := plan.Read(file)
		if err != nil && p.skipped != nil {
			p.skipped.instructions++
			p.skipped.add(file, "linked or unreadable instruction")
			continue
		}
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
	p.influences(scope, items)
	return items, nil
}

func (p Provider) rules(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	dir, sub := p.ruleRoot(scope)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open Claude root")
	}
	defer root.Close()
	base := path.Join(scope.Directory, sub)
	var rules []models.Artifact
	err = fs.WalkDir(root.FS(), base, func(name string, d fs.DirEntry, walkErr error) error {
		if name == base && errors.Is(walkErr, fs.ErrNotExist) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil || d.Type()&fs.ModeSymlink != 0 {
			return p.skipped.rule(name, errors.New("linked or inaccessible rule or directory"))
		}
		if d.IsDir() || !strings.HasSuffix(name, ".md") {
			return nil
		}
		data, found, readErr := filesystem.NewPlan(dir).Read(name)
		if readErr != nil || !found {
			return p.skipped.rule(name, errors.New("unreadable rule"))
		}
		nativePath := name
		if sub != rulesDir {
			nativePath = path.Join(".claude", name)
		}
		rule, mapErr := mapper.Rule(nativePath, scope, data)
		if mapErr != nil {
			return p.skipped.rule(name, mapErr)
		}
		rules = append(rules, rule)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read Claude rules: %w", err)
	}
	return rules, nil
}

func (o *omissions) rule(name string, err error) error {
	if o == nil {
		return err
	}
	o.rules++
	o.add(name, err.Error())
	return nil
}

func (p Provider) usesFallback(scope models.Scope) bool {
	for _, level := range scope.Levels() {
		for _, name := range []string{projectDoc, userDoc, privateDoc} {
			if _, err := os.Lstat(filepath.Join(p.root, level.Directory, name)); !errors.Is(err, fs.ErrNotExist) {
				return false
			}
		}
	}
	return true
}

func (p Provider) fallback(
	ctx context.Context,
	scope models.Scope,
	items []models.Artifact,
) ([]models.Artifact, error) {
	plan := filesystem.NewPlan(p.root)
	for _, level := range scope.Levels() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := path.Join(level.Directory, sharedDoc)
		data, found, err := plan.Read(file)
		if err != nil && p.skipped != nil {
			p.skipped.instructions++
			p.skipped.add(file, "linked or unreadable instruction")
			continue
		}
		if err != nil {
			return nil, err
		}
		if !found || len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		item := markdown.Document("claude", file, level, models.Guidance, data)
		item.Warnings = []string{"Potential AGENTS.md fallback. Verify client settings and other readers."}
		item.Extensions["claude.fallback"] = "candidate"
		items = append(items, item)
	}
	return items, nil
}

func (p Provider) influences(scope models.Scope, items []models.Artifact) {
	if len(items) > 0 && scope.Project != "" {
		for _, name := range []string{privateDoc, sharedDoc} {
			if _, err := os.Lstat(filepath.Join(p.root, scope.Directory, name)); err == nil {
				items[0].Warnings = append(
					items[0].Warnings,
					"Review possible private or fallback influence from "+name+".",
				)
			}
		}
	}
}

func (p Provider) ruleRoot(scope models.Scope) (string, string) {
	if scope.Project == "" && p.config != "" {
		return p.config, "rules"
	}
	return p.root, rulesDir
}
