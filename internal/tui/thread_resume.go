package tui

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	threadQuotes   = "quotes"
	threadContinue = "Continue with an agent"
	threadAgent    = "Choose an agent"
	threadFormat   = "Choose what to copy"
	copyThread     = "Copy to the clipboard?"
	pasteReply     = "Paste a visible answer"
)

type threadTransfer struct {
	agent, mode, question, reply string
}

func (m *Model) threadTransferRows() []row {
	d := &m.discussions.transfer
	formats := map[string]string{threadQuotes: "Exact turns", "recap": "Recap", "both": "Recap and exact turns"}
	var rows []row
	switch m.page {
	case threadAgent:
		for _, agent := range service.ProjectAgents() {
			if !slices.Contains(m.prefs.Portable.Providers, agent) {
				continue
			}
			rows = append(rows, row{label: agentName(agent), open: func() tea.Cmd {
				if d.agent != agent {
					d.reply = ""
				}
				d.agent = agent
				m.returnPage()
				m.pos++
				return nil
			}})
		}
		if len(rows) == 0 {
			rows = append(rows, row{label: "Enable a project agent in Settings first", open: func() tea.Cmd {
				m.returnPage()
				return nil
			}})
		}
		return rows
	case threadFormat:
		for _, mode := range []string{threadQuotes, "recap", "both"} {
			rows = append(rows, row{label: formats[mode], open: func() tea.Cmd {
				d.mode = mode
				m.returnPage()
				m.pos++
				return nil
			}})
		}
		return rows
	}

	question := "Add a follow-up"
	if d.question != "" {
		question = fmt.Sprintf("%d bytes · Edit", len(d.question))
	}
	answer := "Visible text only"
	if d.reply != "" {
		answer = fmt.Sprintf("%d bytes · Paste to replace", len(d.reply))
	}
	return []row{
		{label: "Agent", hint: cmp.Or(agentName(d.agent), "Choose"), open: func() tea.Cmd {
			m.goTo(threadAgent)
			return nil
		}},
		{label: "Include", hint: formats[d.mode], open: func() tea.Cmd {
			m.goTo(threadFormat)
			return nil
		}},
		{label: "Question", hint: question, open: func() tea.Cmd {
			m.area = textarea.New()
			m.area.ShowLineNumbers = false
			m.area.MaxHeight, m.area.CharLimit = 0, 0
			m.resize()
			m.area.SetValue(d.question)
			m.page, m.back, m.prompt = edit, threadContinue, "Follow-up question"
			m.submit = func(value string) tea.Cmd {
				m.cancelInput()
				d.question = value
				m.pos++
				return nil
			}
			return m.area.Focus()
		}},
		{label: "Review and copy", hint: "For a fresh session", open: m.reviewThreadCopy},
		{section: "Bring back a reply", label: "Paste answer", hint: answer, open: func() tea.Cmd {
			if d.agent == "" {
				m.status = "Choose the agent that answered first"
				return nil
			}
			m.show(
				pasteReply,
				"Paste the visible answer once. Leave out tools, hidden messages and secrets.\n\nYou can review the answer and any follow-up question before saving.",
			)
			return nil
		}},
		{label: "Review and save reply", hint: "Private to this discussion", open: m.reviewThreadReply},
		{label: "Terminal commands", hint: "Copy without clipboard support", open: m.threadCommands},
	}
}

func (m *Model) threadCommands() tea.Cmd {
	picked, current, d := m.discussions.picked, m.discussions.current, m.discussions.transfer
	if d.agent == "" {
		m.pos = 0
		m.status = "Choose an agent first"
		return nil
	}
	turns := make([]string, len(picked))
	for i, n := range picked {
		turns[i] = strconv.Itoa(n)
	}
	agent, anchor := d.agent, turns[len(turns)-1]
	m.show("Terminal commands", "Run in this checkout with a connected agent.\n\n"+
		"Preview selected turns and paste your question on stdin\n"+
		"cairn thread resume "+current.ID+" --to "+agent+" --anchor "+anchor+" --turns "+strings.Join(turns, ",")+" --mode "+d.mode+"\n\n"+
		"Review the copy, then paste the approved text into a fresh session.\n\n"+
		"Paste the visible answer on stdin with a unique retry name\n"+
		"cairn thread reply "+current.ID+" --from "+agent+" --anchor "+anchor+" --retry reply-1\n\n"+
		"Use --pair with question and answer as JSON to save both messages.\nNothing is sent or saved from this screen.")
	return nil
}

