package kiro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"

	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/kiro"
	native "github.com/craigh33/cairn/internal/models/kiro"
	"github.com/craigh33/cairn/pkg/models"
)

// CheckResources reports missing custom agent declarations without loading resources.
func (p Provider) CheckResources(ctx context.Context, agent string, items []models.Artifact) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !models.ValidName(agent) {
		return nil, errors.New("select a Kiro agent by name")
	}
	data, found, err := filesystem.NewPlan(p.root).Read(path.Join(".kiro/agents", agent+".json"))
	if err != nil || !found {
		return nil, errors.New("cannot read selected Kiro agent in this root")
	}
	var config *native.Agent
	if json.Unmarshal(data, &config) != nil || config == nil {
		return nil, errors.New("invalid Kiro agent resource declarations")
	}
	var warnings []string
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Source.Tool != "kiro" || item.Kind == models.Note || !models.ValidPath(item.Extensions["native.path"]) {
			return nil, errors.New("select native Kiro steering or skills")
		}
		uri := mapper.Resource(item)
		if !mapper.Declares(*config, uri) {
			warnings = append(
				warnings,
				fmt.Sprintf("Kiro agent %q has no recognised resource matching %q.", agent, uri),
			)
		}
	}
	return warnings, nil
}
