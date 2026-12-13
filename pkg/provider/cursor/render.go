package cursor

import (
	"context"
	"errors"
	"path"

	"github.com/craigh33/cairn/internal/agentskills"
	mapper "github.com/craigh33/cairn/internal/mappers/cursor"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

// RenderInstruction returns a preview only. Cursor client activation is unverified.
func (p Provider) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if item.Scope.Project == "" {
		return nil, errors.New("select a Cursor project")
	}
	return markdown.Native(ctx, item, "cursor", path.Join(item.Scope.Directory, ".cursor/rules"), ".mdc", mapper.Mode)
}

// RenderRule preserves unresolved client semantics by returning only a native preview.
func (p Provider) RenderRule(ctx context.Context, item models.Artifact) ([]models.File, error) {
	return p.RenderInstruction(ctx, item)
}

// RenderSkill previews the original project bundle without assuming client discovery.
func (p Provider) RenderSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	const dir = ".cursor/skills"
	if item.Scope.Project == "" || item.Source.Tool != "cursor" ||
		item.Extensions["native.path"] != path.Join(item.Scope.Directory, dir, path.Base(item.Path)) {
		return nil, errors.New("select an original Cursor project skill")
	}
	current := models.Artifact{Files: item.Files}
	if err := mapper.Policy(&current); err != nil || current.Activation != item.Activation {
		return nil, errors.New("review changed Cursor invocation controls")
	}
	return agentskills.Render(item, dir)
}
