package tui_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestReviewSources(t *testing.T) {
	s, home := fresh(t)
	ref := strings.Repeat("a", 40)
	raw := `{"version":2,"entries":[],"plugins":[{"id":"team","repo":"acme/team","ref":"` + ref + `","modules":[{"id":"rules","enabled":true,"providers":["codex"]},{"id":"other","enabled":false}]}]}`
	fixture(t, home, "team/.cairn/cairn.json", raw)
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.press(tea.KeyUp)
	s.show("› Review sources")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: filepath.Join(home, "team")})
	s.complete(s.press(tea.KeyEnter))
	s.show("No hosts contacted")
	s.show("team/rules")
	s.show("Disabled")
	s.press(tea.KeyEnter)
	s.show("Fetch this source for review?")
	s.show("github.com")
	s.show(ref)
	s.show("Intended agents  codex")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Disabled in the checkout")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	if data, err := os.ReadFile(
		filepath.Join(home, ".cairn/cairn.json"),
	); err == nil &&
		strings.Contains(string(data), "acme/team") {
		t.Fatal("review subscribed automatically")
	}
}

func TestModules(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.show("› Add source")
	s.press(tea.KeyEnter)
	s.show("Git repository or local folder")
	s.model.Update(tea.PasteMsg{Content: "~/team"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Choose modules")
	s.press(' ')
	s.show("Private · skills off")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Module recipients · onboarding")
	s.press(' ')
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Claude Code · skills off")
	s.press(tea.KeyDown)
	s.press(' ')
	s.press('t')
	s.show("[ ] Claude Code")
	s.press(tea.KeyDown)
	s.press(' ')
	for range len(config.Providers()) - 1 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.press('s')
	s.show("Codex · skills on")
	s.press('t')
	s.press(' ')
	s.press(tea.KeyEsc)
	s.press('t')
	s.show("[ ] Claude Code")
	s.show("[✓] Codex")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("Review each memory revision")
	s.press(' ')
	s.show("[✓] Review each memory revision")
	s.press('f')
	s.complete(s.press(tea.KeyEnter))
	s.show("[✓] onboarding")
	s.show("Claude Code · skills off")
	s.show("[✓] go-standards")
	s.show("Codex · skills on")
	s.show("[ ] review-skills")
	s.show("[✓] Review each memory revision")
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.show("› Review selection")
	s.complete(s.press(tea.KeyEnter))
	s.show("Connect these modules?")
	s.show("Review each")
	s.press(tea.KeyEsc)
	s.show("[✓] go-standards")
	s.show("Claude Code · skills off")
	s.show("Codex · skills on")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Modules updated")
	raw, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest models.Manifest
	if err = json.Unmarshal(raw, &manifest); err != nil || len(manifest.Plugins) != 1 {
		t.Fatal("expected one repository", err)
	}
	choices := manifest.Plugins[0].Modules
	if len(choices) != 2 ||
		choices[0].ID != "onboarding" || !slices.Equal(choices[0].Providers, []string{"claude"}) || choices[0].Skills ||
		choices[1].ID != "go-standards" || !slices.Equal(choices[1].Providers, []string{"codex"}) || !choices[1].Skills {
		t.Fatalf("unexpected module selections: %+v", choices)
	}
}

func TestReadSource(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	if err = os.CopyFS(filepath.Join(home, "team"), os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	const manifest = `{"version":2,"entries":[],"plugins":[{"id":"team","repo":"local:team","modules":[
		{"id":"go-standards","enabled":true,"providers":["codex"],"skills":true}]}]}`
	fixture(t, home, ".cairn/cairn.json", manifest)
	s.model.Update(tea.PasteMsg{Content: "~/team"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex · skills on")
	s.press(tea.KeyDown)
	s.press(' ')
	fixture(t, home, ".cairn/cairn.json", strings.Replace(manifest, `,"providers":["codex"],"skills":true`, "", 1))
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.complete(s.press(tea.KeyEnter))
	s.show("module permissions changed")
	s.press('f')
	s.complete(s.press(tea.KeyEnter))
	s.show("[✓] go-standards")
	s.show("Private · skills off")
}

func TestLocalModule(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Initial local note")
	s.complete(s.model.Init())
	s.press('u')
	s.show("1 memory · 0 in .cairn")
	s.complete(s.press('l'))
	s.show("Sync to .cairn only?")
	s.press(tea.KeyEsc)
	s.show("0 in .cairn")
	s.complete(s.press('l'))
	s.complete(s.press('y'))
	s.show("No connected agents")
	fixture(t, home, ".claude/projects/garden/memory/next.md", "New note")
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	s.show("2 memories · 2 in .cairn")
	s.complete(s.press(tea.KeyEnter))
	s.show("Memories · Local")
	s.show("New note")
	s.show("Initial local note")
	s.press(tea.KeyEsc)
	s.show("› Memories")
	s.press(tea.KeyEsc)
	s.show("› Local")
}

func TestReviewSource(t *testing.T) {
	src, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	if err = os.CopyFS(filepath.Join(home, "catalogue"), os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, ".cairn/cairn.json", `{"version":2,"entries":[],"plugins":[{
		"id":"team","repo":"local:team","modules":[
		{"id":"onboarding","enabled":true,"providers":["codex"],"entries":["decision"]},
		{"id":"go-standards","enabled":false}]}]}`)
	s.complete(s.model.Init())
	s.show("Enter to review")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(' ')
	s.show("[✓] Review each memory revision")
	s.press(tea.KeyDown)
	s.show("› Review source")
	s.complete(s.press(tea.KeyEnter))
	s.show("Repository  local:team")
	s.show("Entries  decision")
	s.show("Intended agents  codex")
	s.press(tea.KeyEsc)
	s.show("› Review source")
	for _, action := range []rune{tea.KeyEsc, 'y'} {
		s.complete(s.press(tea.KeyEnter))
		s.press('y')
		s.show("Local source folder for team/onboarding")
		s.model.Update(tea.PasteMsg{Content: "~/catalogue"})
		s.complete(s.press(tea.KeyEnter))
		s.show("Connect these modules?")
		s.show("team/onboarding")
		s.show("Review each")
		s.show("Awaiting local sync approval")
		if action == tea.KeyEsc {
			s.press(action)
			s.show("› Review source")
		} else {
			s.complete(s.press(action))
		}
	}
	s.show("Modules updated")
	s.show("disabled")
}
