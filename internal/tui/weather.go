package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	weatherDelay = 200 * time.Millisecond
	mistInterval = 360 * time.Millisecond
)

type hillWeather struct {
	action             string
	frame              int
	visible, finishing bool
}

type weatherFrame struct{ generation int }

func weatherTick(id int, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg { return weatherFrame{generation: id} })
}

// Keep a late tick from reviving a finished task or advancing the next one.
func (m *Model) advanceWeather(tick weatherFrame) tea.Cmd {
	if m.cancel == nil || m.generation != tick.generation {
		return nil
	}
	if m.weather.visible {
		m.weather.frame++
	}
	m.weather.visible = true
	if m.plain() {
		return nil
	}
	return weatherTick(tick.generation, mistInterval)
}

// Mist drifts past the summits without changing the width of the scene.
func (h hillWeather) mist() string {
	frames := [...]string{
		"≈≈  /\\  /\\   ",
		" ≈≈ /\\  /\\   ",
		"  ≈≈/\\  /\\   ",
		"   ≈/\\≈ /\\   ",
		"    /\\≈≈/\\   ",
		"    /\\ ≈/\\≈  ",
		"    /\\  /\\≈≈ ",
		"    /\\  /\\ ≈≈",
		"≈   /\\  /\\  ≈",
	}
	return frames[h.frame%len(frames)]
}

func (m *Model) weatherLines(p palette) (string, string) {
	action := m.weather.action + "…"
	footer := "Esc Cancel"
	if m.writing {
		footer = "Please wait"
	}
	if m.weather.finishing {
		footer = "Finishing the write…"
	}
	if m.width < narrow {
		return p.accent.Render("/\\ ") + action, footer
	}
	if m.writing && !m.weather.finishing {
		footer = "Waiting on the hill"
	} else {
		footer += "    ·    Waiting on the hill"
	}
	return p.accent.Render(m.weather.mist()) + "  " + action, footer
}
