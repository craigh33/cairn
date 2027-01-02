package tui_test

import (
	"fmt"
	"image/color"
	"math"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/craigh33/cairn/internal/config"
)

func TestColours(t *testing.T) {
	dark, light := color.RGBA{24, 28, 32, 255}, color.RGBA{255, 255, 255, 255}
	for _, tc := range []struct {
		theme            string
		reported, actual color.RGBA
	}{
		{config.Auto, light, light}, {config.Auto, dark, dark},
		{"heather", light, light}, {"heather", dark, dark},
		{"ocean", light, light}, {"ocean", dark, dark},
		{config.Light, dark, light}, {config.Dark, light, dark},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.theme, tc.reported.R), func(t *testing.T) {
			s, home := fresh(t)
			t.Setenv("NO_COLOR", "")
			t.Setenv("TERM", "xterm-256color")
			fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude']\ntheme='"+tc.theme+"'\n")
			fixture(t, home, ".claude/projects/example/memory/skip.md", "password=excluded")
			s.complete(s.model.Init())
			_, query := s.model.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
			if query == nil {
				t.Fatal("no background request")
			}
			s.model.Update(tea.BackgroundColorMsg{Color: tc.reported})
			s.show("Pending · 1 skipped")
			checkContrast(t, s.model.View().Content, tc.actual)
			fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
			s.complete(s.press('r'))
			s.show("Failed · Git sync")
			checkContrast(t, s.model.View().Content, tc.actual)
		})
	}
}

func checkContrast(t *testing.T, view string, background color.RGBA) {
	t.Helper()
	// Check the actual colour pairs in the rendered rows, including reverse focus.
	rgb := regexp.MustCompile(`([34]8);2;([0-9]+;[0-9]+;[0-9]+)`)
	var focus bool
	for line := range strings.SplitSeq(view, "\n") {
		var foregrounds []color.RGBA
		bg := background
		var focused bool
		for _, match := range rgb.FindAllStringSubmatch(line, -1) {
			var c color.RGBA
			if _, err := fmt.Sscanf(match[2], "%d;%d;%d", &c.R, &c.G, &c.B); err != nil {
				t.Fatal(err)
			}
			if match[1] == "48" {
				focused = true
				bg = c
			} else {
				foregrounds = append(foregrounds, c)
			}
		}
		focus = focus || focused
		if focused && len(foregrounds) == 0 {
			t.Errorf("missing explicit foreground for focus row %q", line)
		}
		for _, fg := range foregrounds {
			a, b := luminance(fg), luminance(bg)
			if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < 4.5 {
				t.Errorf("contrast %.2f on %q", ratio, line)
			}
		}
	}
	if !focus {
		t.Fatal("expected text and focus colours")
	}
}

func luminance(c color.RGBA) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func TestColoursFallback(t *testing.T) {
	s, home := fresh(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	fixture(t, home, ".claude/projects/example/memory/skip.md", "password=excluded")
	s.complete(s.model.Init())
	s.model.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	s.model.Update(tea.BackgroundColorMsg{Color: color.White})
	view := s.model.View().Content
	if !strings.Contains(view, "\x1b[7m") || strings.Contains(view, "38;") || strings.Contains(view, "48;") {
		t.Fatalf("expected reverse focus and terminal colours on 16-colour display: %q", view)
	}
	t.Setenv("NO_COLOR", "1")
	s.model.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if strings.Contains(s.model.View().Content, "\x1b") {
		t.Fatal("NO_COLOR left colour markup")
	}
	s.show("› 1 issue")
	s.show("Pending · 1 skipped")
}

func TestColoursConfirmation(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	s.complete(s.model.Init())
	s.model.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	s.model.Update(tea.BackgroundColorMsg{Color: color.Black})
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Remember the ferry"})
	s.press('\x13')
	s.show("› Cancel")
	s.press(tea.KeyRight)
	s.show("› Apply")
}

func TestColoursLeavingPlain(t *testing.T) {
	s, home := fresh(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	const settings = ".cairn/settings.toml"
	fixture(t, home, settings, "version=1\nproviders=[]\ntheme='plain'\n")
	s.complete(s.model.Init())
	_, query := s.model.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if query == nil {
		t.Fatal("no background request while using plain theme")
	}
	s.model.Update(tea.BackgroundColorMsg{Color: color.White})
	if strings.Contains(s.model.View().Content, "\x1b") {
		t.Fatal("plain theme enabled colour")
	}
	fixture(t, home, settings, "version=1\nproviders=[]\ntheme='auto'\n")
	s.complete(s.press('r'))
	checkContrast(t, s.model.View().Content, color.RGBA{255, 255, 255, 255})
}
