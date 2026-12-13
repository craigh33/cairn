package agentskills

import (
	"bytes"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// Render returns new file paths and keeps the original bundle immutable.
func Render(item models.Artifact, dir string) ([]models.File, error) {
	if item.Kind != models.Bundle || item.Scope.Validate() != nil || !models.ValidPath(item.Path) {
		return nil, errors.New("invalid skill")
	}
	if item.Activation != "" && item.Activation != "manual" {
		return nil, errors.New("unsupported or disabled invocation policy")
	}
	if err := ValidateReferences(item.Files); err != nil {
		return nil, err
	}
	name := path.Base(item.Path)
	files := slices.Clone(item.Files)
	translate := dir == ".claude/skills" && item.Activation == "manual" && item.Source.Tool != "claude"
	found := false
	for i, file := range files {
		if !models.ValidPath(file.Path) {
			return nil, errors.New("unsafe asset path")
		}
		if file.Path == "SKILL.md" {
			found = true
			data, err := renderDocument(name, file.Data, translate)
			if err != nil {
				return nil, err
			}
			files[i].Data = data
		}
		files[i].Path = path.Join(item.Scope.Directory, dir, name, file.Path)
	}
	if !found {
		return nil, errors.New("missing skill document")
	}
	return files, nil
}

func manual(data []byte) ([]byte, error) {
	head, err := Frontmatter(data)
	if err != nil || strings.Contains(string(head), "disable-model-invocation") {
		return nil, errors.New("review existing invocation control")
	}
	_, body, ok := bytes.Cut(data, []byte("\n"))
	if !ok {
		return nil, errors.New("invalid skill frontmatter")
	}
	return append([]byte("---\ndisable-model-invocation: true\n"), body...), nil
}

func renderDocument(name string, data []byte, translate bool) ([]byte, error) {
	if _, err := Parse(name, data); err != nil {
		return nil, err
	}
	if translate {
		return manual(data)
	}
	return data, nil
}
