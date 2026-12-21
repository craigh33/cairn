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
	Sources      []string `json:"sources,omitempty"`
	Projects     []string `json:"projects,omitempty"`
	Entries      []string `json:"entries,omitempty"`
	OnlySources  []string `json:"only_sources,omitempty"`
	OnlyProjects []string `json:"only_projects,omitempty"`
	OnlyEntries  []string `json:"only_entries,omitempty"`
}

// PersonalProject identifies unscoped notes without colliding with project names.
const PersonalProject = "@personal"

// Allows checks a local ID or a fully qualified binding/module/ID.
func (f DeliveryFilter) Allows(source, project, entry string) bool {
	if project == "" {
		project = PersonalProject
	}
	return included(source, f.Sources, f.OnlySources) &&
		included(project, f.Projects, f.OnlyProjects) &&
		included(entry, f.Entries, f.OnlyEntries)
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
	for _, key := range slices.Concat(f.Sources, f.OnlySources) {
		if !deliveryKey(key, 2) {
			return errors.New("choose a tool or binding/module as source")
		}
	}
	for _, key := range slices.Concat(f.Entries, f.OnlyEntries) {
		if !deliveryKey(key, 3) {
			return errors.New("choose a note ID or binding/module/ID")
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
	return restricts(f.Sources, f.OnlySources, prior.Sources, prior.OnlySources) &&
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
