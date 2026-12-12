package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	native "github.com/craigh33/cairn/internal/models/antigravity"
	"github.com/craigh33/cairn/pkg/models"
)

func ruleNames(plan *filesystem.Plan, scope models.Scope) ([]string, error) {
	base := scope.Directory
	if scope.Project == "" {
		base = ".gemini"
	}
	names := []string{path.Join(base, "AGENTS.md"), path.Join(base, "GEMINI.md")}
	for _, dir := range locations(scope) {
		root := path.Join(scope.Directory, dir)
		names = append(names, path.Join(root, "AGENTS.md"), path.Join(root, "GEMINI.md"))
		defaults, err := plan.List(path.Join(root, "rules"), ".md")
		if err != nil {
			return nil, err
		}
		names = append(names, defaults...)
		data, exists, err := plan.Read(path.Join(root, "rules.json"))
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		extra, err := additional(plan, scope, data)
		if err != nil {
			return nil, err
		}
		for _, name := range extra {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

func additional(plan *filesystem.Plan, scope models.Scope, data []byte) ([]string, error) {
	var manifest native.Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !json.Valid(data) || dec.Decode(&manifest) != nil || len(manifest.Inherits) > 0 {
		return nil, errors.New("review unknown or inherited Antigravity manifest settings")
	}
	base := scope.Directory
	if scope.Project == "" {
		base = ".gemini/config"
	}
	var names []string
	for _, entry := range manifest.Entries {
		if !models.ValidPath(entry.Path) || strings.HasPrefix(entry.Path, "~") {
			return nil, errors.New("unsafe manifest entry")
		}
		root := path.Join(base, entry.Path)
		candidates, err := filterNames(plan, root, entry.Include)
		if err != nil {
			return nil, err
		}
		for _, file := range candidates {
			if !models.ValidPath(file) || !strings.HasSuffix(file, ".md") {
				return nil, errors.New("invalid manifest filter")
			}
			if !slices.Contains(entry.Exclude, file) {
				names = append(names, path.Join(root, file))
			}
		}
	}
	return names, nil
}

func filterNames(plan *filesystem.Plan, root string, candidates []string) ([]string, error) {
	if candidates == nil {
		files, err := plan.List(root, ".md")
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			candidates = append(candidates, path.Base(file))
		}
	}
	return candidates, nil
}
