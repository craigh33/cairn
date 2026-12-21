package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/scheduler"
)

func TestScheduleControls(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 1, "schedule", "enable", "--every", "10s", "--dry-run")
	preview := runProject(t, 0, "schedule", "enable", "--every", "3m", "--dry-run")
	if !strings.Contains(preview, "Every 3m") || !strings.Contains(preview, "Next attempt") {
		t.Fatal(preview)
	}
	runProject(t, 0, "schedule", "tick")
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn/schedule.json")); !os.IsNotExist(err) {
		t.Fatal("off tick wrote state")
	}
	runProject(t, 0, "memory", "add", "Synthetic garden decision")
	summary := runProject(t, 0, "schedule", "run")
	if !strings.Contains(summary, "Last run") || strings.Contains(summary, home) ||
		strings.Contains(summary, "garden") {
		t.Fatal(summary)
	}
	var status scheduler.Status
	raw := runProject(t, 0, "schedule", "status", "--json")
	if err := json.Unmarshal(
		[]byte(raw),
		&status,
	); err != nil || status.Enabled || status.LastSuccess.IsZero() ||
		!status.Next.IsZero() {
		t.Fatal(raw, err)
	}
}
