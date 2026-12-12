// Package claude translates Claude metadata into portable policy.
package claude

import (
	"bytes"
	"errors"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	native "github.com/craigh33/cairn/internal/models/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// ApplyPolicy marks restrictions without evaluating dynamic commands.
func ApplyPolicy(item *models.Artifact) error {
	for _, file := range item.Files {
		if file.Path != "SKILL.md" {
			continue
		}
		raw, err := agentskills.Frontmatter(file.Data)
		if err != nil {
			return err
		}
		var policy native.Policy
		if yaml.Unmarshal(raw, &policy) != nil {
			return errors.New("invalid Claude invocation policy")
		}
		applyInvocation(item, policy)
		for _, marker := range []string{"allowed-tools:", "hooks:", "agent:", "context:", "!`", "!\"\"\""} {
			if bytes.Contains(file.Data, []byte(marker)) {
				item.Warnings = append(item.Warnings, "Claude-specific execution or tool policy needs review")
				item.Targets = []string{"claude"}
				break
			}
		}
	}
	return nil
}

func applyInvocation(item *models.Artifact, policy native.Policy) {
	if policy.DisableModel {
		item.Activation = "manual"
	}
	if policy.UserInvocable != nil && !*policy.UserInvocable {
		item.Activation = "model-only"
		if policy.DisableModel {
			item.Activation = "disabled"
		}
	}
}
