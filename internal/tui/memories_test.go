package tui_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRetireNote(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Discontinued guidance"})
	s.press('\x13')
	s.complete(s.press('y'))
	for _, approve := range []bool{false, true} {
		s.show("Discontinued guidance")
		s.complete(s.press(tea.KeyEnter))
		s.press(tea.KeyEnter)
		s.show("Remove on this machine")
		s.press(tea.KeyPgDown)
		s.show("› Retire from my library")
		s.complete(s.press(tea.KeyEnter))
		s.show("Retire from my library?")
		s.show("Offline machines")
		if approve {
			s.complete(s.press('y'))
		} else {
			s.press(tea.KeyEsc)
		}
	}
	s.show("Memory retired")
	if strings.Contains(s.model.View().Content, "Discontinued guidance") {
		t.Fatal("retired note still visible")
	}
}

func TestMemoryRows(t *testing.T) {
	s, home := fresh(t)
	const dir = ".claude/projects/alpha/memory/"
	fixture(t, home, dir+"topic.md", "---\nname: example\ndescription: Use local fixtures\n---\nKeep tests isolated.")
	fixture(t, home, dir+"other.md", "---\nname: Another topic\n---\nMore details.")
	fixture(t, home, dir+"third.md", "Check generated files")
	fixture(t, home, dir+"fourth.md", "---\r\nmetadata: internal\r\n---\r\n# Check local changes\r\nDetails")
	fixture(t, home, dir+"fifth.md", "---\nname: [\n---\nReview translations")
	fixture(t, home, dir+"sixth.md", "---\nmetadata: internal\n")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	for _, width := range []int{80, 120} {
		s.model.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		s.show("Use local fixtures")
		s.show("Another topic")
		s.show("Check local changes")
		s.show("Review translations")
		s.show("Source Claude Code · revision 1")
		s.show("Private")
		s.show("alpha-")
		s.show("revision 1")
		if strings.Contains(s.model.View().Content, "---") || strings.Contains(s.model.View().Content, "metadata:") {
			t.Fatal("frontmatter shown in list")
		}
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press('j')
	s.press('j')
	s.show("Source Claude Code · revision 1")
	s.show("Private")
	for line := range strings.SplitSeq(s.model.View().Content, "\n") {
		if ansi.StringWidth(line) > 36 {
			t.Fatal("memory list overflowed narrow terminal")
		}
	}
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "isolated"})
	s.press(tea.KeyEnter)
	s.show("Use local fixtures")
	s.complete(s.press(tea.KeyEnter))
	s.show("Source Claude Code · revision 1")
	s.show("name: example")
	s.show("Keep tests isolated.")
}

func TestInspectNoteExpiry(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	db := importStore(t)
	notes := service.NewMemories(db)
	if _, err := notes.Add(t.Context(), models.Scope{Project: "garden"}, "Keep me"); err != nil {
		t.Fatal(err)
	}
	note, err := notes.Add(t.Context(), models.Scope{}, "Expiring row")
	if err != nil {
		t.Fatal(err)
	}
	end := time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC)
	note.Expiry = &models.Expiry{At: end.Format(time.RFC3339)}
	note.Revision++
	if err = db.Save(t.Context(), []service.Change{{Memory: note, Expected: 1}}); err != nil {
		t.Fatal(err)
	}

	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("› Expiring row")
	s.show("Keep me")
	synctest.Test(t, func(_ *testing.T) {
		time.Sleep(time.Until(end))
		s.complete(s.press(tea.KeyEnter))
	})
	s.show("Memory no longer in this list")
	s.show("Expired · review in Archive")
	s.show("Expiring row")
	s.press(tea.KeyEnter)
	s.show("Memories · All projects and personal")
	s.show("Keep me")
	if strings.Contains(s.model.View().Content, "Expiring row") {
		t.Fatal("expired note still in the active list")
	}
}

