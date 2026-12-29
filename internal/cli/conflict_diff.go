package cli

import (
	"cmp"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff/lcs"

	"github.com/craigh33/cairn/pkg/models"
)

// Scope identifies the private note or, after a deletion, its source.
func (m MemoryConflict) Scope() models.Scope {
	if local := m.comparison.Local; local.ID != "" {
		return local.Scope
	}
	return m.comparison.Incoming.Scope
}

func reviewScope(scope models.Scope) string {
	return reviewText(path.Join(scope.Prefix(), scope.Directory))
}

// Diff shows only changed lines, aligned by their location in the last
// agreed text. Fall back to full details if a version is missing or unsafe.
func (m MemoryConflict) Diff() string {
	c := m.comparison
	if c.Blocked || c.History.Base.ID == "" || c.Local.ID == "" || c.Incoming.ID == "" ||
		!reflect.DeepEqual(c.Local.Expiry, c.Incoming.Expiry) {
		return m.Details()
	}
	base := strings.Split(c.History.Base.Content, "\n")
	mine := compareLines(base, c.Local.Content)
	incoming := compareLines(base, c.Incoming.Content)
	edits := slices.Concat(mine.edits, incoming.edits)
	if len(edits) == 0 {
		return "No text changes\n" + m.Details()
	}
	slices.SortFunc(edits, func(a, b lcs.Diff) int { return cmp.Compare(a.Start, b.Start) })
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n", m.Source, reviewScope(c.Local.Scope))
	for len(edits) > 0 {
		// Join touching changes, including insertions at either boundary.
		start, end := edits[0].Start, edits[0].End
		for len(edits) > 0 && edits[0].Start <= end {
			end = max(end, edits[0].End)
			edits = edits[1:]
		}
		switch end - start {
		case 0:
			fmt.Fprintf(&b, "\nInsert at line %d\n", start+1)
		case 1:
			fmt.Fprintf(&b, "\nLine %d\n", start+1)
		default:
			fmt.Fprintf(&b, "\nLines %d–%d\n", start+1, end)
		}
		writeLines(&b, "Base", base[start:end])
		writeLines(&b, "Mine", mine.window(start, end))
		writeLines(&b, "Incoming", incoming.window(start, end))
	}
	return b.String()
}

type lineChanges struct {
	lines  []string
	edits  []lcs.Diff
	offset int
}

func compareLines(base []string, body string) lineChanges {
	lines := strings.Split(body, "\n")
	return lineChanges{lines: lines, edits: lcs.DiffLines(base, lines)}
}

// window maps a range of base lines onto this version. Each edit gives
// the absolute line numbers on both sides, including any earlier shifts.
func (c *lineChanges) window(start, end int) []string {
	first := start + c.offset
	for len(c.edits) > 0 && c.edits[0].Start <= end {
		edit := c.edits[0]
		c.offset = edit.ReplEnd - edit.End
		c.edits = c.edits[1:]
	}
	return c.lines[first : end+c.offset]
}

func writeLines(b *strings.Builder, label string, lines []string) {
	if len(lines) == 0 {
		fmt.Fprintf(b, "%-8s · absent\n", label)
	}
	for _, line := range lines {
		fmt.Fprintf(b, "%-8s │ %s\n", label, reviewText(line))
		label = ""
	}
}
