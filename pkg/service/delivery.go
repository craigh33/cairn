package service

import (
	"errors"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// DeliveryFilter narrows one provider's grant. Exclusions take precedence over
// the optional allowlists. A source is a local tool or a binding/module pair.
type DeliveryFilter struct {
	Sources      []string    `json:"sources,omitempty"`
	Projects     []string    `json:"projects,omitempty"`
	Entries      []string    `json:"entries,omitempty"`
	OnlySources  []string    `json:"only_sources,omitempty"`
	OnlyProjects []string    `json:"only_projects,omitempty"`
	OnlyEntries  []string    `json:"only_entries,omitempty"`
	Paused       bool        `json:"paused,omitempty"`
	Skills       SkillFilter `json:"skills,omitzero"`
}

// SkillFilter narrows separately approved module skills for one reader.
type SkillFilter struct {
	Disabled    bool     `json:"disabled,omitempty"`
	Sources     []string `json:"sources,omitempty"`
	OnlySources []string `json:"only_sources,omitempty"`
	Entries     []string `json:"entries,omitempty"`
	OnlyEntries []string `json:"only_entries,omitempty"`
}

// Allows checks a module and its qualified skill ID, independent of memory access.
func (s SkillFilter) Allows(module, entry string) bool {
	return !s.Disabled && included(module, s.Sources, s.OnlySources) && included(entry, s.Entries, s.OnlyEntries)
}

// LegacySkills preserves the original restrictions, which treated every skill as personal.
func (f DeliveryFilter) LegacySkills() SkillFilter {
	local := func(value string) bool { return !strings.Contains(value, "/") }
	entries := slices.DeleteFunc(slices.Clone(f.OnlyEntries), local)
	sources := slices.DeleteFunc(slices.Clone(f.OnlySources), local)
	return SkillFilter{
		Disabled: !included(PersonalProject, f.Projects, f.OnlyProjects) ||
			len(f.OnlyEntries) > 0 && len(entries) == 0 || len(f.OnlySources) > 0 && len(sources) == 0,
		Sources: slices.DeleteFunc(slices.Clone(f.Sources), local), OnlySources: sources,
		Entries: slices.DeleteFunc(slices.Clone(f.Entries), local), OnlyEntries: entries,
	}
}

// PersonalProject identifies unscoped notes without colliding with project names.
const PersonalProject = "@personal"

// Allows checks a local ID or a fully qualified binding/module/ID.
func (f DeliveryFilter) Allows(source, project, entry string) bool {
	return f.Exclusion(source, project, entry) == ""
}

// Exclusion explains the first restriction blocking a memory, or returns an empty string.
func (f DeliveryFilter) Exclusion(source, project, entry string) string {
	if project == "" {
		project = PersonalProject
	}
	switch {
	case f.Paused:
		return "Memory delivery paused"
	case !included(entry, f.Entries, f.OnlyEntries):
		return "Memory excluded"
	case !included(project, f.Projects, f.OnlyProjects):
		return "Project excluded"
	case !included(source, f.Sources, f.OnlySources):
		return "Source excluded"
	default:
		return ""
	}
}

func included(key string, exclude, only []string) bool {
	return !slices.Contains(exclude, key) && (len(only) == 0 || slices.Contains(only, key))
}

// Validate rejects ambiguous selectors and private filesystem paths.
func (f DeliveryFilter) Validate() error {
	for _, key := range slices.Concat(f.Projects, f.OnlyProjects) {
		if key != PersonalProject && !models.ValidName(key) {
			return errors.New("choose a project name or @personal")
		}
	}
	for _, key := range slices.Concat(f.Sources, f.OnlySources, f.Skills.Sources, f.Skills.OnlySources) {
		if !deliveryKey(key, 2) {
			return errors.New("choose a tool or binding/module as source")
		}
	}
	for _, key := range slices.Concat(f.Entries, f.OnlyEntries) {
		if !deliveryKey(key, 3) {
			return errors.New("choose a note ID or binding/module/ID")
		}
	}
	for _, key := range slices.Concat(f.Skills.Entries, f.Skills.OnlyEntries) {
		if !strings.Contains(key, "/") || !deliveryKey(key, 3) {
			return errors.New("choose a skill as binding/module/ID")
		}
	}
	return nil
}

func deliveryKey(key string, length int) bool {
	parts := strings.Split(key, "/")
	if len(parts) != 1 && len(parts) != length {
		return false
	}
	for _, part := range parts {
		if !models.ValidName(part) {
			return false
		}
	}
	return true
}

// Narrows reports whether a change can be applied without approving any new access.
func (f DeliveryFilter) Narrows(prior DeliveryFilter) bool {
	s, old := f.Skills, prior.Skills
	return (f.Paused || !prior.Paused) && (s.Disabled || !old.Disabled) &&
		restricts(s.Sources, s.OnlySources, old.Sources, old.OnlySources) &&
		restricts(s.Entries, s.OnlyEntries, old.Entries, old.OnlyEntries) &&
		restricts(f.Sources, f.OnlySources, prior.Sources, prior.OnlySources) &&
		restricts(f.Projects, f.OnlyProjects, prior.Projects, prior.OnlyProjects) &&
		restricts(f.Entries, f.OnlyEntries, prior.Entries, prior.OnlyEntries)
}

func restricts(exclude, only, oldExclude, oldOnly []string) bool {
	if len(only) == 0 {
		return len(oldOnly) == 0 && !slices.ContainsFunc(oldExclude, func(s string) bool {
			return !slices.Contains(exclude, s)
		})
	}
	for _, key := range only {
		if !slices.Contains(exclude, key) && !included(key, oldExclude, oldOnly) {
			return false
		}
	}
	return true
}
