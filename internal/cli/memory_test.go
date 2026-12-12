package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
)

func TestMemoryCommands(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "local.sqlite")
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) { return sqlite.Open(ctx, path) }
	run := func(code int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if got := cli.Execute(t.Context(), args, "dev", &out, &diagnostics, open); got != code {
			t.Fatalf("exit %d, expected %d: %s", got, code, diagnostics.String())
		}
		return out.String()
	}
	run(1, "memory", "add", "--project", "../bad", "example")
	run(1, "memory", "add", " ")
	result := run(0, "memory", "add", "--project", "demo", "--json", "first")
	var note models.Memory
	if err := json.Unmarshal([]byte(result), &note); err != nil || note.ID == "" {
		t.Fatal("bad result", result)
	}
	run(0, "memory", "update", "--revision", "1", note.ID, "second")
	run(1, "memory", "update", "--revision", "1", note.ID, "conflict")
	if got := run(0, "memory", "list", "--json"); got != "[]\n" {
		t.Fatal("project note in personal list")
	}
	if got := run(0, "memory", "show", note.ID); got != note.ID+"  r2  second\n" {
		t.Fatal(got)
	}
}
