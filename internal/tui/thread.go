package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	threadsPage    = "Discussions"
	threadMessages = "Messages"
	threadActions  = "Discussion actions"
	turnDetails    = "Message"
	threadChanged  = "Project changed · Reopen Discussions"
)

type threadState struct {
	project  string
	draft    cli.ThreadImport
	transfer threadTransfer
	list     []models.ThreadSummary
	current  models.Thread
	parents  map[string]int
	picked   []int
	offset   int
}

func (m *Model) openThreads(query string) tea.Cmd {
	open := m.open
	return m.run("Searching private discussions", false, func(ctx context.Context) result {
		project, items, err := cli.ProjectThreads(ctx, open, query)
		return result{err: err, apply: func(ui *Model) {
			if ui.discussions.project != "" && ui.discussions.project != project {
				ui.leaveThread()
				ui.status = threadChanged
				return
			}
			ui.goTo(threadsPage)
			ui.query = query
			ui.discussions = threadState{project: project, list: items}
		}}
	})
}

func (m *Model) openThread(id string) tea.Cmd {
	open, query := m.open, strings.ToLower(m.query)
	return m.run("Reading discussion", false, func(ctx context.Context) result {
		current, err := cli.ReadThread(ctx, open, id)
		return result{err: err, apply: func(ui *Model) {
			if ui.discussions.project != current.Project {
				ui.leaveThread()
				ui.status = threadChanged
				return
			}
			ui.goTo(threadMessages)
			ui.discussions.current = current
			ui.discussions.parents = map[string]int{}
			for i, turn := range current.Turns {
				ui.discussions.parents[turn.ID] = turn.Position
				if query != "" && !turn.Redacted && strings.Contains(strings.ToLower(turn.Text), query) {
					ui.pos = i
					query = ""
				}
			}
		}}
	})
}

func (m *Model) threadRows() []row {
	switch m.page {
	case threadContinue, threadAgent, threadFormat:
		return m.threadTransferRows()
	case threadImportPage:
		return m.threadImportRows()
	case threadMessages:
		return m.turnRows()
	case threadActions:
		return m.threadActionRows()
	}
	var rows []row
	for _, item := range m.discussions.list {
		rows = append(rows, row{
			label: item.Title,
			hint:  fmt.Sprintf("%s · revision %d", countLabel(item.Count, "turn"), item.Revision),
			open:  func() tea.Cmd { return m.openThread(item.ID) },
		})
	}
	return append(rows, row{label: threadImportPage, hint: "Paste or open a Cairn export", open: func() tea.Cmd {
		m.goTo(threadImportPage)
		return nil
	}})
}

func (m *Model) turnRows() []row {
	var rows []row
	for i, t := range m.discussions.current.Turns {
		if m.query != "" && (t.Redacted || !m.matches(t.Text)) {
			continue
		}
		label := fmt.Sprintf("%s#%d %s · %s", mark(m.selected[t.ID]), t.Position, t.Speaker, agentName(t.Origin))
		if parent := m.discussions.parents[t.ParentID]; parent > 0 {
			label += fmt.Sprintf(" ↳ #%d", parent)
		}
		if t.Open {
			label += " · Open"
		}
		preview, _, _ := strings.Cut(strings.TrimSpace(t.Text), "\n")
		if m.width >= narrow {
			label, preview = label+"   "+preview, ""
		}
		rows = append(rows, row{label: label, hint: preview, index: i, open: func() tea.Cmd {
			if len(m.selected) > 0 {
				m.openThreadActions(-1)
			} else {
				m.showTurn(t)
			}
			return nil
		}})
	}
	return rows
}

