// Package codex translates Codex-specific metadata.
package codex

import (
	"errors"

	"go.yaml.in/yaml/v3"

	native "github.com/craigh33/cairn/internal/models/codex"
	"github.com/craigh33/cairn/pkg/models"
)

// ApplyPolicy reads activation without provisioning dependencies.
func ApplyPolicy(item *models.Artifact) error {
	for _, file := range item.Files {
		if file.Path != "agents/openai.yaml" {
			continue
		}
		var opts native.Options
		if yaml.Unmarshal(file.Data, &opts) != nil {
			return errors.New("invalid Codex skill metadata")
		}
		if opts.Policy.Implicit != nil && !*opts.Policy.Implicit {
			item.Activation = "manual"
		}
		if len(opts.Dependencies) > 0 {
			item.Warnings = append(item.Warnings, "Check Codex tool dependencies before use")
			item.Targets = []string{"codex"}
		}
	}
	return nil
}