func TestMemoryCopy(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Check reviews"})
	s.press('\x13')
	s.show("Save private memory?")
	s.complete(s.press('y'))
	s.show("Source cairn · revision 1")
	s.show("Private")
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Private + .cairn")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " before merging"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("revision 2")
	if strings.Contains(s.model.View().Content, "Private + .cairn") {
		t.Fatal("old copy shown as current")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Differs from .cairn")
	s.press(tea.KeyEsc)
	s.press('d')
	s.complete(s.press('y'))
	s.show("No notes")
}

func memoryCommand(t *testing.T, home string, args ...string) string {
	t.Helper()
	var output, diagnostics strings.Builder
	cmd := cli.Command(
		"test",
		&output,
		&diagnostics,
		func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			if cfg.ReadOnly {
				return sqlite.Preview(ctx, cfg.Database)
			}
			return sqlite.Open(ctx, cfg.Database)
		},
		nil,
	)
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(fmt.Sprintf(`{"cwd":%q,"hook_event_name":"SessionStart"}`, home)))
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diagnostics.String())
	}
	return output.String()
}

func approveMemoryCommand(t *testing.T, home string, args ...string) {
	t.Helper()
	review := memoryCommand(t, home, args...)
	_, code, ok := strings.Cut(review, "--approve ")
	if !ok {
		t.Fatal(review)
	}
	memoryCommand(t, home, append(args, "--approve", strings.TrimSpace(code))...)
}

func searchModule(t *testing.T, tool string) (session, string) {
	t.Helper()
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	memoryCommand(t, home, "sync", "--to", tool, "--apply")
	approveMemoryCommand(t, home, "source", "add", dir, "--module", "go-standards", "--to", tool, "--skills")
	return s, home
}

func TestReadNotes(t *testing.T) {
	s, home := searchModule(t, "codex")
	memoryCommand(t, home, "memory", "add", "Review columns")
	opens := 0
	s.model = tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		opens++
		if cfg.ReadOnly {
			return sqlite.Preview(ctx, cfg.Database)
		}
		return sqlite.Open(ctx, cfg.Database)
	})
	s.complete(s.model.Init())
	search := func(query string) {
		t.Helper()
		opens = 0
		s.press('/')
		s.model.Update(tea.PasteMsg{Content: query})
		s.complete(s.press(tea.KeyEnter))
		if opens != 1 {
			t.Errorf("opened storage %d times for a single search", opens)
		}
	}
	search("migrations")
	s.show("Skill · check-migrations")
	s.press(tea.KeyEsc)
	search("columns")
	s.show("Review columns")
	s.show("Add columns before removing old ones.")
	s.show("Ready for Codex")
	s.press(tea.KeyEsc)
	memoryCommand(t, home, "agent", "portable", "codex")
	fixture(t, home, ".local/state/cairn/module-skills.json", "broken")
	search("columns")
	s.show("Skills unavailable")
	if view := ansi.Strip(s.model.View().Content); strings.Count(view, "Sent to Codex") != 2 {
		t.Fatal("missing current delivery evidence for local or module notes", view)
	}
}

func TestReadNotesPendingCorrection(t *testing.T) {
	s, home := searchModule(t, "codex")
	const key = "team/go-standards/decision"
	approveMemoryCommand(t, home, "module", "correct", key, "--text", "Private correction")
	if got := memoryCommand(t, home, "agent", "portable", "codex"); !strings.Contains(got, "Private correction") {
		t.Fatal("missing approved correction before upstream change", got)
	}
	fixture(t, home, "team/modules/go-standards/memories/decision.md", "Changed upstream")
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "correction"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Private correction")
	s.show("Module change pending review")
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex · Withheld · Module change pending review")
	if got := memoryCommand(t, home, "agent", "portable", "codex"); strings.Contains(got, key) {
		t.Fatal("pending revision sent to codex", got)
	}
}

func (s session) discardMemory() {
	s.t.Helper()
	s.press(tea.KeyEsc)
	s.show("› Keep editing")
	s.press(tea.KeyRight)
	s.show("› Discard")
	s.press(tea.KeyEnter)
}

