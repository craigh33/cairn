package tui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	threadImportPage = "Import a discussion"
	pasteTranscript  = "Paste a numbered transcript"
)

func (m *Model) threadImportRows() []row {
	draft := &m.discussions.draft
	hint := "Visible user and agent messages"
	if len(draft.Input) > 0 {
		hint = fmt.Sprintf("%d bytes · Paste again to replace", len(draft.Input))
	}
	file := "Private JSON file"
	if draft.File != "" {
		file = filepath.Base(draft.File)
	}
	rows := []row{
		{label: "Paste transcript", hint: hint, open: func() tea.Cmd {
			m.show(pasteTranscript, "Paste the whole exchange once, in this format.\n\n"+
				"Title: Rollout\n1 user: Which reader changes first?\n2 agent: Keep both during rollout.\n| Another line.\n\n"+
				"Leave out tools, hidden messages and secrets. You can select turns and redact text next.\n\n"+
				"If your terminal cannot paste here, use cairn thread import --source codex --stream rollout.")
			return nil
		}},
		{label: "Open Cairn export", hint: file, open: func() tea.Cmd {
			return m.input("Path to a Cairn JSON export", draft.File, func(value string) tea.Cmd {
				if strings.HasPrefix(value, "~/") {
					home, err := os.UserHomeDir()
					if err != nil {
						m.status = "Enter the full path to the export"
						return nil
					}
					value = filepath.Join(home, value[2:])
				}
				if strings.TrimSpace(value) == "" {
					m.status = "Choose an export file"
					return nil
				}
				m.cancelInput()
				*draft = cli.ThreadImport{File: value}
				m.pos++
				return nil
			})
		}},
	}
	if len(draft.Input) == 0 && draft.File == "" {
		return rows
	}
	redact := strings.Join(draft.Redact, ",")
	fields := []struct {
		name, hint string
		value      *string
	}{
		{"Source agent", "e.g. claude or codex", &draft.Source},
		{"Conversation name", "Reuse a short name to add later turns", &draft.Stream},
		{"Turns", "All · or choose 1,3-5", &draft.Turns},
		{"Redact", "None · or hide 2,4:7-13", &redact},
	}
	if draft.File != "" {
		fields = fields[2:]
	}
	for _, field := range fields {
		rows = append(rows, row{label: field.name, hint: cmp.Or(*field.value, field.hint), open: func() tea.Cmd {
			return m.input(field.name+" · "+field.hint, *field.value, func(value string) tea.Cmd {
				*field.value = strings.TrimSpace(value)
				if field.value == &redact {
					draft.Redact = strings.Fields(strings.ReplaceAll(redact, ",", " "))
				}
				m.cancelInput()
				m.pos++
				return nil
			})
		}})
	}
	return append(rows, row{label: "Review and save", hint: "Private to this project", open: m.reviewThreadImport})
}

func (m *Model) pasteThread(msg tea.Msg) {
	paste, ok := msg.(tea.PasteMsg)
	if ok && m.back == threadContinue && m.prompt == pasteReply {
		m.page, m.offset, m.detail = threadContinue, 0, ""
		m.discussions.transfer.reply = ""
		if len(paste.Content) > models.MaxTurnBytes {
			m.status = "Paste an answer up to 64 KiB"
			return
		}
		text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(paste.Content)
		if err := models.ValidateTurnText(text); err != nil {
			m.status = err.Error()
			return
		}
		m.discussions.transfer.reply = text
		m.pos++
		m.status = "Review the visible answer before saving"
		return
	}
	if !ok || m.back != threadImportPage || m.prompt != pasteTranscript {
		return
	}
	text := paste.Content
	m.page, m.offset = threadImportPage, 0
	if len(text) == 0 || len(text) > models.MaxThreadBytes {
		m.discussions.draft = cli.ThreadImport{}
		m.status = "Paste a transcript up to 1 MiB"
		return
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	m.discussions.draft = cli.ThreadImport{Input: []byte(text)}
	m.pos = 2
	m.status = "Add the source and a short name"
}

func (m *Model) reviewThreadImport() tea.Cmd {
	in, open, prefs := m.discussions.draft, m.open, m.prefs
	if in.File == "" && (in.Source == "" || in.Stream == "") {
		m.status = "Enter the source agent and conversation name"
		return nil
	}
	return m.run("Reviewing private messages", false, func(ctx context.Context) result {
		review, err := in.Review(ctx, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			if review.Thread.Project != ui.discussions.project {
				ui.leaveThread()
				ui.status = threadChanged
				return
			}
			if review.Previous == review.Thread.Revision {
				ui.status = "Already saved · No changes"
				return
			}
			summary := strings.ReplaceAll(review.Summary(), "\t", "    ")
			ui.ask("Save private discussion?", summary, func() tea.Cmd {
				return ui.applyThread(
					review.Thread.ID,
					"Discussion saved",
					func(ctx context.Context, open cli.OpenStore) error {
						_, err := in.Apply(ctx, prefs, open, review.Approval)
						return err
					},
				)
			})
		}}
	})
}
