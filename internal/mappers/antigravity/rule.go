// Package antigravity interprets native modular triggers.
package antigravity

import (
	"errors"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/antigravity"
)

// Mode keeps unrecognised triggers out of unconditional guidance.
func Mode(name string, data []byte) (markdown.Activation, error) {
	if path.Base(name) == "AGENTS.md" || path.Base(name) == "GEMINI.md" {
		return markdown.Activation{}, nil
	}
	return Modular(data)
}

// Modular requires a valid trigger even when a rule shares a standalone filename.
func Modular(data []byte) (markdown.Activation, error) {
	raw, err := agentskills.Frontmatter(data)
	var rule native.Rule
	if err != nil || yaml.Unmarshal(raw, &rule) != nil {
		return markdown.Activation{}, errors.New("invalid modular rule")
	}
	return activation(rule)
}
func activation(rule native.Rule) (markdown.Activation, error) {
	switch rule.Trigger {
	case "always_on":
		return markdown.Activation{}, nil
	case "manual":
		return markdown.Activation{Mode: "manual"}, nil
	case "glob":
		if strings.TrimSpace(rule.Globs+rule.Glob) != "" {
			return markdown.Selected("glob", rule.Glob, rule.Globs)
		}
	case "model_decision":
		if strings.TrimSpace(rule.Description) != "" {
			return markdown.Selected("model_decision", rule.Description)
		}
	}
	return markdown.Activation{}, errors.New("unknown or incomplete Antigravity trigger")
}
