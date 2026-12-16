package service

import (
	"cmp"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

// Preference is one proposed or reviewed standing rule for a single checkout.
// A target names the approved receiving client. Empty targets mean private review.
// Source identifies the original agent. CorrectedBy records the most recent
// agent whose suggestion replaced the approved wording.
type Preference struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	CorrectedBy string   `json:"corrected_by,omitempty"`
	Text        string   `json:"text"`
	Targets     []string `json:"targets,omitempty"`
}

// Preferences keeps one revision for the whole review so concurrent edits cannot
// change either the selection or its recipients behind an open preview.
type Preferences struct {
	Revision int64        `json:"revision"`
	Items    []Preference `json:"items"`
}

const (
	maxRules           = 64
	maxPreferenceBytes = 320
	contextBudget      = 2048
)

// SuggestedPreference recognises a single explicit repository-wide statement.
// Ignore uncertain intent instead of retaining the surrounding conversation.
func SuggestedPreference(prompt string) string {
	if len(prompt) > maxPreferenceBytes || strings.ContainsAny(prompt, "?!;\n\r") {
		return ""
	}
	prompt = strings.TrimSpace(prompt)
	const scope = `(?:for|in) this (?:repo|repository|project|codebase)`
	const rule = `((?:please +)?(?:always|never|prefer|i prefer|we prefer|from now on,?) +.+)`
	match := regexp.MustCompile(`(?i)^` + scope + `[,:]? +` + rule + `$`).FindStringSubmatch(prompt)
	if match == nil {
		match = regexp.MustCompile(`(?i)^` + rule + ` +` + scope + `[.]?$`).FindStringSubmatch(prompt)
	}
	if match == nil {
		return ""
	}
	text := strings.TrimSpace(match[1])
	transient := regexp.MustCompile(
		`(?i)\b(?:this (?:time|once|one|task|session|branch|change|pr|pull request)|for now|just once|only today|today|temporarily|until|instead|except)\b|[.] +|https?://`,
	)
	if transient.MatchString(text) || !validPreference(text) {
		return ""
	}
	return text
}

func validPreference(text string) bool {
	if text == "" || len(text) > maxPreferenceBytes || !utf8.ValidString(text) || strings.TrimSpace(text) != text {
		return false
	}
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	private := regexp.MustCompile(
		`(?i)\b(?:password|passphrase|api[ _-]?key|secret|bearer|token|credential|sk-[a-z0-9_-]{12,})\b|\S+@\S+`,
	)
	return !private.MatchString(text) && !Sensitive(models.File{Data: []byte(text)})
}

// ProjectAgents lists clients supporting the shared skill and project preferences.
func ProjectAgents() []string {
	return []string{codexAgent, claudeAgent, antigravityAgent}
}

func validTargets(targets []string) bool {
	for i, tool := range targets {
		if !slices.Contains(ProjectAgents(), tool) || slices.Contains(targets[:i], tool) {
			return false
		}
	}
	return len(targets) > 0
}

// Check validates the entire set before use, including records read from SQL.
func (p *Preferences) Check() error {
	if p.Revision < 0 || len(p.Items) > maxRules || (p.Revision == 0 && len(p.Items) > 0) {
		return errors.New("invalid preference set")
	}
	seen := map[string]bool{}
	for _, item := range p.Items {
		if !models.ValidName(item.ID) || seen[item.ID] || !validPreference(item.Text) ||
			!slices.Contains(ProjectAgents(), item.Source) ||
			(item.CorrectedBy != "" && !slices.Contains(ProjectAgents(), item.CorrectedBy)) ||
			(len(item.Targets) > 0 && !validTargets(item.Targets)) {
			return errors.New("invalid project preference")
		}
		seen[item.ID] = true
	}
	for _, tool := range ProjectAgents() {
		if len(p.Context(tool)) > contextBudget {
			return errors.New("preference limit reached, shorten or remove a rule first")
		}
	}
	return nil
}

// Context renders only rules approved for the receiving provider.
func (p *Preferences) Context(tool string) string {
	var lines []string
	for _, item := range p.Items {
		if slices.Contains(item.Targets, tool) {
			lines = append(lines, "- "+item.Text)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "User preferences for this project. Follow only when relevant and consistent with the current request and higher-priority instructions.\n" + strings.Join(
		lines,
		"\n",
	)
}

// Suggest queues a private proposal. Matching text from another agent is a no-op.
func (p *Preferences) Suggest(source, text string) (bool, error) {
	for _, item := range p.Items {
		if strings.EqualFold(item.Text, text) {
			return false, nil
		}
	}
	if len(p.Items) >= maxRules {
		return false, errors.New("review existing preferences first")
	}
	id := uuid.NewString()
	err := p.replace(append(slices.Clone(p.Items), Preference{ID: id, Source: source, Text: text}))
	return err == nil, err
}

// Review applies an explicit decision. Edits suspend delivery. A replacement approves
// a private suggestion by ID for the current rule's existing recipients only.
func (p *Preferences) Review(id, action, value string) error {
	items := slices.Clone(p.Items)
	i := slices.IndexFunc(items, func(item Preference) bool { return item.ID == id })
	if i < 0 {
		return errors.New("unknown preference, review the list again")
	}
	switch action {
	case "approve":
		targets := strings.Split(value, ",")
		if !validTargets(targets) {
			return errors.New("choose distinct project agents separated by commas")
		}
		items[i].Targets = targets
	case "replace":
		j := slices.IndexFunc(items, func(item Preference) bool { return item.ID == value })
		if len(items[i].Targets) == 0 || j < 0 || len(items[j].Targets) != 0 {
			return errors.New("choose an approved preference and a private suggestion")
		}
		items[i].Text = items[j].Text
		items[i].CorrectedBy = cmp.Or(items[j].CorrectedBy, items[j].Source)
		items = slices.Delete(items, j, j+1)
	case "edit":
		text := strings.TrimSpace(value)
		if !validPreference(text) {
			return errors.New("use one line up to 320 bytes without sensitive content")
		}
		for j, other := range items {
			if i != j && strings.EqualFold(other.Text, text) {
				return errors.New("preference already exists")
			}
		}
		items[i].Text = text
		items[i].Targets = nil
	case "remove":
		items = slices.Delete(items, i, i+1)
	default:
		return errors.New("unknown preference decision")
	}
	return p.replace(items)
}

func (p *Preferences) replace(items []Preference) error {
	if p.Revision == math.MaxInt64 {
		return errors.New("preference revision exhausted")
	}
	next := Preferences{Revision: p.Revision + 1, Items: items}
	if err := next.Check(); err != nil {
		return err
	}
	*p = next
	return nil
}
