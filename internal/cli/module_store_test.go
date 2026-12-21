package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestModules(t *testing.T) {
	src, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", "codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	items, err := cli.Modules(ctx, prefs, unavailable)
	if err != nil || len(items) != 3 || !items[0].Writable || items[0].Status != "offline" || items[1].Memories != 1 {
		t.Fatal(items, err)
	}
	change := cli.ModuleChange{Action: "disable", Key: "team/go-standards"}
	plan, err := change.Review(ctx, prefs, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(ctx, unavailable); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(ctx, unavailable); err == nil {
		t.Fatal("replayed approval after disable")
	}
	items, err = cli.Modules(ctx, prefs, testStore)
	if err != nil || len(items) != 3 || items[0].Key != "local" || items[1].Status != "enabled" ||
		items[2].Status != "disabled" {
		t.Fatal(items, err)
	}
}
