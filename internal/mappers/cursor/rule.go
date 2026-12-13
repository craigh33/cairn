// Package cursor maps Cursor candidates without claiming client precedence.
package cursor

import (
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/cursor"
	"github.com/craigh33/cairn/pkg/models"
)

// Mode identifies conservative MDC candidates.
func Mode(name string, data []byte) (markdown.Activation, error) {
	if !strings.HasSuffix(name, ".mdc") {
		return markdown.Activation{}, errors.New("verify legacy or shared rule discovery")
	}
	raw, err := agentskills.Frontmatter(data)
	var rule native.Rule
	if err != nil || yaml.Unmarshal(raw, &rule) != nil || rule.Always == nil {
		return markdown.Activation{}, errors.New("invalid or ambiguous Cursor activation")
	}
	glob := markdown.Patterns(rule.Globs)
	if rule.Globs != nil && rule.Globs != "" && !glob {
		return markdown.Activation{}, errors.New("invalid Cursor glob")
	}
	switch {
	case *rule.Always && glob:
		return markdown.Activation{}, errors.New("conflicting Cursor selectors")
	case *rule.Always:
		return markdown.Activation{}, nil
	case glob:
		return markdown.Selected("glob", rule.Globs)
	case strings.TrimSpace(rule.Description) != "":
		return markdown.Selected("agent", rule.Description)
	default:
		return markdown.Activation{Mode: "manual"}, nil
	}
}

// Policy preserves manual-only skills.
func Policy(item *models.Artifact) error {
	for _, file := range item.Files {
		if file.Path != "SKILL.md" {
			continue
		}
		raw, err := agentskills.Frontmatter(file.Data)
		var skill native.Skill
		if err != nil || yaml.Unmarshal(raw, &skill) != nil {
			return errors.New("invalid Cursor invocation policy")
		}
		if skill.Manual {
			item.Activation = "manual"
		}
	}
	return nil
}
