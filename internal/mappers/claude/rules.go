package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// Rule maps YAML paths without broadening an invalid selector.
func Rule(relative string, scope models.Scope, data []byte) (models.Artifact, error) {
	item := markdown.Document("claude", relative, scope, models.Guidance, data)
	if !bytes.HasPrefix(data, []byte("---")) {
		return item, nil
	}
	raw, err := agentskills.Frontmatter(data)
	if err != nil {
		return models.Artifact{}, err
	}
	var meta native.RuleMetadata
	if yaml.Unmarshal(raw, &meta) != nil {
		return models.Artifact{}, errors.New("malformed rule frontmatter")
	}
	var selectors []string
	switch value := meta.Paths.(type) {
	case string:
		selectors = strings.Split(value, ",")
	case []any:
		for _, v := range value {
			s, ok := v.(string)
			if !ok {
				return models.Artifact{}, errors.New("invalid rule selector")
			}
			selectors = append(selectors, s)
		}
	default:
		return models.Artifact{}, errors.New("missing or ambiguous rule selector")
	}
	if len(selectors) == 0 {
		return models.Artifact{}, errors.New("empty rule selectors")
	}
	for _, selector := range selectors {
		if strings.TrimSpace(selector) == "" {
			return models.Artifact{}, errors.New("blank rule selector")
		}
	}
	encoded, err := json.Marshal(selectors)
	if err != nil {
		return models.Artifact{}, errors.New("invalid rule selectors")
	}
	item.Kind = models.Conditional
	item.Activation = string(encoded)
	item.Targets = []string{"claude"}
	return item, nil
}
