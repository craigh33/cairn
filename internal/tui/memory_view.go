package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func (m *Model) readingMemory() bool {
	return m.page == inspect && m.back == notes &&
		(m.prompt == memoryDetails || m.prompt == savedDetails || m.prompt == removedDetails)
}

// The project selected in Settings only applies to new notes. Keep the actual
// record and its scope through actions, edits and the final approval.
func (m *Model) memoryContext() bool {
	page := m.page
	switch page {
	case confirm:
		page = m.askFrom
	case inspect, entry:
		if m.back == notes {
			return m.readingMemory()
		}
		page = m.back
	}
	switch page {
	case edit:
		return m.back == notes
	case notes, memoryActions, memoryHistory, revisionOptions, expiryPage, share, guidance:
		return m.page != notes
	}
	return false
}

func (m *Model) memoryHeading() (string, string) {
	note := m.currentNote
	scope := scopeLabel(note.Scope)
	if note.Scope.Project != "" {
		scope = "Project · " + scope
	}
	d := m.delivery[note.ID]
	switch {
	case m.actionGroup:
		return scope, "Sharing varies by source"
	case strings.Contains(note.ID, "/"):
		return scope, memoryStorage(note.ID, d)
	case (m.page == edit || m.page == confirm && m.askFrom == edit) && m.syncEnabled:
		return scope, "Sync enabled · Filters apply"
	case note.ID == "" || d.Copy == cli.CopyAbsent:
		if m.prefs.Config.Driver == config.SQLite {
			return scope, "Private · only on this machine"
		}
		return scope, "Private · database only"
	}
	return scope, memoryStorage(note.ID, d)
}

func memoryStorage(id string, d cli.MemoryDelivery) string {
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		return "Module " + id[:i]
	}
	switch d.Copy {
	case cli.CopyCurrent:
		return "Private + .cairn"
	case cli.CopyDifferent:
		return "Private · .cairn differs"
	case cli.CopyUnknown:
		return "Private · .cairn unverified"
	case cli.CopyAbsent:
		return "Private"
	}
	return "Private"
}

func (m *Model) memoryPreview() string {
	rows := m.noteRows()
	if m.pos >= len(rows) {
		return ""
	}
	r := rows[m.pos]
	if r.copies > 1 {
		return "g Expand sources for sharing details"
	}
	n := m.memories[r.index]
	preview := fmt.Sprintf("Source %s · revision %d", agentName(n.Source.Tool), n.Revision)
	if m.compactNotes {
		if agents := deliveryLabel(m.delivery[n.ID], false); agents != "" {
			preview += " · " + agents
		}
	}
	return preview
}

func (m *Model) memoryRow(r row) (row, string) {
	n := m.memories[r.index]
	d := m.delivery[n.ID]
	state := memoryStorage(n.ID, d)
	meta := deliveryLabel(d, false)
	switch {
	case r.copies > 1:
		state, meta = fmt.Sprintf("%d sources", r.copies), "Check sharing by source"
	case d.Pending:
		state, meta = "Pending", "Module change pending review"
	case meta != "":
		meta += " · " + state
		if d.Expiry.Reason != "" {
			meta = d.Expiry.Reason + " · " + meta
		}
		switch {
		case len(d.Active) != 0:
			state = "Sent"
		case len(d.Ready) != 0:
			state = "Ready"
		default:
			state = "Deferred"
		}
	case d.Expiry.Reason != "":
		meta = d.Expiry.Reason
	case n.Source.Tool != claudeName:
		_, rest, _ := strings.Cut(strings.TrimSpace(n.Content), "\n")
		meta, _, _ = strings.Cut(strings.TrimSpace(rest), "\n")
	}
	if m.compactNotes {
		meta = ""
	}
	title, _, _ := strings.Cut(strings.TrimSpace(memoryTitle(n)), "\n")
	width := m.bodyWidth() - 2
	scope := clean(scopeLabel(n.Scope))
	// Reserve room for each field even when a title fills the whole row.
	right := width * 2 / 3
	state = ansi.Truncate(clean(state), max(1, right-3-min(ansi.StringWidth(scope), right/2)), "…")
	scope = ansi.Truncate(scope, right-3-ansi.StringWidth(state), "…")
	hint := scope + " · " + state
	left := width - ansi.StringWidth(hint)
	title = ansi.Truncate(clean(title), left-2, "…")
	r.label = title + strings.Repeat(" ", left-ansi.StringWidth(title)) + hint
	return r, meta
}

