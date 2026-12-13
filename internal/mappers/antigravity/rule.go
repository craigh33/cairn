// Package antigravity interprets native modular triggers.
package antigravity

import (
	"errors"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	native "github.com/craigh33/cairn/internal/models/antigravity"
)

// Mode keeps unrecognised triggers out of unconditional guidance.
func Mode(name string, data []byte) (string, error) {
	if path.Base(name) == "AGENTS.md" || path.Base(name) == "GEMINI.md" {
		return "", nil
	}
	return Modular(data)
}

// Modular requires a valid trigger even when a rule shares a standalone filename.
func Modular(data []byte) (string, error) {
	raw, err := agentskills.Frontmatter(data)
	var rule native.Rule
	if err != nil || yaml.Unmarshal(raw, &rule) != nil {
		return "", errors.New("invalid modular rule")
	}
	return activation(rule)
}
func activation(rule native.Rule) (string, error) {
	switch rule.Trigger {
	case "always_on":
		return "", nil
	case "manual":
		return "manual", nil
	case "glob":
		if strings.TrimSpace(rule.Globs+rule.Glob) != "" {
			return "glob", nil
		}
	case "model_decision":
		if strings.TrimSpace(rule.Description) != "" {
			return "model_decision", nil
		}
	}
	return "", errors.New("unknown or incomplete Antigravity trigger")
}
