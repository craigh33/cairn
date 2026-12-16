package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	preferences     = "Project preferences"
	recipients      = "Choose receiving agents"
	replaceRule     = "Choose a rule to replace"
	antigravityName = "antigravity"
)

func (m *Model) openPreferences() tea.Cmd {
	open := m.open
	return m.run("Loading preferences", false, func(ctx context.Context) result {
		return loadPreferences(ctx, open)
	})
}

func loadPreferences(ctx context.Context, open cli.OpenStore) result {
	rules, err := cli.ProjectPreferences(ctx, open)
	if err != nil {
		return result{err: err}
	}
	found, partial, discoveryErr := rules.DiscoverPreferences(ctx, open)
	return result{apply: func(ui *Model) {
		ui.goTo(preferences)
		ui.rules = rules
		ui.foundRules = nil
		for _, group := range found {
			ui.foundRules = append(ui.foundRules, foundRule{sources: group.Sources})
		}
		switch {
		case discoveryErr != nil:
			ui.status = "Could not check project memories"
		case partial:
			ui.status = "Some notes skipped · v in Memories to suggest one"
		}
		ui.copies = cli.PortableRules{}
	}}
}

func (m *Model) preferenceRows() []row {
	rows := make([]row, 0, len(m.rules.Items))
	for i, r := range m.rules.Items {
		status := "Review"
		if len(r.Targets) > 0 {
			status = strings.Join(r.Targets, ", ")
		}
		rows = append(rows, row{label: status + " · " + r.Text, hint: r.Source, index: i})
	}
	for _, group := range m.foundRules {
		r := group.selected().Proposal()
		hint := r.Source
		if len(group.sources) > 1 {
			hint = fmt.Sprintf("%s · %d/%d", r.Source, group.index+1, len(group.sources))
		}
		rows = append(rows, row{label: "Found · " + r.Text, hint: hint, index: len(rows)})
	}
	return rows
}

func (m *Model) approvedRows() []row {
	var rows []row
	for i, rule := range m.rules.Items {
		if len(rule.Targets) > 0 {
			rows = append(rows, row{label: rule.Text, hint: strings.Join(rule.Targets, ", "), index: i})
		}
	}
	return rows
}

func preferenceSource(rule service.Preference) string {
	from := func(source string, note *service.PreferenceMemory) string {
		if note != nil {
			return fmt.Sprintf("%s · memory %s · revision %d", source, note.ID, note.Revision)
		}
		return source
	}
	source := from(rule.Source, rule.Memory)
	if rule.Portable {
		source += " · portable"
	}
	if rule.CorrectedBy != "" {
		source += " · Corrected by " + from(rule.CorrectedBy, rule.Correction)
		if rule.PortableCorrection {
			source += " · portable"
		}
	}
	return source
}

func (m *Model) reviewReplacement() tea.Cmd {
	prior := m.rules.Items[m.approvedRows()[m.pos].index]
	proposal := m.rules.Items[m.sharePos]
	targets := strings.Join(prior.Targets, ", ")
	detail := fmt.Sprintf(
		"Project · %s\nRevision · %d\nKeep recipients · %s\n\nCurrent · %s\n%s\n\nSuggested · %s\n%s",
		m.rules.Project,
		m.rules.Revision,
		targets,
		preferenceSource(prior),
		prior.Text,
		preferenceSource(proposal),
		proposal.Text,
	)
	return m.decidePreference(prior.ID, "replace", proposal.ID, "Replace approved rule?",
		detail+"\n\nOnly the new wording will be sent on startup. "+deliveryWarning(targets))
}

func deliveryWarning(target string) string {
	warning := "Hosted agents may receive the rule."
	if strings.Contains(target, codexName) {
		warning += " Codex treats it as a developer instruction."
	}
	if strings.Contains(target, antigravityName) {
		warning += " Antigravity workspace hooks can run in the CLI and App."
	}
	return warning
}

