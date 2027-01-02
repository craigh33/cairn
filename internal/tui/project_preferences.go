package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	preferences        = "Project preferences"
	recipients         = "Choose receiving agents"
	replaceRule        = "Choose a rule to replace"
	confirmReplacement = "Replace approved rule?"
	antigravityName    = "antigravity"
)

// Some screens return directly to Overview. Check the grant on return and after a refresh, never in View.
func (m *Model) checkPending(previous string, msg tea.Msg) {
	_, completed := msg.(finished)
	if m.page == home && (previous != home || completed) && !m.pending.Current(m.prefs) {
		m.pending = cli.PendingPreferences{}
	}
}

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
		ui.pending = rules.Pending()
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
		status := reviewLabel
		if len(r.Targets) > 0 {
			status = recipientLabels(m.rules.Setup, r.Targets)
		}
		rows = append(rows, row{label: status + " · " + r.Text, hint: agentName(r.Source), index: i})
	}
	for _, group := range m.foundRules {
		r := group.selected().Proposal()
		hint := agentName(r.Source)
		if len(group.sources) > 1 {
			hint = fmt.Sprintf("%s · %d/%d", agentName(r.Source), group.index+1, len(group.sources))
		}
		rows = append(rows, row{label: "Found · " + r.Text, hint: hint, index: len(rows)})
	}
	return rows
}

// Pair a saved suggestion with an approved rule, whichever the user chose first.
func (m *Model) replacementRows(start int) []row {
	fromRule := len(m.rules.Items[start].Targets) > 0
	var rows []row
	for i, rule := range m.rules.Items {
		if (len(rule.Targets) > 0) == fromRule {
			continue
		}
		hint := agentName(rule.Source)
		if !fromRule {
			hint = recipientLabels(m.rules.Setup, rule.Targets)
		}
		rows = append(rows, row{label: rule.Text, hint: hint, index: i})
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
	source := from(agentName(rule.Source), rule.Memory)
	if rule.Portable {
		source += " · portable"
	}
	if rule.CorrectedBy != "" {
		source += " · Corrected by " + from(agentName(rule.CorrectedBy), rule.Correction)
		if rule.PortableCorrection {
			source += " · portable"
		}
	}
	return source
}

func (m *Model) reviewReplacement() tea.Cmd {
	prior := m.rules.Items[m.replacementRows(m.sharePos)[m.pos].index]
	proposal := m.rules.Items[m.sharePos]
	if len(prior.Targets) == 0 {
		prior, proposal = proposal, prior
	}
	targets := recipientLabels(m.rules.Setup, prior.Targets)
	detail := fmt.Sprintf(
		"Keep recipients · %s\nSuggested · %s\n%s\n\nCurrent · %s\n%s\n\nProject · %s\nRevision · %d",
		targets,
		preferenceSource(proposal),
		proposal.Text,
		preferenceSource(prior),
		prior.Text,
		m.rules.Project,
		m.rules.Revision,
	)
	return m.decidePreference(prior.ID, "replace", proposal.ID, confirmReplacement,
		detail+"\n\n"+cli.DeliveryWarning(strings.Join(prior.Targets, ",")))
}

// A write can succeed even if reloading the list fails. Only a fresh review can restore the count.
func (m *Model) updatePreferences(label string, job task) tea.Cmd {
	m.pending = cli.PendingPreferences{}
	return m.run(label, true, job)
}

func (m *Model) decidePreference(id, action, value, title, body string) tea.Cmd {
	rules, open := m.rules, m.open
	return m.ask(title, body, func() tea.Cmd {
		return m.updatePreferences("Updating preference", func(ctx context.Context) result {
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
		detail += "\n\nApproved recipients · " + recipientLabels(m.rules.Setup, item.Targets)
	}
	switch key {
	case "b":
		return m.openPortableRules(item.ID)
	case "r":
		m.chooseRecipients(recipients, item.Targets)
	case "x":
		if len(m.replacementRows(index)) == 0 {
			m.status = "No approved rule to replace"
			if len(item.Targets) > 0 {
				m.status = "No saved suggestion to use"
			}
			return nil
		}
		m.sharePos, m.pos, m.page, m.status = index, 0, replaceRule, ""
	case keyEnter:
		actions := "r Choose agents · e Edit · d Remove\nb Export to .cairn · o Portable copies"
		if len(item.Targets) == 0 {
			actions += "\nx Replace an approved rule with this suggestion"
		} else {
			actions += "\nx Replace this rule with a saved suggestion"
		}
		m.show(
			"Project preference",
			detail+"\n\n"+actions+"\n1 Claude Code · 2 Codex · 3 Claude Code and Codex · 4 Antigravity\nPress Esc before choosing an action.",
		)
	case "1", "2", "3", "4", keySave:
		target := map[string]string{"1": claudeName, "2": codexName, "3": "claude,codex", "4": antigravityName}[key]
		if key == keySave {
			target = strings.Join(m.choices, ",")
		}
		return m.approveRecipients(item.ID, target, detail)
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