func TestWriteNoteSearchSkills(t *testing.T) {
	for _, action := range []string{"save", "cancel", "unavailable"} {
		t.Run(action, func(t *testing.T) {
			s, home := searchModule(t, "cursor")
			s.complete(s.model.Init())
			s.press('/')
			s.model.Update(tea.PasteMsg{Content: "migrations"})
			s.complete(s.press(tea.KeyEnter))
			s.show("Skill · check-migrations")
			s.press(tea.KeyEnter)
			s.show("Verified installations  Cursor")
			s.press(tea.KeyEsc)
			s.press('a')
			s.model.Update(tea.PasteMsg{Content: "Review migrations"})
			s.press('\x13')
			s.show("Save memory for sync?")
			switch action {
			case "save":
				approveMemoryCommand(t, home, "module", "disable-skills", "team/go-standards")
			case "cancel":
				memoryCommand(t, home, "sync", "--to", "local", "--apply")
			case "unavailable":
				fixture(t, home, ".local/state/cairn/module-skills.json", "broken")
			}
			s.complete(s.press('y'))
			if action == "cancel" {
				s.show("Sharing changed")
				s.show("Review migrations")
				s.discardMemory()
				s.show("Skill · check-migrations")
				s.press(tea.KeyEnter)
				s.show("Verified installations  None")
				return
			}
			s.show("Memory saved")
			s.show("Review migrations")
			if action == "unavailable" {
				s.show("Skills unavailable")
			}
			if strings.Contains(s.model.View().Content, "check-migrations") {
				t.Fatal("skill from a stale inspection still visible")
			}
		})
	}
}

func TestWriteNoteSyncFailure(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "One saved draft"})
	s.press('\x13')
	s.show("Save memory for sync?")
	// A broken manifest interrupts both publication and the list reload after commit.
	fixture(t, home, ".cairn/cairn.json", "broken")
	s.complete(s.press('y'))
	if retry := s.press('y'); retry != nil {
		s.complete(retry)
	}
	db := importStore(t)
	list, err := db.ListAll(t.Context())
	if err != nil || len(list) != 1 || list[0].Revision != 1 || list[0].Content != "One saved draft" {
		t.Fatal("expected a single committed draft", len(list), err)
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Saved locally · Sync failed")
	s.show("On Overview, press r")
	s.show("F2 More")
	s.show("1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Sync issues")
	s.show("On Overview, press r")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for range 2 {
		s.complete(s.press('r'))
		s.show("Failed · invalid portable manifest")
		s.show("› 4 issues · Enter to review")
		s.press(tea.KeyEnter)
		s.show("Saved locally · Sync failed")
		s.show("Your change is already saved.")
		s.show("Failed · invalid portable manifest")
		s.show("Pending · 1 skipped")
		s.press(tea.KeyEsc)
	}
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.press('r'))
	if strings.Contains(s.model.View().Content, "Enter to review") {
		t.Fatal("successful sync left recovery pending")
	}
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Private + .cairn")
	list, err = db.ListAll(t.Context())
	if err != nil || len(list) != 1 || list[0].Revision != 1 {
		t.Fatal("sync repeated the write", len(list), err)
	}
}

func TestWriteNote(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Check the draft"})
	for _, tool := range []string{"codex", "claude"} {
		s.press('\x13')
		if tool == "codex" {
			s.show("Save private memory?")
		} else {
			s.show("Save memory for sync?")
			s.show("Codex")
		}
		memoryCommand(t, home, "sync", "--to", tool, "--apply")
		s.complete(s.press('y'))
		s.show("Sharing changed")
		s.show("Check the draft")
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		db, err := sqlite.Preview(t.Context(), cfg.Database)
		if err != nil {
			t.Fatal(err)
		}
		notes, err := db.ListAll(t.Context())
		db.DB.Close()
		if err != nil || len(notes) != 0 {
			t.Fatal("saved without a fresh review", err)
		}
	}
	s.press('\x13')
	s.show("Claude Code")
	s.complete(s.press('y'))
	s.show("Ready for Claude Code")
}