func (m *Model) memoryProgress() string {
	res := m.filteredMemories()
	switch {
	case m.pos < res.matches:
		return fmt.Sprintf("%d of %d", m.pos+1, res.matches)
	case m.outside.ID != "":
		const saved = "Saved outside this filter · View note"
		if m.contentWidth() < ansi.StringWidth(saved) {
			return "Saved outside this filter"
		}
		return saved
	case res.matches == 0 && m.query != "":
		return "No matches"
	case res.matches == 0 && !m.archive && m.noteProvider == "":
		return "No notes yet"
	}
	return ""
}

// Source provenance precedes the note. Keep the logical line number for
// each wrapped row, starting at one for the first line of the note itself.
type memoryReader struct {
	width, height int
	detail        string
	rows          []string
	numbers       []int
}

func (m *Model) showMemory(title, sources string) {
	m.show(title, sources+"\n"+m.currentNote.Content)
	m.readMemoryLines()
	m.offset = m.reader.openingOffset()
}

// If sources fill the first page, start at the note. Home still reaches
// every source, including grouped copies.
func (r memoryReader) openingOffset() int {
	first := slices.Index(r.numbers, 1)
	if first < r.height {
		return 0
	}
	return min(first, len(r.rows)-r.height)
}

func (m *Model) readMemoryLines() []string {
	r := &m.reader
	if r.width == m.bodyWidth() && r.detail == m.detail {
		r.height = m.bodyHeight()
		return r.rows
	}
	*r = memoryReader{width: m.bodyWidth(), height: m.bodyHeight(), detail: m.detail}
	number := 1 - strings.Count(m.detail, "\n") + strings.Count(m.currentNote.Content, "\n")
	for line := range strings.SplitSeq(strings.TrimSuffix(m.detail, "\n"), "\n") {
		line = clean(line)
		if number < 1 {
			line = ansi.Wordwrap(line, r.width, "")
		}
		for part := range strings.SplitSeq(ansi.Hardwrap(line, r.width, true), "\n") {
			r.rows = append(r.rows, part)
			r.numbers = append(r.numbers, number)
		}
		number++
	}
	return r.rows
}

func (m *Model) readerProgress(start, total int) string {
	end := min(start+m.bodyHeight(), total)
	keys := " · PgUp/PgDn"
	if m.readingMemory() {
		numbers := m.reader.numbers
		if start > 0 && numbers[start] <= 1 {
			keys = " · Home Sources"
		}
		start, end, total = max(0, numbers[start]-1), numbers[end-1], numbers[total-1]
		if end < 1 {
			return "Sources · " + countLabel(total, "note line")
		}
	}
	label := fmt.Sprintf("Lines %d–%d of %d", start+1, end, total)
	if ansi.StringWidth(label+keys) <= m.contentWidth() {
		label += keys
	}
	return label
}

func (m *Model) resizeWindow(width, height int) {
	m.width, m.height = width, height
	m.resize()
	if !m.readingMemory() || m.tooSmall() || m.reader.detail != m.detail {
		return
	}
	old := m.reader
	m.readMemoryLines()
	if m.offset == old.openingOffset() {
		m.offset = m.reader.openingOffset()
		return
	}
	// Keep both the logical line and the approximate column within a long
	// paragraph. Resizing through a too-small window keeps the last layout.
	offset := min(m.offset, len(old.numbers)-1)
	line := old.numbers[offset]
	column := (offset - slices.Index(old.numbers, line)) * old.width
	first := slices.Index(m.reader.numbers, line)
	m.offset = min(first+column/m.reader.width, m.maxOffset())
}

func (m *Model) memoryFooter() string {
	res := m.filteredMemories()
	var keys []string
	switch {
	case m.pos < res.matches:
		keys = append(keys, "Enter View")
	case m.pos < len(res.rows):
		keys = append(keys, "Enter "+res.rows[m.pos].label)
	}
	if m.query != "" {
		keys = append(keys, "c Clear filter")
	}
	if !m.archive && m.noteProvider == "" && (m.noteModule == "" || m.noteModule == cli.LocalModule) {
		keys = append(keys, "a Add")
	}
	keys = append(keys, "/ Filter", "t Layout")
	if res.notes > 0 {
		if m.expanded {
			keys = append(keys, "g Group")
		} else {
			keys = append(keys, "g Expand sources")
		}
	}
	if !m.archive && m.pos < res.notes && res.rows[m.pos].copies == 1 {
		if strings.Contains(m.memories[res.rows[m.pos].index].ID, "/") {
			keys = append(keys, "e Correct", "d Exclude", "s Copy to Local")
		} else {
			keys = append(keys, "e Edit", "d Remove", "s Share")
		}
		keys = append(keys, "v Suggest")
	}
	keys = append(keys, "i Import", escBack)
	return strings.Join(keys, "  ")
}