func (m *Model) decidePreference(id, action, value, title, body string) tea.Cmd {
	rules, open := m.rules, m.open
	return m.ask(title, body, func() tea.Cmd {
		return m.run("Updating preference", true, func(ctx context.Context) result {
			if err := rules.Decide(ctx, open, id, action, value); err != nil {
				return result{err: err}
			}
			return loadPreferences(ctx, open)
		})
	})
}

func (m *Model) preferenceKey(key string) tea.Cmd {
	if key == "o" {
		return m.openPortableRules("")
	}
	if group := m.foundRule(); group != nil {
		return m.foundRuleKey(group, key)
	}
	if key == keySave && m.page != recipients {
		return nil
	}
	index := m.pos
	if m.page == recipients {
		index = m.sharePos
	}
	if index >= len(m.rules.Items) {
		return nil
	}
	item := m.rules.Items[index]
	detail := fmt.Sprintf(
		"Project · %s\nFrom · %s\nRevision · %d\n\n%s",
		m.rules.Project,
		preferenceSource(item),
		m.rules.Revision,
		item.Text,
	)
	if len(item.Targets) > 0 {
		detail += "\n\nCurrently shared with " + strings.Join(item.Targets, ", ")
	}
	switch key {
	case "b":
		return m.openPortableRules(item.ID)
	case "r":
		m.chooseRecipients(item.Targets)
	case "x":
		switch {
		case len(item.Targets) > 0:
			m.status = "Choose a private suggestion first"
		case len(m.approvedRows()) == 0:
			m.status = "No approved rule to replace"
		default:
			m.sharePos, m.pos, m.page, m.status = m.pos, 0, replaceRule, ""
		}
	case keyEnter:
		actions := "r Choose agents · e Edit · d Remove\nb Export to .cairn · o Portable copies"
		if len(item.Targets) == 0 {
			actions += "\nx Replace an approved rule with this suggestion"
		}
		m.show(
			"Project preference",
			detail+"\n\n"+actions+"\n1 Claude · 2 Codex · 3 Claude and Codex · 4 Antigravity\nPress Esc before choosing an action.",
		)
	case "1", "2", "3", "4", keySave:
		target := map[string]string{"1": claudeName, "2": codexName, "3": "claude,codex", "4": antigravityName}[key]
		if key == keySave {
			target = strings.Join(m.choices, ",")
		}
		warning := "This replaces the recipient list. " + deliveryWarning(target)
		return m.decidePreference(
			item.ID,
			"approve",
			target,
			"Send to "+target+" on startup?",
			detail+"\n\n"+warning,
		)
	case "d":
		return m.decidePreference(
			item.ID,
			"remove",
			"",
			"Remove preference?",
			detail+"\n\nThis stops delivery in new sessions and hides this wording from memory suggestions.",
		)
	case "e":
		return m.input("Edit preference", item.Text, func(value string) tea.Cmd {
			m.page = preferences
			return m.decidePreference(
				item.ID,
				"edit",
				value,
				"Save for review?",
				detail+"\n\nNew wording\n"+value+"\n\nDelivery pauses until you approve again.",
			)
		})
	}
	return nil
}

func (m *Model) recipientRows() []row {
	var rows []row
	for _, name := range m.rules.Available {
		rows = append(
			rows,
			row{label: mark(slices.Contains(m.choices, name)) + switchLabel(name), hint: "Startup enabled"},
		)
	}
	return rows
}

func (m *Model) recipientKey(key string) tea.Cmd {
	switch key {
	case keySpace, " ":
		m.toggleChoice(m.rules.Available[m.pos])
	case keyEnter, keySave:
		if len(m.choices) == 0 {
			m.status = "Select at least one agent"
			return nil
		}
		return m.preferenceKey(keySave)
	}
	return nil
}

func (m *Model) chooseRecipients(targets []string) {
	if len(m.rules.Available) == 0 {
		m.status = "Enable startup in Switch agent first"
		return
	}
	m.sharePos, m.pos, m.page = m.pos, 0, recipients
	m.choices = nil
	for _, tool := range m.rules.Available {
		if slices.Contains(targets, tool) {
			m.choices = append(m.choices, tool)
		}
	}
}