func TestWriteNoteSharingChanged(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
	}{
		{"enable", "none", "codex"},
		{"withdraw", "codex", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, home := fresh(t)
			memoryCommand(t, home, "memory", "add", "First note")
			memoryCommand(t, home, "memory", "add", "Second note")
			memoryCommand(t, home, "sync", "--to", tc.before, "--apply")
			s.complete(s.model.Init())
			s.press(tea.KeyEnter)
			s.complete(s.press(tea.KeyEnter))
			if tc.before == "codex" {
				s.show("Ready for Codex")
			}
			s.press('a')
			s.model.Update(tea.PasteMsg{Content: "Unsaved draft"})
			s.press('\x13')
			memoryCommand(t, home, "sync", "--to", tc.after, "--apply")
			memoryCommand(t, home, "agent", "portable", "codex")
			s.complete(s.press('y'))
			s.show("Sharing changed")
			s.show("Unsaved draft")
			s.discardMemory()
			s.show("First note")
			s.show("Second note")
			view := ansi.Strip(s.model.View().Content)
			if strings.Count(view, "Private + .cairn") != 2 {
				t.Fatal("stale portable copy labels", view)
			}
			if tc.after == "codex" && strings.Count(view, "Sent to Codex") != 2 {
				t.Fatal("missing delivery receipts", view)
			}
			if tc.after == "none" && strings.Contains(view, "codex") {
				t.Fatal("withdrawn recipient still shown", view)
			}
		})
	}
}

func TestWriteNoteModuleSharingChanged(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	approveMemoryCommand(t, home, "source", "add", dir, "--module", "onboarding")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Module team/onboarding")
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Local draft"})
	s.press('\x13')
	s.show("Save private memory?")
	approveMemoryCommand(t, home, "module", "share", "team/onboarding", "--to", "codex")
	memoryCommand(t, home, "sync", "--to", "codex", "--apply")
	if !strings.Contains(memoryCommand(t, home, "agent", "portable", "codex"), "team/onboarding") {
		t.Fatal("module absent from startup")
	}
	s.complete(s.press('y'))
	s.show("Sharing changed")
	s.show("Local draft")
	s.discardMemory()
	s.show("Sent to Codex")
}

func TestMemoryDelivery(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "claude,codex", "--apply")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Review the test plan"})
	s.press('\x13')
	s.show("Save memory for sync?")
	s.show("copies eligible memories")
	s.complete(s.press('y'))
	s.show("Ready for Claude Code, Codex")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Private + .cairn")
	s.show("Ready for Claude Code, Codex")
	s.press(tea.KeyEsc)
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("1 available · 0 sent")
	memoryCommand(t, home, "agent", "portable", "codex")
	s.complete(s.press('r'))
	s.show("1 available · 1 sent")
	s.show("1 available · 0 sent")
	s.press(tea.KeyEsc)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Stored locally · Matches .cairn")
	s.show("Sent to Codex · startup hook response")
	s.show("Ready for Claude Code · awaiting a new session")
	s.show("start a new session")
	s.press(tea.KeyEnter)
	s.show("Manage sharing")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Sent to Codex · Ready for Claude Code")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " again"})
	s.press('\x13')
	s.show("Save memory for sync?")
	s.complete(s.press('y'))
	if strings.Contains(s.model.View().Content, "Sent to") {
		t.Fatal("new revision inherited a delivery")
	}
}

