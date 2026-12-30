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
	if err != nil || yaml.Unmarshal(raw, &rule) != nil {
		return markdown.Activation{}, errors.New("invalid or ambiguous Cursor activation")
	}
	return activation(rule)
}

func activation(rule native.Rule) (markdown.Activation, error) {
	always, ok := rule.Always.(bool)
	if !ok {
		return markdown.Activation{}, errors.New("set alwaysApply to true or false in the Cursor rule")
	}
	description, ok := rule.Description.(string)
	if !ok && rule.Description != nil {
		return markdown.Activation{}, errors.New("use text for the Cursor rule description")
	}
	glob := markdown.Patterns(rule.Globs)
	if rule.Globs != nil && rule.Globs != "" && !glob {
		return markdown.Activation{}, errors.New("invalid Cursor glob")
	}
	switch {
	case always && glob:
		return markdown.Activation{}, errors.New("conflicting Cursor selectors")
	case always:
		return markdown.Activation{}, nil
	case glob:
		return markdown.Selected("glob", rule.Globs)
	case strings.TrimSpace(description) != "":
		return markdown.Selected("agent", description)
	default:
		return markdown.Activation{Mode: "manual"}, nil
	}
}

// Policy restricts native bundles to Cursor and preserves manual-only skills.
func Policy(item *models.Artifact) error {
	item.Targets = []string{"cursor"}
	for _, file := range item.Files {
		if file.Path != "SKILL.md" {
			continue
		}
		raw, err := agentskills.Frontmatter(file.Data)
		// An omitted control defaults to false. An explicit null is ambiguous.
		skill := native.Skill{Manual: false}
		if err != nil || yaml.Unmarshal(raw, &skill) != nil {
			return errors.New("invalid Cursor invocation policy")
		}
		manual, ok := skill.Manual.(bool)
		if !ok {
			return errors.New("set disable-model-invocation to true or false in the Cursor skill")
		}
		if manual {
			item.Activation = "manual"
		}
	}
	return nil
}
