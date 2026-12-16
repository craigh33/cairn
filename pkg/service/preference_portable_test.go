package service_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestPreferenceCopy(t *testing.T) {
	t.Parallel()
	original := service.Preference{
		ID: "private-rule", Source: "cursor", Memory: &service.PreferenceMemory{ID: "private-note", Revision: 4},
		Text: "Include the test commands.", Targets: []string{"codex"}, CorrectedBy: "kiro",
		Correction: &service.PreferenceMemory{ID: "other-note", Revision: 3},
	}
	copyRule := original.Copy()
	var p service.Preferences
	if added, err := p.RestorePreference(copyRule); !added || err != nil {
		t.Fatal(err)
	}
	r := p.Items[0]
	if r.ID == original.ID || r.Memory != nil || r.Correction != nil || !r.Portable || !r.PortableCorrection ||
		r.Copy() != copyRule || len(r.Targets) > 0 || p.Context("codex") != "" {
		t.Fatal(r)
	}
	if err := p.Review(r.ID, "approve", "codex"); err != nil {
		t.Fatal(err)
	}
	copyRule.Text = strings.ToLower(copyRule.Text)
	if added, err := p.RestorePreference(copyRule); added || err != nil || p.Revision != 2 || p.Context("codex") == "" {
		t.Fatal("duplicate changed approved rule", err)
	}
	if copyRule.Key("garden") == copyRule.Key("house") || copyRule.Key("garden") == r.Copy().Key("garden") {
		t.Fatal("portable key lost project or content")
	}
}

func TestPreferenceCopyCorrectionProvenance(t *testing.T) {
	t.Parallel()
	var p service.Preferences
	if _, err := p.Suggest("codex", "Always report progress"); err != nil {
		t.Fatal(err)
	}
	id := p.Items[0].ID
	if err := p.Review(id, "approve", "claude"); err != nil {
		t.Fatal(err)
	}
	replace := func(source string, portable, memory bool) {
		t.Helper()
		if err := p.Review(id, "replace", p.Items[1].ID); err != nil {
			t.Fatal(err)
		}
		current := p.Items[0]
		if current.Source != "codex" || current.Portable || current.CorrectedBy != source ||
			current.PortableCorrection != portable || (current.Correction != nil) != memory ||
			!strings.Contains(p.Context("claude"), current.Text) {
			t.Fatal(current)
		}
	}
	copyRule := service.PortablePreference{Source: "cursor", CorrectedBy: "kiro", Text: "Use gofmt"}
	if _, err := p.RestorePreference(copyRule); err != nil {
		t.Fatal(err)
	}
	replace("kiro", true, false)
	if _, err := p.SuggestMemory("garden", projectRule()); err != nil {
		t.Fatal(err)
	}
	replace("cursor", false, true)
	copyRule.CorrectedBy = ""
	if _, err := p.RestorePreference(copyRule); err != nil {
		t.Fatal(err)
	}
	replace("cursor", true, false)
	if _, err := p.Suggest("claude", "Use descriptive names"); err != nil {
		t.Fatal(err)
	}
	replace("claude", false, false)
}

func TestPortablePreferenceValidation(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "always use secret", "always use /Users/dev/code", "always use ~/work", "use C:\\work\\local", "use /tmp/fixture", "run /workspace/config/test.sh", "use /opt/services/private", "use \x1b[0m", strings.Repeat("x", 321)} {
		var p service.Preferences
		if added, err := p.RestorePreference(
			service.PortablePreference{Text: text, Source: "claude"},
		); added || err == nil ||
			p.Revision != 0 {
			t.Fatal("accepted unsafe preference")
		}
	}
	var p service.Preferences
	if _, err := p.Suggest("cursor", "Use concise notes"); err == nil {
		t.Fatal("source requires memory or portable provenance")
	}
	for _, r := range []service.PortablePreference{
		{Source: "obsidian", Text: "Use tests"}, {Source: "claude", CorrectedBy: "unknown", Text: "Use tests"},
	} {
		if _, err := p.RestorePreference(r); err == nil {
			t.Fatal("unknown origin")
		}
	}
	for _, r := range []service.Preference{
		{ID: "rule", Source: "claude", PortableCorrection: true, Text: "Use tests"},
		{ID: "rule", Source: "cursor", Portable: true, Memory: &service.PreferenceMemory{ID: "note", Revision: 1}, Text: "Use tests"},
	} {
		p = service.Preferences{Revision: 1, Items: []service.Preference{r}}
		if p.Check() == nil {
			t.Fatal("accepted conflicting provenance")
		}
	}
}
