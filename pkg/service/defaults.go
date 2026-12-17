package service

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

// Defaults is a private profile's catalog. One revision covers both the wording
// and all checkout approvals so any change invalidates an outstanding preview.
type Defaults struct {
	Revision int64     `json:"revision"`
	Items    []Default `json:"items"`
}

// Default is a user-authored rule. Only explicitly selected checkouts receive it.
// Projects is keyed by opaque checkout bindings and belongs in private storage.
type Default struct {
	ID       string                `json:"id"`
	Text     string                `json:"text"`
	Projects map[string]DefaultUse `json:"projects,omitempty"`
}

// DefaultUse selects recipients in one checkout. Empty Text uses the default
// wording. A nonempty alternate replaces it in this checkout only.
type DefaultUse struct {
	Text    string   `json:"text,omitempty"`
	Targets []string `json:"targets"`
}

const (
	maxDefaultProjects = 256
	defaultAdd         = "add"
	defaultEdit        = "edit"
	defaultRemove      = "remove"
	defaultUse         = "use"
	defaultOff         = "off"
)

// Check validates the entire private catalog, including stored approvals.
func (d *Defaults) Check() error {
	if d == nil || d.Revision < 0 || len(d.Items) > maxRules ||
		(d.Revision == 0 && len(d.Items) > 0) || (d.Revision > 0 && d.Items == nil) {
		return errors.New("invalid personal defaults")
	}
	if len(d.Items) == 0 {
		return nil
	}
	validText := newPreferenceValidator()
	seen := map[string]bool{}
	projects := map[string]bool{}
	for i, item := range d.Items {
		if !models.ValidName(item.ID) || seen[item.ID] || !validText(item.Text) ||
			len(item.Projects) > maxDefaultProjects {
			return errors.New("invalid personal default")
		}
		seen[item.ID] = true
		if slices.ContainsFunc(
			d.Items[:i],
			func(other Default) bool { return strings.EqualFold(item.Text, other.Text) },
		) {
			return errors.New("personal default already exists")
		}
		for binding, use := range item.Projects {
			if !models.ValidName(binding) || !validTargets(use.Targets) ||
				(use.Text != "" && !validText(use.Text)) {
				return errors.New("invalid personal default approval")
			}
			projects[binding] = true
		}
	}
	return d.checkBudgets(projects)
}

func (d *Defaults) checkBudgets(projects map[string]bool) error {
	var empty Preferences
	for binding := range projects {
		for _, tool := range ProjectAgents() {
			if _, overflow := empty.WithDefaults(*d, binding, tool); overflow {
				return errors.New("preference limit reached, shorten or disable a default first")
			}
		}
	}
	return nil
}

// Change applies one explicit decision to a copy, leaving previous reviews intact.
// Add, edit and remove affect the profile. Editing suspends all approvals.
// Use replaces one checkout's wording and recipients. Off clears just that use.
func (d *Defaults) Change(binding, action, id, text string, targets []string) error {
	if err := d.Check(); err != nil {
		return err
	}
	if d.Revision == math.MaxInt64 {
		return errors.New("invalid personal defaults revision")
	}
	if err := checkDefaultOptions(binding, action, id, text, targets); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	next := Defaults{Revision: d.Revision + 1, Items: slices.Clone(d.Items)}
	i := slices.IndexFunc(next.Items, func(item Default) bool { return item.ID == id })
	if action != defaultAdd && i < 0 {
		return errors.New("unknown personal default, review the list again")
	}
	switch action {
	case defaultAdd:
		next.Items = append(next.Items, Default{ID: uuid.NewString(), Text: text})
	case defaultEdit:
		next.Items[i] = Default{ID: id, Text: text}
	case defaultRemove:
		next.Items = slices.Delete(next.Items, i, i+1)
	case defaultUse, defaultOff:
		if err := next.Items[i].setUse(binding, action, text, targets); err != nil {
			return err
		}
	default:
		return errors.New("unknown personal default decision")
	}
	if err := next.Check(); err != nil {
		return err
	}
	*d = next
	return nil
}

func checkDefaultOptions(binding, action, id, text string, targets []string) error {
	if (binding != "" || action == defaultUse || action == defaultOff) && !models.ValidName(binding) {
		return errors.New("choose a checkout for this default")
	}
	if (action != defaultUse && len(targets) > 0) || (action == defaultAdd && id != "") ||
		((action == defaultRemove || action == defaultOff) && text != "") {
		return errors.New("unexpected personal default options")
	}
	if action == defaultUse && !validTargets(targets) {
		return errors.New("choose distinct project agents for this default")
	}
	if (action == defaultAdd || action == defaultEdit || text != "") && !validPreference(strings.TrimSpace(text)) {
		return errors.New("use one line up to 320 bytes without sensitive content")
	}
	return nil
}

func (item *Default) setUse(binding, action, text string, targets []string) error {
	projects := maps.Clone(item.Projects)
	if action == defaultOff {
		if _, exists := projects[binding]; !exists {
			return errors.New("personal default is already off for this checkout")
		}
		delete(projects, binding)
		if len(projects) == 0 {
			projects = nil
		}
	} else {
		if projects == nil {
			projects = map[string]DefaultUse{}
		}
		projects[binding] = DefaultUse{Text: text, Targets: slices.Clone(targets)}
	}
	item.Projects = projects
	return nil
}

// WithDefaults renders checked project preferences first, then approved defaults
// for this checkout and tool. The result reports whether any whole rule was
// omitted because a later project change left insufficient space.
func (p *Preferences) WithDefaults(defaults Defaults, binding, tool string) (string, bool) {
	text, omitted := p.renderDefaults(defaults, binding, tool)
	return text, len(omitted) > 0
}

// OmittedDefaults lists the IDs of approved defaults that do not fit at startup
// for this checkout and agent. Equivalent wording already delivered counts as present.
func (p *Preferences) OmittedDefaults(defaults Defaults, binding, tool string) []string {
	_, omitted := p.renderDefaults(defaults, binding, tool)
	return omitted
}

func (p *Preferences) renderDefaults(defaults Defaults, binding, tool string) (string, []string) {
	var rendered strings.Builder
	rendered.WriteString(p.Context(tool))
	if !models.ValidName(binding) || !slices.Contains(ProjectAgents(), tool) {
		return rendered.String(), nil
	}
	var seen []string
	for _, item := range p.Items {
		if slices.Contains(item.Targets, tool) {
			seen = append(seen, item.Text)
		}
	}
	var omitted []string
	for _, item := range defaults.Items {
		use, ok := item.Projects[binding]
		if !ok || !slices.Contains(use.Targets, tool) {
			continue
		}
		text := use.Text
		if text == "" {
			text = item.Text
		}
		if slices.ContainsFunc(seen, func(s string) bool { return strings.EqualFold(s, text) }) {
			continue
		}
		line := "\n- " + text
		if rendered.Len() == 0 {
			// Reuse the same project heading even when no project rules are active.
			first := Preferences{Items: []Preference{{Text: text, Targets: use.Targets}}}
			line = first.Context(tool)
		}
		if rendered.Len()+len(line) > contextBudget {
			omitted = append(omitted, item.ID)
			continue
		}
		seen = append(seen, text)
		rendered.WriteString(line)
	}
	return rendered.String(), omitted
}
