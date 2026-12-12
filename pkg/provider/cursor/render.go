package cursor

import (
	"context"
	"errors"
	"path"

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
