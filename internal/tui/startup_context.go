package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

func (m *Model) previewStartup(change func(*cli.StartupLimit)) tea.Cmd {
	prefs, open, tool := m.prefs, m.open, m.agents.current.Tool
	return m.run("Measuring startup context", false, func(ctx context.Context) result {
		p, err := cli.PreviewStartup(ctx, prefs, open, tool, change)
		return result{err: err, apply: func(ui *Model) {
			if change == nil {
				ui.agents.title = agentContext
				ui.agents.startup = p
				ui.goTo(agentItems)
				return
			}
			ui.ask("Save startup settings for "+agentName(tool)+"?", p.Summary(), func() tea.Cmd {
				ui.cancelPrompt()
				return ui.run("Saving startup settings", true, func(writeCtx context.Context) result {
					return result{err: p.Apply(writeCtx), apply: func(view *Model) {
						view.agents.startup = p
						view.pos = 0
						view.status = "Saved for the next startup"
					}}
				})
			})
		}}
	})
}

func (m *Model) startupRows() []row {
	p := m.agents.startup
	limit := "Unlimited"
	if p.Limit.Bytes > 0 {
		limit = fmt.Sprintf("%d bytes", p.Limit.Bytes)
	}
	rows := []row{
		{
			label: fmt.Sprintf("%d bytes at startup", p.Bytes),
			hint:  fmt.Sprintf("%d included · %d deferred", len(p.Records)-p.Deferred, p.Deferred),
			open: func() tea.Cmd {
				m.show(agentContext, p.Summary())
				return nil
			},
		},
		{label: "Set byte limit", hint: limit, open: func() tea.Cmd {
			return m.input("Maximum bytes · 0 for unlimited", "", func(v string) tea.Cmd {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || n < 0 {
					m.status = "Enter a whole number of bytes"
					return nil
				}
				m.cancelInput()
				return m.previewStartup(func(l *cli.StartupLimit) { l.Bytes = n })
			})
		}},
		{label: "Clear limit and order", hint: "Include all eligible memories", open: func() tea.Cmd {
			return m.previewStartup(func(l *cli.StartupLimit) { *l = cli.StartupLimit{} })
		}},
	}
	titles := make(map[string]string, len(p.Records))
	for _, item := range m.agents.current.Available {
		titles[item.Note.ID] = memoryTitle(item.Note)
	}
	for i, item := range p.Records {
		section := ""
		if i == 0 {
			section = "Enter to add or remove priority"
		}
		hint := fmt.Sprintf("%d bytes", item.Bytes)
		if item.ID == p.Largest {
			hint += " · largest"
		}
		if item.Deferred {
			hint = "Deferred · " + hint
		}
		title := cmp.Or(titles[item.ID], item.ID)
		if item.Priority > 0 {
			title = fmt.Sprintf("%d. %s", item.Priority, title)
		}
		rows = append(rows, row{section: section, label: title, hint: hint, open: func() tea.Cmd {
			return m.previewStartup(func(l *cli.StartupLimit) {
				if at := slices.Index(l.First, item.ID); at >= 0 {
					l.First = slices.Delete(l.First, at, at+1)
				} else {
					l.First = append(l.First, item.ID)
				}
			})
		}})
	}
	return rows
}