func (m *Model) showTurn(t models.Turn) {
	source := fmt.Sprintf("#%d · %s via %s", t.Position, t.Speaker, agentName(t.Origin))
	if t.Open {
		source += " · Open question"
	}
	if parent := m.discussions.parents[t.ParentID]; parent > 0 {
		source += fmt.Sprintf("\nReply to #%d", parent)
	}
	if t.SourceID != "" || t.SourcePosition > 0 {
		source += "\nSource"
		if t.SourceID != "" {
			source += " · " + t.SourceID
		}
		if t.SourcePosition > 0 {
			source += fmt.Sprintf(" · turn %d", t.SourcePosition)
		}
	}
	if t.At != nil {
		source += "\n" + t.At.Format(time.RFC3339Nano)
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(t.Text)
	m.show(turnDetails, source+"\n\n"+text)
}

func (m *Model) threadKey(key string) tea.Cmd {
	if key == "/" {
		prompt := "Search discussions"
		if m.page == threadMessages {
			prompt = "Search this discussion"
		}
		return m.input(prompt, m.query, func(value string) tea.Cmd {
			m.cancelInput()
			query := strings.TrimSpace(value)
			if m.page == threadsPage {
				return m.openThreads(query)
			}
			m.query, m.pos = query, 0
			clear(m.selected)
			return nil
		})
	}
	if m.page != threadMessages || key != " " && key != keySpace {
		return nil
	}
	rows := m.turnRows()
	if m.pos >= len(rows) {
		return nil
	}
	id := m.discussions.current.Turns[rows[m.pos].index].ID
	if m.selected[id] {
		delete(m.selected, id)
	} else {
		m.selected[id] = true
	}
	return nil
}

func (m *Model) threadStatus() string {
	switch {
	case m.page == threadImportPage:
		return "Private draft · ? Help · Esc Discard"
	case m.page == threadActions || m.page == threadContinue:
		return fmt.Sprintf("Turns %v · revision %d", m.discussions.picked, m.discussions.current.Revision)
	case len(m.selected) > 0:
		return fmt.Sprintf("%d selected · Enter for actions", len(m.selected))
	case m.page == threadsPage && len(m.discussions.list) == 0:
		if m.query != "" {
			return "No matches · / Change search"
		}
		return "No discussions in this project"
	case m.query != "":
		return "Search · " + m.query
	case m.page == threadMessages:
		return "Open a message for actions"
	}
	return "Private · This project only"
}

func (m *Model) openThreadActions(offset int) {
	m.discussions.offset = offset
	m.discussions.picked = nil
	if len(m.selected) == 0 {
		m.discussions.picked = []int{m.turnRows()[m.pos].index + 1}
	} else {
		for _, t := range m.discussions.current.Turns {
			if m.selected[t.ID] {
				m.discussions.picked = append(m.discussions.picked, t.Position)
			}
		}
	}
	m.goTo(threadActions)
}

func (m *Model) threadActionRows() []row {
	picked, current := m.discussions.picked, m.discussions.current
	first := current.Turns[picked[0]-1]
	visible, allOpen, allResolved := true, true, true
	for _, n := range picked {
		turn := current.Turns[n-1]
		visible = visible && !turn.Redacted
		allOpen = allOpen && turn.Open
		allResolved = allResolved && !turn.Open
	}
	var rows []row
	if visible && allResolved {
		rows = append(
			rows,
			row{label: "Mark as open question", open: func() tea.Cmd { return m.reviewThread("open", "", picked) }},
		)
		if len(picked) == 1 {
			rows = append(
				rows,
				row{
					label: "Review decision as memory",
					open:  func() tea.Cmd { return m.reviewThread("promote", "", picked) },
				},
			)
		}
	}
	if visible && allOpen {
		rows = append(
			rows,
			row{label: "Resolve question", open: func() tea.Cmd { return m.reviewThread("resolve", "", picked) }},
		)
	}
	rows = append(rows, row{label: "Export selected turns", open: func() tea.Cmd { return m.exportThread(picked) }})
	if visible {
		rows = append(
			rows,
			row{label: "Redact selected turns", open: func() tea.Cmd { return m.reviewThread("redact", "", picked) }},
		)
	}
	if parent := m.discussions.parents[first.ParentID]; len(picked) == 1 && parent > 0 {
		rows = append(rows, row{label: fmt.Sprintf("Read parent #%d", parent), open: func() tea.Cmd {
			m.returnPage()
			m.pos, m.query = parent-1, ""
			clear(m.selected)
			m.showTurn(current.Turns[m.pos])
			return nil
		}})
	}
	if visible {
		rows = append(
			rows,
			row{label: threadContinue, hint: "Copy selected turns or save a reply", open: func() tea.Cmd {
				m.discussions.transfer = threadTransfer{mode: threadQuotes}
				m.goTo(threadContinue)
				return nil
			}},
		)
	}
	return append(rows,
		row{section: "Whole discussion", label: "Rename discussion", open: func() tea.Cmd {
			return m.input("New title", current.Title, func(value string) tea.Cmd {
				m.cancelInput()
				return m.reviewThread("rename", strings.TrimSpace(value), nil)
			})
		}},
		row{label: "Export whole discussion", open: func() tea.Cmd { return m.exportThread(nil) }},
		row{label: "Delete whole discussion", open: func() tea.Cmd { return m.reviewThread("delete", "", nil) }},
	)
}

func (m *Model) exportThread(turns []int) tea.Cmd {
	return m.input("New private .json file outside the checkout and library", "", func(path string) tea.Cmd {
		m.cancelInput()
		return m.reviewThread("export", path, turns)
	})
}

func (m *Model) reviewThread(action, value string, turns []int) tea.Cmd {
	current, open := m.discussions.current, m.open
	request := cli.ThreadAction{
		Project:  current.Project,
		ID:       current.ID,
		Revision: current.Revision,
		Action:   action,
		Value:    value,
		Turns:    turns,
	}
	message := map[string]struct{ prompt, success string }{
		"export":  {"Save a private export?", "Private export saved"},
		"delete":  {"Delete the whole discussion?", "Discussion deleted"},
		"promote": {"Save as a project memory?", "Project memory saved"},
		"rename":  {"Rename discussion?", "Discussion renamed"},
		"open":    {"Mark as open?", "Question opened"},
		"resolve": {"Mark as resolved?", "Question resolved"},
		"redact":  {"Redact selected turns?", "Turns redacted"},
	}[action]
	return m.run("Reviewing discussion", false, func(ctx context.Context) result {
		plan, err := request.Review(ctx, open)
		return result{err: err, apply: func(ui *Model) {
			summary := strings.ReplaceAll(plan.Summary(), "\t", "    ")
			ui.ask(
				message.prompt,
				summary,
				func() tea.Cmd { return ui.applyThread(current.ID, message.success, plan.Apply) },
			)
		}}
	})
}

func (m *Model) applyThread(id, success string, apply func(context.Context, cli.OpenStore) error) tea.Cmd {
	m.cancelPrompt()
	draft := m.page == threadContinue || m.page == threadImportPage
	if !draft {
		m.returnPage()
		m.returnPage()
	}
	open, query, expected := m.open, m.query, m.discussions.project
	return m.run("Applying discussion change", true, func(ctx context.Context) result {
		err := apply(ctx, open)
		project, items, readErr := cli.ProjectThreads(ctx, open, query)
		if err != nil && draft && readErr == nil && expected == project {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			switch ui.page {
			case threadContinue:
				ui.returnPage()
				ui.returnPage()
				fallthrough
			case threadImportPage:
				ui.returnPage()
				ui.query = query
			}
			ui.discussions = threadState{project: expected, list: items}
			if readErr == nil && expected != project {
				ui.leaveThread()
				ui.status = threadChanged
				return
			}
			ui.status = success
			ui.pos = max(0, slices.IndexFunc(items, func(item models.ThreadSummary) bool { return item.ID == id }))
			if err != nil {
				ui.status = err.Error()
			}
			if readErr != nil {
				ui.status += " · Reopen Discussions to refresh"
			}
		}}
	})
}

func (m *Model) leaveThread() {
	switch m.page {
	case threadContinue:
		m.discussions.transfer = threadTransfer{}
	case threadAgent, threadFormat:
	case threadActions:
		m.returnPage()
		if m.discussions.offset >= 0 {
			m.showTurn(m.discussions.current.Turns[m.discussions.picked[0]-1])
			m.offset = m.discussions.offset
		}
		return
	case threadMessages, threadImportPage:
		m.discussions = threadState{project: m.discussions.project, list: m.discussions.list}
	default:
		m.discussions = threadState{}
	}
	m.returnPage()
}
