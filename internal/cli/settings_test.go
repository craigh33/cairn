package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestCommandRouting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CAIRN_ROOT", "")
	t.Setenv("CAIRN_DATABASE", "private-value")
	calls := 0
	run := func(code int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		root := cli.Command("test", &out, &diag, nil, func(context.Context) int { calls++; return 0 })
		root.SetArgs(args)
		if got := cli.ExitCode(root.ExecuteContext(t.Context()), &diag); got != code {
			t.Fatalf("got %d for %v: %s", got, args, diag.String())
		}
		if strings.Contains(out.String()+diag.String(), "private-value") {
			t.Fatal("leaked database override")
		}
		return out.String()
	}
	run(0, "settings", "set", "theme", "ocean")
	if !strings.Contains(run(0, "settings", "get", "theme"), "ocean") {
		t.Fatal("setting missing")
	}
	if !json.Valid([]byte(run(0, "settings", "list", "--json"))) {
		t.Fatal("invalid JSON")
	}
	if !strings.Contains(run(0, "settings", "reset", "theme"), "default") {
		t.Fatal("reset failed")
	}
	run(1, "settings", "set", "database", "private-value")
	run(2, "settings", "get")
	run(2, "--json")
	run(0, "--help")
	run(0, "-v")
	run(0, "completion", "bash")
	run(1, "inventory", "--json")
	if calls != 0 {
		t.Fatal("script started terminal")
	}
	run(0, []string{}...)
	if calls != 1 {
		t.Fatal("missing terminal launch")
	}
}