func TestModuleDelivery(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('t')
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyPgDown)
	s.show("› Done")
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Ready for Codex")

	cmd := cli.Command(
		"test",
		io.Discard,
		io.Discard,
		func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			return sqlite.Preview(ctx, cfg.Database)
		},
		nil,
	)
	cmd.SetArgs([]string{"agent", "portable", "codex"})
	cmd.SetIn(strings.NewReader(`{"hook_event_name":"SessionStart"}`))
	if err = cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Sent to Codex · startup hook response")
	s.show("Module team/onboarding · Local snapshot")
	if strings.Contains(s.model.View().Content, ".cairn") {
		t.Fatal("claimed a portable copy for a module")
	}
	s.press(tea.KeyEsc)
	s.show("Sent to Codex")

	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Local draft"})
	s.press('\x13')
	s.show("Save memory for sync?")
	filter := service.DeliveryFilter{Sources: []string{"team/onboarding"}}
	current, err := cli.ProviderFilters(prefs, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if err = current.Apply(t.Context(), prefs, nil, filter); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("Sharing changed")
	s.discardMemory()
	s.show("Module team/onboarding")
	if strings.Contains(s.model.View().Content, "Sent to Codex") {
		t.Fatal("stale delivery after excluding the module")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex · Withheld · Source excluded")
	s.press(tea.KeyEsc)
	fixture(t, home, "team/modules/onboarding/memories/decision.md", "Changed upstream")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Module change pending review")
	s.complete(s.press(tea.KeyEnter))
	s.show("Change pending review · Source & updates")
	s.show("Use a local database for onboarding.")
}

func TestMemorySources(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/alpha/memory/topic.md", "Use fixtures")
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Module team/onboarding")
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Private + .cairn")
	s.show("Module team/onboarding")
}

func TestEditorTabs(t *testing.T) {
	s, home := fresh(t)
	const recipe = "build:\n\tgo build ./...\n"
	fixture(t, home, ".claude/projects/garden/memory/build.md", recipe)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("build:")
	s.press('e')
	s.show("Use cairn memory update to preserve formatting")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Use cairn memory update to preserve formatting")
	notes, err := importStore(t).ListAll(t.Context())
	if err != nil || len(notes) != 1 || notes[0].Content != recipe || notes[0].Revision != 1 {
		t.Fatal("editing changed the original recipe", err)
	}
}

func BenchmarkMoveMemories(b *testing.B) {
	for _, size := range []int{20, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			m, home := newProfile(b)
			fixture(b, home, ".cairn/settings.toml", "version=1\nproviders=[]\n")
			seedMemories(b, size)
			complete := func(cmd tea.Cmd) {
				b.Helper()
				msg := cmd()
				if batch, ok := msg.(tea.BatchMsg); ok {
					msg = batch[0]()
				}
				m.Update(msg)
			}
			complete(m.Init())
			m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
			m.Update(tea.PasteMsg{Content: "orchard"})
			_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			complete(cmd)
			if view := m.View().Content; !strings.Contains(view, "Orchard note") {
				b.Fatal(view)
			}
			b.ReportAllocs()
			next := tea.KeyDown
			for b.Loop() {
				m.Update(tea.KeyPressMsg{Code: next})
				m.View()
				if next == tea.KeyDown {
					next = tea.KeyUp
				} else {
					next = tea.KeyDown
				}
			}
		})
	}
}

func seedMemories(t testing.TB, size int) {
	t.Helper()
	changes := make([]service.Change, size)
	for i := range changes {
		id := fmt.Sprintf("note-%05d", i)
		changes[i].Memory = models.Memory{
			Entry: models.Entry{
				ID: id, Kind: models.Note, Path: "notes/" + id + ".md", Revision: 1, Updated: time.Unix(int64(i), 0),
				Scope: models.Scope{Project: "orchard"}, Source: models.Origin{Tool: "cairn", Format: "markdown"},
			},
			Content: fmt.Sprintf("Orchard note %05d", i),
		}
	}
	if err := importStore(t).Save(t.Context(), changes); err != nil {
		t.Fatal(err)
	}
}

func TestEditorEscape(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 1)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.press(tea.KeyEsc)
	s.show("› Orchard note 00000")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " draft"})
	s.press(tea.KeyEsc)
	s.show("› Keep editing")
	s.press(tea.KeyRight)
	s.show("› Discard")
	s.press(tea.KeyEsc)
	s.show("Edit memory")
	s.show("Orchard note 00000 draft")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("Orchard note 00000 draft")
	s.discardMemory()
	s.press('e')
	s.show("Orchard note 00000")
	if strings.Contains(s.model.View().Content, "draft") {
		t.Fatal("discarded draft remained")
	}
}

func TestWriteNoteOutsideFilter(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 2)
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "pineapple"})
	s.complete(s.press(tea.KeyEnter))
	s.show("No matches")
	s.show("› Clear filter")
	s.press(tea.KeyEnter)
	s.show("1 of 2")
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "pineapple"})
	s.press(tea.KeyEnter)
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Plums"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memories / pineapple")
	s.show("Saved outside this filter · View note")
	s.show("› View note")
	s.show("Clear filter")
	if strings.Contains(s.model.View().Content, "No matches") {
		t.Fatal("empty results hid saved note")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Saved outside this filter")
	s.show("› View note")
	s.show("Clear filter")
	s.press(tea.KeyEnter)
	s.show("Saved memory · Plums")
	s.press(tea.KeyEsc)
	s.show("Memories / pineapple")
	s.show("› View note")
	s.press('c')
	s.show("› Plums")
	s.show("1 of 3")
}

