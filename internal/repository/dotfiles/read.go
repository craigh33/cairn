package dotfiles

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/pkg/models"
)

// Read validates the manifest and reopens inert files without any local index.
func Read(ctx context.Context, dir string) ([]models.Artifact, error) {
	return readEntries(ctx, dir, "")
}

// ReadEntry opens a selected manifest entry without accessing other bundles.
func ReadEntry(ctx context.Context, dir string, entry models.Entry) (models.Artifact, error) {
	if err := ctx.Err(); err != nil {
		return models.Artifact{}, err
	}
	if entry.Validate() != nil || !strings.HasPrefix(entry.Path, entry.Scope.Prefix()+"/") {
		return models.Artifact{}, errors.New("invalid entry or scope")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return models.Artifact{}, errors.New("cannot open checkout")
	}
	defer root.Close()
	return readOne(ctx, filesystem.NewPlan(dir), root, entry)
}

// ProjectSkills opens only skill bundles belonging to the requested project.
func ProjectSkills(ctx context.Context, dir, project string) ([]models.Artifact, error) {
	if !models.ValidName(project) {
		return nil, errors.New("select a project")
	}
	return readEntries(ctx, dir, project)
}

func readEntries(ctx context.Context, dir, project string) ([]models.Artifact, error) {
	plan := filesystem.NewPlan(dir)
	manifest, raw, err := Load(plan)
	if err != nil {
		return nil, err
	}
	if raw == nil && project != "" {
		return nil, nil
	}
	if raw == nil {
		return nil, errors.New("checkout has no cairn.json")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open checkout")
	}
	defer root.Close()
	items := make([]models.Artifact, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(entry.Path, entry.Scope.Prefix()+"/") {
			return nil, errors.New("entry outside its scope")
		}
		if project != "" && (entry.Scope != (models.Scope{Project: project}) || entry.Kind != models.Bundle) {
			continue
		}
		item, err := readOne(ctx, plan, root, entry)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func readOne(ctx context.Context, plan *filesystem.Plan, root *os.Root, entry models.Entry) (models.Artifact, error) {
	item := models.Artifact{Entry: entry}
	if entry.Kind == models.Bundle {
		files, _, err := agentskills.ReadNative(ctx, root, entry.Path, entry.Source.Tool)
		if err != nil {
			return models.Artifact{}, err
		}
		item.Files = files
		return verifyBundle(item)
	}
	data, exists, err := plan.Read(entry.Path)
	if err != nil || !exists || len(data) == 0 {
		return models.Artifact{}, errors.New("missing or empty document")
	}
	item.Files = []models.File{{Path: path.Base(entry.Path), Data: data}}
	return item, nil
}

func verifyPolicy(item models.Artifact) error {
	switch item.Source.Tool {
	case "claude":
		return agentskills.VerifyPolicy(item, claude.ApplyPolicy)
	case "codex":
		if item.Activation == "disabled" {
			return nil
		}
		return agentskills.VerifyPolicy(item, codex.ApplyPolicy)
	default:
		return nil
	}
}

func verifyBundle(item models.Artifact) (models.Artifact, error) {
	if err := agentskills.ValidateReferences(item.Files); err != nil {
		item.Warnings = append(item.Warnings, err.Error())
	}
	return item, verifyPolicy(item)
}
