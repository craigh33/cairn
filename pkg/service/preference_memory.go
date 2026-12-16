package service

import (
	"errors"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// PreferenceMemory records the private note revision used to propose wording.
// Later edits to that note never change the preference.
type PreferenceMemory struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}

func (m *PreferenceMemory) matches(other *PreferenceMemory) bool {
	return m != nil && other != nil && *m == *other
}

func (p Preference) latestSource() (string, *PreferenceMemory, bool) {
	if p.CorrectedBy != "" {
		return p.CorrectedBy, p.Correction, p.PortableCorrection
	}
	return p.Source, p.Memory, p.Portable
}

func (p Preference) validOrigins() bool {
	if !validPreferenceSource(p.Source, p.Memory, p.Portable) {
		return false
	}
	if p.CorrectedBy == "" {
		return p.Correction == nil && !p.PortableCorrection
	}
	return validPreferenceSource(p.CorrectedBy, p.Correction, p.PortableCorrection)
}

func validPreferenceSource(source string, memory *PreferenceMemory, portable bool) bool {
	if memory == nil && !portable {
		return slices.Contains(ProjectAgents(), source)
	}
	if memory != nil && (portable || !models.ValidName(memory.ID) || memory.Revision <= 0) {
		return false
	}
	return slices.Contains(ProjectAgents(), source) ||
		slices.Contains([]string{"cairn", "cursor", "kiro", "manual"}, source)
}

// SuggestMemory queues one short standing rule from an explicitly selected
// project note. Its scope supplies the project context required for prompts.
func (p *Preferences) SuggestMemory(project string, note models.Memory) (bool, error) {
	if _, err := Fingerprint(note); err != nil || project == "" || note.Scope != (models.Scope{Project: project}) ||
		len(note.Targets) > 0 || Sensitive(models.File{Path: note.Path, Data: []byte(note.Content)}) {
		return false, errors.New("choose an unrestricted memory from the current project")
	}
	text := standingRule(strings.TrimSuffix(strings.TrimSuffix(note.Content, "\n"), "\r"), true)
	if text == "" {
		return false, errors.New("choose one short, non-sensitive rule starting with always, never or prefer")
	}
	return p.suggest(Preference{
		Source: note.Source.Tool, Text: text,
		Memory: &PreferenceMemory{ID: note.ID, Revision: note.Revision},
	})
}
