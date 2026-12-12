package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

type fixedDestination struct{}

func (fixedDestination) RenderInstruction(context.Context, models.Artifact) ([]models.File, error) {
	return []models.File{{Path: "AGENTS.md"}}, nil
}

func TestRejectAmbiguousOutputs(t *testing.T) {
	t.Parallel()
	item := models.Artifact{
		Entry: models.Entry{
			ID:       "first",
			Path:     "personal/first.md",
			Source:   models.Origin{Tool: "claude", Format: "markdown"},
			Kind:     models.Guidance,
			Revision: 1,
			Updated:  time.Now(),
		},
	}
	other := item
	other.ID = "second"
	dest := service.Renderers{Tool: "codex", Instructions: fixedDestination{}}
	if _, err := dest.Render(t.Context(), "", []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if result, err := dest.Render(t.Context(), "", []models.Artifact{item, other}); err == nil || len(result) != 0 {
		t.Fatal("duplicate destination accepted")
	}
	for _, kind := range []models.Kind{models.Note, models.Conditional, models.Bundle} {
		item.Kind = kind
		if kind == models.Conditional {
			item.Activation = "manual"
		}
		if result, err := dest.Render(t.Context(), "", []models.Artifact{item}); err == nil || len(result) != 0 {
			t.Fatal("unsupported write accepted")
		}
	}
}
