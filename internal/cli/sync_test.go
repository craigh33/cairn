package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func runRefresh(t *testing.T) cli.SyncReport {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, cfg.Database)
	}, nil)
	cmd.SetArgs([]string{"sync", "--json"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	var summary cli.SyncReport
	if json.Unmarshal(out.Bytes(), &summary) != nil || strings.Contains(out.String(), "SYNTHETIC_PRIVATE") ||
		strings.Contains(out.String(), os.Getenv("HOME")) {
		t.Fatal("unexpected sync report")
	}
	return summary
}

func TestAutoPortableAndNative(t *testing.T) {
	home := detectionHome(t)
	t.Setenv("CAIRN_DATABASE", "")
	t.Setenv("CAIRN_DRIVER", "")
	root := filepath.Join(home, ".cairn")
	write(t, home, ".claude/projects/one/memory/notes.md", "SYNTHETIC_PRIVATE Claude")
	write(t, home, ".codex/memories/MEMORY.md", "Never import generated memory")
	write(t, home, ".kiro/memories/private.md", "Never import generated memory")
	write(t, home, ".cairn/settings.toml", "version = 1\nproviders = ['codex']\n")
	a := machine(t)
	id := strings.Fields(a(0, "add", "--project", "one", "SYNTHETIC_PRIVATE first"))[0]
	a(0, "push", "--root", root, id)
	if result := runRefresh(t); result.New != 1 || result.Skipped != 0 {
		t.Fatal(result)
	}
	a(0, "update", "--revision", "1", id, "SYNTHETIC_PRIVATE second")
	a(0, "push", "--root", root, id)
	write(t, home, ".cairn/settings.toml", "version = 1\n")
	if result := runRefresh(t); result.New != 0 || result.Updated != 1 {
		t.Fatal(result)
	}
	write(t, home, ".cairn/settings.toml", "version = 1\nproviders = ['claude']\n")
	if result := runRefresh(t); result.New != 1 || result.Unchanged != 1 {
		t.Fatal(result)
	}
	if result := runRefresh(t); result.Unchanged != 2 || result.New != 0 {
		t.Fatal(result)
	}
	write(t, root, "cairn.json", "invalid")
	if result := runRefresh(t); result.Skipped != 1 || result.Unchanged != 1 {
		t.Fatal(result)
	}
	if data, err := os.ReadFile(filepath.Join(root, "cairn.json")); err != nil || string(data) != "invalid" {
		t.Fatal("replaced invalid library")
	}
}
