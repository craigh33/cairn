package tui

import (
	"image"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/docs/images"
	"github.com/craigh33/cairn/internal/brand"
	"github.com/craigh33/cairn/internal/config"
)

const (
	shortcuts = "Keyboard shortcuts"
	artWidth  = 22
	artHeight = 11
	artGap    = 3
	artTop    = 4
)

func (m *Model) illustrated() bool {
	switch m.page {
	case choose:
		return m.source == firstRun
	case home:
		return true
	case inspect:
		return m.prompt == shortcuts
	}
	return false
}

func (m *Model) hasRoom() bool {
	return m.illustrated() && m.width >= narrow && m.bodyHeight() >= artHeight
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
		lines[i] = ansi.Truncate(lines[i], m.bodyWidth(), "…")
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

func (m *Model) plain() bool {
	return m.prefs.Portable.Theme == config.Plain || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
}

func (m *Model) loadArtwork() {
	if m.logo == nil && !m.plain() {
		m.logo = images.Logo()
	}
}

type artwork struct {
	logo image.Image
}