func (m *Model) reviewThreadCopy() tea.Cmd {
	current, picked, d, open := m.discussions.current, m.discussions.picked, m.discussions.transfer, m.open
	if d.agent == "" || strings.TrimSpace(d.question) == "" {
		m.status = "Choose an agent and enter your follow-up question"
		return nil
	}
	options := cli.ThreadResumeOptions{
		ID:       current.ID,
		To:       d.agent,
		Anchor:   picked[len(picked)-1],
		Turns:    picked,
		Mode:     d.mode,
		Question: d.question,
	}
	return m.run("Preparing selected turns", false, func(ctx context.Context) result {
		plan, err := cli.PrepareThreadResume(ctx, open, options)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			if plan.Project != current.Project || plan.Revision != current.Revision {
				ui.status = "Discussion changed · Reopen before copying"
				return
			}
			summary := fmt.Sprintf(
				"Fresh %s session · %d bytes · about %d tokens\nClipboard history may keep this text. Nothing is sent automatically.\n\n%s",
				agentName(plan.To),
				plan.Bytes,
				plan.Tokens,
				strings.ReplaceAll(plan.Payload, "\t", "    "),
			)
			ui.ask(copyThread, summary, func() tea.Cmd {
				ui.cancelPrompt()
				return ui.run("Rechecking access before copying", false, func(ctx context.Context) result {
					var text strings.Builder
					if e := plan.Apply(ctx, open, &text); e != nil {
						return result{err: e}
					}
					return result{next: tea.SetClipboard(text.String()), apply: func(done *Model) {
						done.pos++
						done.status = "Check clipboard · Paste in a fresh " + agentName(plan.To) + " session"
					}}
				})
			})
		}}
	})
}

func (m *Model) reviewThreadReply() tea.Cmd {
	current, picked, d, open := m.discussions.current, m.discussions.picked, m.discussions.transfer, m.open
	if d.agent == "" || d.reply == "" {
		m.status = "Choose an agent and paste its visible answer first"
		return nil
	}
	anchor := picked[len(picked)-1]
	// Reopening the same exchange after an interrupted save must not append a second reply.
	retry := sha256.Sum256(
		[]byte(strings.Join([]string{current.ID, current.Turns[anchor-1].ID, d.agent, d.question, d.reply}, "\x00")),
	)
	options := cli.ThreadReplyOptions{
		ID:       current.ID,
		From:     d.agent,
		Anchor:   anchor,
		Retry:    fmt.Sprintf("reply-%x", retry[:16]),
		Question: d.question,
		Text:     d.reply,
	}
	return m.run("Checking visible reply", false, func(ctx context.Context) result {
		plan, err := cli.PrepareThreadReply(ctx, open, options)
		return result{err: err, apply: func(ui *Model) {
			if plan.Added == 0 {
				ui.status = "Reply already saved"
				return
			}
			if plan.Project != current.Project || plan.AnchorID != current.Turns[anchor-1].ID {
				ui.status = "Discussion changed · Reopen before saving"
				return
			}
			body := fmt.Sprintf("Reply to #%d · %s\n\n", anchor, agentName(d.agent))
			if d.question != "" {
				body += "User\n" + d.question + "\n\n"
			}
			body += agentName(d.agent) + "\n" + d.reply
			ui.ask("Save reply in this discussion?", strings.ReplaceAll(body, "\t", "    "), func() tea.Cmd {
				return ui.applyThread(current.ID, "Reply saved", plan.Apply)
			})
		}}
	})
}
