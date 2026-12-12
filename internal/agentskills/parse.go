// Package agentskills reads inert Agent Skills bundles.
package agentskills

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Metadata contains common fields and preserves native extensions.
type Metadata struct {
	Name          string         `yaml:"name"`
	Description   string         `yaml:"description"`
	Compatibility string         `yaml:"compatibility"`
	Extra         map[string]any `yaml:",inline"`
}

// Frontmatter extracts a leading YAML document without interpreting its body.
func Frontmatter(data []byte) ([]byte, error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return nil, errors.New("missing YAML frontmatter")
	}
	const start = 4
	before, _, found := bytes.Cut(append(bytes.Clone(data[start:]), '\n'), []byte("\n---\n"))
	if !found {
		return nil, errors.New("unclosed YAML frontmatter")
	}
	return before, nil
}

// Parse validates portable metadata while keeping the original file intact.
func Parse(dir string, data []byte) (Metadata, error) {
	return parse(dir, data, false)
}

func parse(dir string, data []byte, infer bool) (Metadata, error) {
	raw, err := Frontmatter(data)
	if err != nil {
		return Metadata{}, err
	}
	var meta Metadata
	if yaml.Unmarshal(raw, &meta) != nil {
		return Metadata{}, errors.New("invalid skill metadata")
	}
	if infer && meta.Name == "" {
		meta.Name = dir
	}
	const maxDescription = 1024
	const maxCompatibility = 500
	valid, _ := regexp.MatchString(`^[a-z0-9][a-z0-9-]{0,63}$`, meta.Name)
	if !valid || strings.Contains(meta.Name, "--") || strings.HasSuffix(meta.Name, "-") || meta.Name != dir {
		return Metadata{}, errors.New("invalid or mismatched skill name")
	}
	if strings.TrimSpace(meta.Description) == "" || utf8.RuneCountInString(meta.Description) > maxDescription {
		return Metadata{}, errors.New("invalid skill description")
	}
	if utf8.RuneCountInString(meta.Compatibility) > maxCompatibility {
		return Metadata{}, errors.New("invalid compatibility length")
	}
	return meta, nil
}
