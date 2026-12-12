package claude

import (
	"bytes"
	"context"
	"errors"
	"path"
	"strings"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
)

const nativeTool = "claude"

// RenderInstruction proposes a Claude document and checks fallback effects.
func (p Provider) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if item.Kind != models.Guidance || len(item.Files) != 1 || item.Scope.Validate() != nil {
		return nil, errors.New("invalid instruction")
	}
	dir := item.Scope.Directory
	name := projectDoc
	if item.Scope.Project == "" {
		name = userDoc
	}
	data := item.Files[0].Data
	if bytes.Contains(data, []byte("@")) {
		return nil, errors.New("review references before moving Claude guidance")
	}
	if item.Extensions["claude.fallback"] != "" {
		return nil, errors.New("review AGENTS fallback before creating a Claude document")
	}
	if item.Source.Tool == nativeTool &&
		strings.HasPrefix(item.Extensions["native.path"], path.Join(dir, rulesDir)+"/") {
		return p.RenderRule(ctx, item)
	}
	plan := filesystem.NewPlan(p.root)
	if item.Scope.Project != "" {
		if err := checkInfluences(plan, item.Scope); err != nil {
			return nil, err
		}
	}
	return []models.File{{Path: path.Join(dir, name), Data: data}}, nil
}

func checkInfluences(plan *filesystem.Plan, scope models.Scope) error {
	for _, level := range scope.Levels() {
		for _, other := range []string{sharedDoc, userDoc, privateDoc} {
			_, exists, err := plan.Read(path.Join(level.Directory, other))
			if err != nil || exists {
				return errors.New("review possible Claude fallback or duplicate guidance before installing")
			}
		}
	}
	return nil
}

// RenderRule verifies that the selector and rule base still match the source.
func (p Provider) RenderRule(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := item.Extensions["native.path"]
	base := path.Join(item.Scope.Directory, rulesDir) + "/"
	if item.Scope.Validate() != nil || (item.Kind != models.Conditional && item.Kind != models.Guidance) ||
		item.Source.Tool != nativeTool ||
		len(item.Files) != 1 ||
		!models.ValidPath(name) ||
		!strings.HasPrefix(name, base) ||
		!strings.HasSuffix(name, ".md") {
		return nil, errors.New("cannot preserve rule scope")
	}
	data := item.Files[0].Data
	current, err := mapper.Rule(name, item.Scope, data)
	if err != nil || current.Kind != item.Kind || current.Activation != item.Activation ||
		bytes.Contains(data, []byte("@")) {
		return nil, errors.New("review changed rule selectors or unresolved references")
	}
	return []models.File{{Path: name, Data: data}}, nil
}

// RenderSkill proposes a bundle only when user and model invocation remain safe.
func (p Provider) RenderSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path.Base(item.Path) == "synced" {
		return nil, errors.New("reserved skill directory")
	}
	check := models.Artifact{Files: item.Files}
	if err := mapper.ApplyPolicy(&check); err != nil {
		return nil, err
	}
	if len(check.Warnings) > 0 ||
		(check.Activation != "" || item.Source.Tool == nativeTool) && check.Activation != item.Activation {
		return nil, errors.New("review Claude execution or invocation settings")
	}
	return agentskills.Render(item, ".claude/skills")
}
