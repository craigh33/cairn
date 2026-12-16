package service

import (
	"errors"
	"regexp"

	"github.com/craigh33/cairn/pkg/models"
)

// PortablePreference contains only reviewed wording and provider names.
// A copy has neither a reference to a private record nor a recipient list.
type PortablePreference struct {
	Source      string `json:"source"                 toml:"source"`
	CorrectedBy string `json:"corrected_by,omitempty" toml:"corrected_by,omitempty"`
	Text        string `json:"text"                   toml:"text"`
}

// Copy selects the only fields that can travel between checkouts.
func (p Preference) Copy() PortablePreference {
	return PortablePreference{Source: p.Source, CorrectedBy: p.CorrectedBy, Text: p.Text}
}

// Key identifies one exact copy in a logical project independently of private IDs.
func (r PortablePreference) Key(project string) string {
	return models.StableID(r.Source, models.Scope{Project: project}, r.CorrectedBy+"\x00"+r.Text)
}

// Check rejects unsupported origins, credentials and local paths on both sides of a transfer.
func (r PortablePreference) Check() error {
	local := regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9_.-])(?:~[/\\]|[a-z]:[/\\]|[/\\]|file:|\$\{?home\b|%userprofile%)`,
	)
	if !validPreference(r.Text) || local.MatchString(r.Text) || !r.pending().validOrigins() {
		return errors.New("choose a supported rule without sensitive details or local paths")
	}
	return nil
}

func (r PortablePreference) pending() Preference {
	return Preference{
		Source:             r.Source,
		CorrectedBy:        r.CorrectedBy,
		Text:               r.Text,
		Portable:           true,
		PortableCorrection: r.CorrectedBy != "",
	}
}

// RestorePreference adds the exact reviewed wording as a new private suggestion.
// Any matching local rule retains its existing approval and provenance.
func (p *Preferences) RestorePreference(r PortablePreference) (bool, error) {
	if err := r.Check(); err != nil {
		return false, err
	}
	return p.suggest(r.pending())
}