func TestFilteredMemories(t *testing.T) {
	s, _ := fresh(t)
	db := service.NewMemories(importStore(t))
	for _, text := range []string{"Shared", "Shared", "Another"} {
		if _, err := db.Add(t.Context(), models.Scope{}, text); err != nil {
			t.Fatal(err)
		}
	}
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "shared"})
	s.complete(s.press(tea.KeyEnter))
	s.show("1 of 1")
	s.show("2 sources")
	s.press('g')
	s.show("1 of 2")
	s.press(tea.KeyDown)
	s.show("2 of 2")
	s.press('g')
	s.show("1 of 1")
	s.press('c')
	s.show("› Shared")
	s.show("Another")
}

func TestWriteNoteGrouped(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 2)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.show("› Orchard note 00001")
	s.press('e')
	s.press(tea.KeyBackspace)
	s.model.Update(tea.PasteMsg{Content: "0"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("2 sources")
	s.press('g')
	s.show("2 of 2")
	s.show("revision 2")
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Memory details")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("2 of 2")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " edited"})
	s.press('\x13')
	s.complete(s.press('y'))
	notes, err := importStore(t).ListAll(t.Context())
	if err != nil || len(notes) != 2 || notes[0].Revision != 1 || notes[1].Revision != 3 ||
		notes[1].Content != "Orchard note 00000 edited" {
		t.Fatal("edited the wrong source", notes, err)
	}
}

func TestWriteNoteOutsideExistingMatch(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 1)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "orchard"})
	s.complete(s.press(tea.KeyEnter))
	s.show("1 of 1")
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Plums"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Saved outside this filter")
	s.show("› View note")
	s.show("Clear filter")
	s.press(tea.KeyDown)
	s.show("› Clear filter")
	s.press(tea.KeyEnter)
	s.show("› Plums")
	s.show("1 of 2")
}

func TestWriteNoteSyncRetry(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
	s.complete(s.model.Init())
	s.show("1 issue · Enter to review")
	for _, note := range []string{"Apple", "Pear", "Cherry"} {
		fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
		s.press('/')
		s.complete(s.press(tea.KeyEnter))
		s.press('a')
		s.model.Update(tea.PasteMsg{Content: note})
		s.press('\x13')
		if note != "Cherry" {
			fixture(t, home, ".cairn/cairn.json", "broken")
		}
		s.complete(s.press('y'))
		if note != "Cherry" {
			s.show("2 issues · Enter to review")
			continue
		}
		s.show("Memory saved")
		s.press(tea.KeyEsc)
		s.show("1 issue · Enter to review")
		s.press(tea.KeyEnter)
		s.show("Failed · Git sync unavailable")
	}
}

func TestWriteNoteSyncWithheld(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Private orchard map"})
	s.press('\x13')
	fixture(t, home, ".cairn/cairn.json", "broken")
	s.complete(s.press('y'))
	s.show("Saved locally · Sync failed")
	notes, err := importStore(t).ListAll(t.Context())
	if err != nil || len(notes) != 1 {
		t.Fatal("expected one saved note", err)
	}

	// Repair the manifest but keep the first destination occupied.
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	fixture(t, home, filepath.Join(".cairn", notes[0].Path), "Different version")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Plant the apple tree"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory saved")
	s.show("Private + .cairn")
	s.press(tea.KeyEsc)
	s.show("› 1 issue · Enter to review")
	s.press(tea.KeyEnter)
	s.show("Pending · Earlier sync")
	s.show("An earlier change was saved locally and may still need sync")
	s.press(tea.KeyEsc)
	s.complete(s.press('r'))
	s.press(tea.KeyEnter)
	s.show("Pending · 1 withheld from .cairn")
}
