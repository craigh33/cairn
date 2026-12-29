package dotfiles

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// PreferenceCopies is a separate, inactive collection. Keeping it out of the
// note manifest prevents automatic refresh or agent search from importing it.
type PreferenceCopies struct {
	Version int                          `toml:"version"`
	Project string                       `toml:"project"`
	Rules   []service.PortablePreference `toml:"rules"`
}

const (
	preferenceLimit = 64 * 1024
	maxCopies       = 64
)

// Path returns the library-relative file for this project label.
func (c PreferenceCopies) Path() string {
	return (models.Scope{Project: c.Project}).Prefix() + "/preferences.toml"
}

// ReadPreferences checks the exact scope and refuses to discard unknown fields
// or to overwrite content that already belongs to a manifest entry.
func ReadPreferences(plan *filesystem.Plan, project string) (PreferenceCopies, []byte, error) {
	var empty PreferenceCopies
	if !models.ValidName(project) {
		return empty, nil, errors.New("select a project for portable preferences")
	}
	c := PreferenceCopies{Version: 1, Project: project, Rules: []service.PortablePreference{}}
	manifest, _, err := Load(plan)
	if err != nil {
		return empty, nil, err
	}
	for _, entry := range manifest.Entries {
		if strings.EqualFold(entry.Path, c.Path()) {
			return empty, nil, errors.New("a library entry already uses the preference path")
		}
	}
	return c.read(plan)
}

// PreferenceProjects finds valid, nonempty copies immediately under projects.
// Bound both the number of files and the size of each read on Switch agent.
func PreferenceProjects(ctx context.Context, plan *filesystem.Plan) []string {
	const maxProjects = 256
	dirs, err := plan.Directories("projects")
	if err != nil {
		return nil
	}
	var projects []string
	for _, dir := range dirs[:min(len(dirs), maxProjects)] {
		if ctx.Err() != nil {
			break
		}
		project := path.Base(dir)
		if !models.ValidName(project) {
			continue
		}
		c, _, err := (PreferenceCopies{Project: project}).read(plan)
		if err == nil && len(c.Rules) > 0 {
			projects = append(projects, project)
		}
	}
	return projects
}

func (c PreferenceCopies) read(plan *filesystem.Plan) (PreferenceCopies, []byte, error) {
	raw, exists, err := plan.ReadLimit(c.Path(), preferenceLimit)
	if err != nil || !exists {
		return c, nil, err
	}
	file, ok := DecodePreferences(raw, c.Project)
	if !ok {
		return PreferenceCopies{}, nil, errors.New(
			"invalid or mismatched portable preferences, review the project file",
		)
	}
	return file, raw, nil
}

// DecodePreferences verifies a project file before backup or local use.
// TOML keys are case sensitive. Struct decoding alone would accept both text
// and TEXT, silently discarding a value when the file is rewritten.
func DecodePreferences(raw []byte, expected string) (PreferenceCopies, bool) {
	var fields map[string]any
	var c PreferenceCopies
	if len(raw) > preferenceLimit || toml.Unmarshal(raw, &fields) != nil || len(fields) != 3 ||
		fields["version"] != int64(1) {
		return c, false
	}
	project, projectOK := fields["project"].(string)
	rules, rulesOK := fields["rules"].([]any)
	if !projectOK || project != expected || !rulesOK || len(rules) > maxCopies {
		return c, false
	}
	c = PreferenceCopies{Version: 1, Project: project, Rules: make([]service.PortablePreference, 0, len(rules))}
	for _, rawRule := range rules {
		m, ok := rawRule.(map[string]any)
		if !ok {
			return c, false
		}
		source, sourceOK := m["source"].(string)
		text, textOK := m["text"].(string)
		corrected, correctedOK := m["corrected_by"].(string)
		validFields := len(m) == 2 || len(m) == 3 && correctedOK && corrected != ""
		if !sourceOK || !textOK || !validFields {
			return c, false
		}
		c.Rules = append(c.Rules, service.PortablePreference{Source: source, Text: text, CorrectedBy: corrected})
	}
	return c, c.Check() == nil
}

// Check validates the entire collection before rendering any rule.
func (c PreferenceCopies) Check() error {
	if c.Version != 1 || !models.ValidName(c.Project) || c.Rules == nil || len(c.Rules) > maxCopies {
		return errors.New("expected v1 project preferences with at most 64 rules")
	}
	for i, rule := range c.Rules {
		if err := rule.Check(); err != nil {
			return err
		}
		if slices.ContainsFunc(c.Rules[:i], func(other service.PortablePreference) bool {
			return strings.EqualFold(rule.Text, other.Text)
		}) {
			return errors.New("rule already in portable preferences")
		}
	}
	return nil
}

// File renders only the validated portable fields, excluding comments and local state.
func (c PreferenceCopies) File() (models.File, error) {
	if err := c.Check(); err != nil {
		return models.File{}, err
	}
	data, err := toml.Marshal(c)
	if err != nil || len(data) > preferenceLimit {
		return models.File{}, errors.New("cannot encode portable preferences")
	}
	return models.File{Path: c.Path(), Data: data}, nil
}

// Stage checks the complete collection before replacing the reviewed version.
func (c PreferenceCopies) Stage(plan *filesystem.Plan, original []byte) error {
	file, err := c.File()
	if err != nil {
		return err
	}
	return plan.Add(file, original)
}
