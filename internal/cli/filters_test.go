package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestProviderFilters(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Unscoped text")
	runProject(t, 0, "memory", "add", "--project", "garden", "Garden text")
	hidden := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Other text"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	f := service.DeliveryFilter{OnlyProjects: []string{"garden"}, Entries: []string{hidden}}
	current, err := cli.ProviderFilters(prefs, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if err := current.Apply(t.Context(), prefs, unavailable, f); err != nil {
		t.Fatal(err)
	}
	current, err = cli.ProviderFilters(prefs, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if err := current.Apply(t.Context(), prefs, unavailable, service.DeliveryFilter{}); err == nil {
		t.Fatal("offline access was widened")
	}
	runRefresh(t)
	items, err := cli.FilterCandidates(t.Context(), prefs, unavailable, "claude")
	if err != nil || len(items) != 1 || items[hidden].Note.ID != "" {
		t.Fatal(items, err)
	}
	for _, open := range []cli.OpenStore{unavailable, switchStore} {
		got := startWithStore(t, "claude", open)
		if !strings.Contains(got, "Garden text") || strings.Contains(got, "Other text") ||
			strings.Contains(got, "Unscoped text") {
			t.Fatal("filters not enforced", got)
		}
		if !strings.Contains(startWithStore(t, "codex", open), "Other text") {
			t.Fatal("filters changed another provider")
		}
	}
	if err := current.Apply(t.Context(), prefs, switchStore, service.DeliveryFilter{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), "Unscoped text") {
		t.Fatal("widened filter did not update offline copies")
	}
}

func TestProviderFiltersPreserveHooks(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Personal note"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex,cursor", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--apply")
	hook := filepath.Join(home, ".claude", "settings.json")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(portableStart(t, "cursor", `{"hook_event_name":"sessionStart"}`), "Personal note") {
		t.Fatal("missing initial delivery")
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	if _, err := os.Stat(hook); !os.IsNotExist(err) || startWithStore(t, "claude", unavailable) != "{}" {
		t.Fatal("changing Codex filters reactivated Claude")
	}
	prefs := checkSyncProviders(t, "claude", "codex", "cursor")
	got := cli.MemoryDeliveries(t.Context(), prefs, []models.Memory{privateVersion(t, id)})[id]
	if !slices.Equal(got.Active, []string{"cursor"}) || !slices.Equal(got.Ready, []string{"codex"}) {
		t.Fatal("changed unrelated delivery status", got)
	}
}

func TestFiltersCommand(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Personal note")
	runProject(t, 0, "memory", "add", "--project", "garden", "Project note")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	preview := runProject(t, 0, "filters", "codex", "--only-project", "@personal")
	if !strings.Contains(preview, "Preview only") ||
		!strings.Contains(startWithStore(t, "codex", unavailable), "Project note") {
		t.Fatal("preview mutated the filter")
	}
	runProject(t, 0, "filters", "codex", "--only-project", "@personal", "--apply")
	for _, flag := range []string{"--source", "--project", "--entry", "--only-source", "--only-project", "--only-entry"} {
		runProject(t, 1, "filters", "codex", flag, "")
		runProject(t, 1, "filters", "codex", flag+"=", "--apply")
		runProject(t, 1, "filters", "codex", flag, "garden", flag, "", "--apply")
	}
	got := startWithStore(t, "codex", unavailable)
	if strings.Contains(got, "Project note") || !strings.Contains(got, "Personal note") {
		t.Fatal(got)
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Project note") {
		t.Fatal("clearing the filter did not restore access")
	}
	preview = runProject(t, 0, "filters", "codex", "--only-project", "garden,orchard", "--only-project", "@personal")
	if !strings.Contains(preview, "Only projects garden, orchard, @personal") {
		t.Fatal(preview)
	}
}

func TestFiltersBeforeSync(t *testing.T) {
	home := privateHome(t)
	preview := runProject(t, 0, "filters", "codex", "--only-project", "pond")
	if !strings.Contains(preview, "Not connected") {
		t.Fatal(preview)
	}
	for _, name := range []string{".cairn", ".local/state/cairn"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("preview wrote", name, err)
		}
	}
	runProject(t, 0, "filters", "codex", "--only-project", "pond", "--apply")
	checkSyncProviders(t)
	runProject(t, 0, "memory", "add", "--project", "pond", "Duck houses")
	runProject(t, 0, "memory", "add", "--project", "garden", "Garden text")
	runProject(t, 0, "memory", "add", "Personal note")
	preview = runProject(t, 0, "sync", "--to", "claude,codex")
	if !strings.Contains(preview, "codex · Only projects pond · 1 selected · 2 filtered out") ||
		!strings.Contains(preview, "claude · All synced notes · 3 selected") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("connected before approval")
	}
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	for _, open := range []cli.OpenStore{unavailable, switchStore} {
		got := startWithStore(t, "codex", open)
		if !strings.Contains(got, "Duck houses") || strings.Contains(got, "Garden text") ||
			strings.Contains(got, "Personal note") {
			t.Fatal(got)
		}
		if !strings.Contains(startWithStore(t, "claude", open), "Personal note") {
			t.Fatal("changed Claude access")
		}
	}
	preview = runProject(t, 0, "filters", "codex", "--only-project", "@personal")
	if !strings.Contains(preview, "1 added · 1 removed") {
		t.Fatal(preview)
	}
	runProject(t, 0, "sync", "--to", "claude", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--apply")
	checkSyncProviders(t, "claude")
	if got := startWithStore(t, "codex", unavailable); got != "{}" {
		t.Fatal(got)
	}
}

func checkFilterDelivery(t *testing.T, tool string, ids ...string) {
	t.Helper()
	for _, open := range []cli.OpenStore{switchStore, unavailable} {
		out := startWithStore(t, tool, open)
		if len(ids) == 0 && out == "{}" {
			continue
		}
		var response struct {
			Hook struct {
				Context string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &response); err != nil {
			t.Fatal(err)
		}
		want := make(map[string]models.Memory)
		for _, id := range ids {
			want[id] = privateVersion(t, id)
		}
		_, records, _ := strings.Cut(strings.TrimSpace(response.Hook.Context), "\n")
		for line := range strings.SplitSeq(records, "\n") {
			var got struct {
				ID       string `json:"id"`
				Source   string `json:"source"`
				Project  string `json:"project"`
				Text     string `json:"text"`
				Revision int64  `json:"revision"`
			}
			if err := json.Unmarshal([]byte(line), &got); err != nil {
				t.Fatal(err)
			}
			n, found := want[got.ID]
			if !found || n.Scope.Project != got.Project || n.Revision != got.Revision ||
				n.Source.Tool != got.Source || n.Content != got.Text {
				t.Fatal(tool, got)
			}
			delete(want, got.ID)
		}
		if len(want) != 0 {
			t.Fatal(tool, "missing", want)
		}
	}
}

func TestProviderFiltersPause(t *testing.T) {
	home, repo := switchHome(t)
	t.Chdir(t.TempDir())
	personal := strings.Fields(runProject(t, 0, "memory", "add", "Use local tools"))[0]
	garden := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Water plants"))[0]
	pond := strings.Fields(runProject(t, 0, "memory", "add", "--project", "pond", "Feed fish"))[0]
	runProject(t, 0, "filters", "claude", "--only-project", "garden", "--apply")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	checkFilterDelivery(t, "claude", garden)
	checkFilterDelivery(t, "codex", personal, garden, pond)
	preview := execute(t, unavailable, 0, "filters", "claude", "--pause")
	if !strings.Contains(preview, "offline") || !strings.Contains(preview, "1 removed") {
		t.Fatal(preview)
	}
	checkFilterDelivery(t, "claude", garden)
	execute(t, unavailable, 0, "filters", "claude", "--pause", "--apply")
	checkFilterDelivery(t, "claude")
	runProject(t, 0, "memory", "update", "--revision", "1", garden, "Water trees")
	runProject(t, 0, "memory", "delete", "--revision", "1", pond)
	execute(t, unavailable, 1, "filters", "claude", "--resume", "--apply")
	checkFilterDelivery(t, "claude")
	checkFilterDelivery(t, "codex", personal, garden)
	runProject(t, 0, "filters", "claude", "--resume", "--apply")
	checkFilterDelivery(t, "claude", garden)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	checkFilterDelivery(t, "claude")
	checkFilterDelivery(t, "codex", personal, garden)
	if entries, err := os.ReadDir(repo); err != nil || len(entries) != 1 || entries[0].Name() != ".git" {
		t.Fatal(entries, err)
	}
	checkFile(t, filepath.Join(home, ".cairn", privateVersion(t, garden).Path), "Water trees")
}

func TestPreviewProviderFilters(t *testing.T) {
	home, _ := switchHome(t)
	personal := strings.Fields(runProject(t, 0, "memory", "add", "Personal"))[0]
	runProject(t, 0, "filters", "codex", "--only-project", "@personal", "--apply")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "claude", "--pause", "--apply")
	write(t, home, topicFixture, "Plant trees")
	preview := runProject(t, 0, "filters", "codex", "--clear")
	if !strings.Contains(preview, "1 selected · 0 added · 0 removed · 1 pending next refresh") {
		t.Fatal(preview)
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	checkFilterDelivery(t, "codex", personal)
	if r := runRefresh(t); r.New != 1 {
		t.Fatal(r)
	}
	prefs := checkSyncProviders(t, "claude", "codex")
	agents, err := cli.AgentInventory(t.Context(), prefs, switchStore)
	if err != nil || !agents[0].Paused || len(agents[0].From) != 1 {
		t.Fatal(agents, err)
	}
	id := agents[0].From[0].Note.ID
	checkFilterDelivery(t, "claude")
	checkFilterDelivery(t, "codex", personal, id)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Local change")
	write(t, home, topicFixture, "Source change")
	if r := runRefresh(t); len(r.Conflicts) != 1 {
		t.Fatal(r)
	}
	runProject(t, 0, "filters", "claude", "--resume", "--apply")
	checkFilterDelivery(t, "claude", personal)
	checkFilterDelivery(t, "codex", personal)
}

func TestProviderFiltersUpgrade(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	runProject(t, 0, "memory", "add", "Personal note")
	runProject(t, 0, "sync", "--to", "claude,codex,cursor", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--apply")
	runProject(t, 0, "filters", "cursor", "--only-project", "garden", "--only-source", "claude", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex", "cursor")
	file := filepath.Join(prefs.PrivateDir, "memory-sync.json")
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]json.RawMessage
	if err = json.Unmarshal(body, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "separate_skills")
	body, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	selection, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || !selection.Skills.Disabled ||
		!strings.Contains(startWithStore(t, "codex", unavailable), "Personal note") {
		t.Fatal(selection, err)
	}
	runProject(t, 0, "filters", "codex", "--pause", "--apply")
	runProject(t, 0, "filters", "codex", "--clear-skills", "--apply")
	selection, err = cli.ProviderFilters(prefs, "codex")
	if err != nil || !selection.Paused || selection.Skills.Disabled {
		t.Fatal(selection, err)
	}
	approvedSource(
		t,
		"source",
		"add",
		dir,
		"--module",
		"go-standards,review-skills",
		"--skills",
		"--to",
		"claude,cursor",
	)
	const chosen = "team/go-standards/check-migrations"
	root := filepath.Join(home, ".claude/skills")
	preview := runProject(t, 0, "filters", "cursor", "--only-skill", chosen)
	if !strings.Contains(preview, "Install or update 1") || !strings.Contains(preview, "Readers claude, cursor") {
		t.Fatal(preview)
	}
	if entries, err := os.ReadDir(root); len(entries) != 0 || err != nil && !os.IsNotExist(err) {
		t.Fatal("preview changed skills", entries, err)
	}
	execute(t, unavailable, 1, "filters", "cursor", "--only-skill", chosen, "--apply")
	runProject(t, 0, "filters", "cursor", "--only-skill", chosen, "--apply")
	runRefresh(t)
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 || entries[0].Name() != "check-migrations" {
		t.Fatal(entries, err)
	}
	selection, err = cli.ProviderFilters(prefs, "cursor")
	if err != nil || !slices.Equal(selection.OnlyProjects, []string{"garden"}) ||
		!slices.Equal(selection.OnlySources, []string{"claude"}) ||
		!slices.Equal(selection.Skills.OnlyEntries, []string{chosen}) {
		t.Fatal(selection, err)
	}
}

func TestProviderFiltersRestore(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Personal note")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--pause", "--apply")
	fresh := privateHome(t)
	t.Chdir(fresh)
	for _, dir := range []string{".cairn", ".codex", ".claude"} {
		if err := os.CopyFS(filepath.Join(fresh, dir), os.DirFS(filepath.Join(home, dir))); err != nil {
			t.Fatal(err)
		}
	}
	runRefresh(t)
	prefs := checkSyncProviders(t)
	if f, err := cli.ProviderFilters(prefs, "codex"); err != nil || f.Paused || len(f.OnlyProjects) > 0 {
		t.Fatal("restored filters", f, err)
	}
	if startWithStore(t, "claude", switchStore) != "{}" || startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("a fresh machine inherited approval")
	}
}

func TestProviderFiltersMissingDatabase(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Personal note")
	runProject(t, 0, "memory", "add", "--project", "garden", "Project note")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "claude", "--only-project", "garden", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	path := filepath.Join(prefs.PrivateDir, "memory-sync.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	database := prefs.Config.Database
	if err = os.Rename(database, database+".old"); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "filters", "codex", "--pause", "--apply")
	checkFile(t, path, string(before))
	if got := startWithStore(t, "claude", unavailable); got != "{}" {
		t.Fatal(got)
	}
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.DB.Close(); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "filters", "codex", "--pause", "--apply")
	checkFile(t, path, string(before))
	if got := startWithStore(t, "claude", unavailable); got != "{}" {
		t.Fatal(got)
	}
	if err = os.Rename(database, database+".new"); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(database+".old", database); err != nil {
		t.Fatal(err)
	}
	checkSyncProviders(t, "claude", "codex")
	runProject(t, 0, "filters", "codex", "--pause", "--apply")
	got := startWithStore(t, "claude", unavailable)
	if !strings.Contains(got, "Project note") || strings.Contains(got, "Personal note") {
		t.Fatal(got)
	}
}
