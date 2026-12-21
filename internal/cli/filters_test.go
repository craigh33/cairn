package cli_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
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
	if err := cli.SetProviderFilters(t.Context(), prefs, unavailable, "claude", f); err != nil {
		t.Fatal(err)
	}
	if err := cli.SetProviderFilters(t.Context(), prefs, unavailable, "claude", service.DeliveryFilter{}); err == nil {
		t.Fatal("offline access was widened")
	}
	runRefresh(t)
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
	if err := cli.SetProviderFilters(t.Context(), prefs, switchStore, "claude", service.DeliveryFilter{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), "Unscoped text") {
		t.Fatal("widened filter did not update offline copies")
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
	got := startWithStore(t, "codex", unavailable)
	if strings.Contains(got, "Project note") || !strings.Contains(got, "Personal note") {
		t.Fatal(got)
	}
	runProject(t, 0, "filters", "codex", "--clear", "--apply")
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Project note") {
		t.Fatal("clearing the filter did not restore access")
	}
}
