// Package kiro preserves Kiro steering controls.
package kiro

import (
	"bytes"
	"errors"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/kiro"
)

// Mode preserves explicit and implicit inclusion without resolving references.
func Mode(name string, data []byte) (markdown.Activation, error) {
	if path.Base(name) == "AGENTS.md" {
		return markdown.Activation{}, nil
	}
	if !bytes.HasPrefix(data, []byte("---")) {
		if bytes.Contains(data, []byte("inclusion:")) || bytes.Contains(data, []byte("fileMatchPattern:")) {
			return markdown.Activation{}, errors.New("misplaced steering controls")
		}
		return markdown.Activation{}, nil
	}
	raw, err := agentskills.Frontmatter(data)
	var meta native.Steering
	if err != nil || yaml.Unmarshal(raw, &meta) != nil {
		return markdown.Activation{}, errors.New("invalid Kiro frontmatter")
	}
	return activation(meta)
}

func activation(meta native.Steering) (markdown.Activation, error) {
	var mode string
	if meta.Inclusion.IsZero() {
		mode = "always"
	} else if meta.Inclusion.Decode(&mode) != nil || mode == "" {
		return markdown.Activation{}, errors.New("invalid Kiro inclusion value")
	}
	if mode != "fileMatch" && !meta.Pattern.IsZero() {
		return markdown.Activation{}, errors.New("fileMatchPattern requires fileMatch inclusion")
	}
	switch mode {
	case "always":
		return markdown.Activation{}, nil
	case "manual":
		return markdown.Activation{Mode: "manual"}, nil
	case "auto":
		if strings.TrimSpace(meta.Name) != "" && strings.TrimSpace(meta.Description) != "" {
			return markdown.Selected("auto", meta.Name, meta.Description)
		}
	case "fileMatch":
		var pattern any
		if meta.Pattern.Decode(&pattern) == nil && markdown.Patterns(pattern) {
			return markdown.Selected("fileMatch", pattern)
		}
	}
	return markdown.Activation{}, errors.New("unknown or incomplete steering mode")
}
