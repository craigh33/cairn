package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/docs/images"
	"github.com/craigh33/cairn/internal/brand"
)

const (
	shortcuts = "Keyboard shortcuts"
	artWidth  = 16
	artHeight = 8
	artGap    = 2
	menuWidth = 58
	artTop    = 4
)

func (m *Model) illustrated() bool {
	switch m.page {
	case welcome, home:
		return true
	}
	return false
}

func (m *Model) hasRoom() bool {
	if !m.illustrated() || m.bodyHeight() < artHeight || m.contentWidth() < menuWidth+artGap+artWidth {
		return false
	}
	if m.page == home {
		// Module names are the only unbounded menu labels. Computing the
		// complete rows here would ask for the body width again.
		for _, item := range m.modules.items {
			_, label, _ := strings.Cut(item.Key, "/")
			// Keep the focus marker, the label and room for a separated hint.
			if ansi.StringWidth(label)+5 > m.contentWidth()-artWidth-artGap {
				return false
			}
		}
	}
	return true
}

func (m *Model) bodyWidth() int {
	if m.hasRoom() {
		return m.contentWidth() - artWidth - artGap
	}
	return m.contentWidth()
}

// Reserve the same space for the illustration and its text alternative.
// Navigation, wrapping and the footer stay put during terminal detection.
func (m *Model) decorate(screen *tea.View, lines []string, p palette) {
	if !m.hasRoom() {
		return
	}
	const left = horizontalPadding / 2
	col := m.contentWidth() - artWidth
	for i := artTop; i < len(lines); i++ {
		lines[i] = ansi.Truncate(lines[i], col-artGap, "…")
	}
	if !m.plain() && m.logo != nil {
		screen.Images = []tea.Image{{Image: m.logo, X: left + col, Y: artTop, Width: artWidth, Height: artHeight}}
		return
	}
	for i, row := range strings.Split(brand.Stones, "\n") {
		line := &lines[artTop+i]
		*line += strings.Repeat(" ", max(0, col-ansi.StringWidth(*line))) + p.accent.Render(row)
	}
}

func (m *Model) loadArtwork() {
	if m.logo == nil && !m.plain() {
		m.logo = images.Logo()
	}
}
