package cli_test

import (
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
