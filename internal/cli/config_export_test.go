package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func TestConfigExport(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Cut cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	note := privateVersion(t, id)
	other := strings.Fields(runProject(t, 0, "memory", "add", "Private turf"))[0]
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n# Private comment\n")
	write(t, home, ".cairn/unmanaged", "keep")
	target := filepath.Join(t.TempDir(), "new", ".cairn")
	preview := runProject(t, 0, "config", "export", target, "--all", "--json")
	if !strings.Contains(preview, note.Path) || strings.Contains(preview, "cedar") ||
		strings.Contains(preview, other) ||
		strings.Contains(preview, home) {
		t.Fatal(preview)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	runProject(t, 0, "config", "export", target, "--all", "--apply")
	checkFile(t, filepath.Join(target, note.Path), note.Content)
	for _, name := range []string{"unmanaged", privateVersion(t, other).Path} {
		if _, err := os.Stat(filepath.Join(target, name)); !os.IsNotExist(err) {
			t.Fatal("unexpected file", name)
		}
	}
	second := t.TempDir()
	runProject(t, 0, "config", "export", second, "--entry", id, "--settings", "--apply")
	for _, name := range []string{"cairn.json", "settings.toml", note.Path} {
		raw, err := os.ReadFile(filepath.Join(target, name))
		if err != nil || bytes.Contains(raw, []byte("Private comment")) {
			t.Fatal("invalid portable file", err)
		}
		checkFile(t, filepath.Join(second, name), string(raw))
	}
	checkFile(t, filepath.Join(home, ".cairn/unmanaged"), "keep")
	checkFile(t, filepath.Join(home, ".cairn/settings.toml"), "version=1\nproviders=['codex']\n# Private comment\n")
	runProject(t, 1, "config", "export", target, "--all", "--apply")
	runProject(t, 1, "config", "export", filepath.Join(home, ".cairn/nested"), "--all", "--apply")
}

func TestConfigExportPrivate(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Before review"))[0]
	target := filepath.Join(t.TempDir(), "copy")
	p, err := cli.PrepareConfigExport(t.Context(), switchStore, target, cli.ExportOptions{Private: []string{id}})
	if err != nil || !strings.Contains(p.Summary(), "1 private") || strings.Contains(p.Summary(), "Before review") {
		t.Fatal(err, p.Summary())
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "After review")
	if p.Apply(t.Context()) == nil {
		t.Fatal("approved a changed input")
	}
	secret := strings.Fields(runProject(t, 0, "memory", "add", "token=SYNTHETIC_PRIVATE"))[0]
	runProject(t, 1, "config", "export", target, "--private", secret, "--apply")
	runProject(t, 0, "config", "export", target, "--private", id, "--apply")
	note := privateVersion(t, id)
	checkFile(t, filepath.Join(target, note.Path), "After review")
	if _, err = os.Stat(filepath.Join(home, ".cairn", note.Path)); !os.IsNotExist(err) {
		t.Fatal("changed original home")
	}
}

func TestConfigExportReferences(t *testing.T) {
	home := privateHome(t)
	p := models.Plugin{ID: "team", Repo: "acme/private-team", Ref: "v2", Modules: []models.ModuleSelection{
		{ID: "one", Enabled: true, Providers: []string{"codex"}, Skills: true, Project: "garden"},
		{ID: "two", Enabled: false},
	}}
	want := models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: []models.Plugin{p}}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, ".cairn/cairn.json", string(data))
	target := t.TempDir()
	review := runProject(t, 0, "config", "export", target, "--references", "--apply")
	for _, want := range []string{p.Repo, "team/one · enabled · codex · project garden · skills", "team/two · disabled"} {
		if !strings.Contains(review, want) {
			t.Fatal(review)
		}
	}
	var got models.Manifest
	raw, err := os.ReadFile(filepath.Join(target, "cairn.json"))
	if err != nil || json.Unmarshal(raw, &got) != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	subset := t.TempDir()
	preview := runProject(t, 0, "config", "export", subset, "--module", "team/two", "--json")
	if !strings.Contains(preview, "Reference team/one") || !strings.Contains(preview, `"enabled":false`) {
		t.Fatal(preview)
	}
	runProject(t, 0, "config", "export", subset, "--module", "team/two", "--apply")
	raw, err = os.ReadFile(filepath.Join(subset, "cairn.json"))
	if err != nil || bytes.Contains(raw, []byte("one")) || !bytes.Contains(raw, []byte("two")) {
		t.Fatal(string(raw), err)
	}
	checkFile(t, filepath.Join(home, ".cairn/cairn.json"), string(data))
}

func TestConfigChoices(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Earlier copy"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Private revision")
	choices, err := cli.ConfigChoices(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range choices {
		if c.Explicit && strings.Contains(c.Label, id) {
			if !strings.Contains(c.Label, "r2") || strings.Contains(c.Label, "Private revision") || c.Selected {
				t.Fatal(c.Label, c.Selected)
			}
			choices[i].Selected = true
		}
	}
	selected := cli.SelectedConfig(choices)
	if len(selected.Private) != 1 || selected.Private[0] != id || len(selected.Entries) > 0 {
		t.Fatal(selected)
	}
	target := t.TempDir()
	runProject(t, 1, "config", "export", target, "--entry", id, "--private", id, "--apply")
	runProject(t, 0, "config", "export", target, "--all", "--private", id, "--apply")
	note := privateVersion(t, id)
	checkFile(t, filepath.Join(target, note.Path), "Private revision")
	checkFile(t, filepath.Join(home, ".cairn", note.Path), "Earlier copy")
}

func TestSelectedConfig(t *testing.T) {
	privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Reviewed copy"))[0]
	choices, err := cli.ConfigChoices(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range choices {
		choices[i].Selected = c.Explicit && c.EntryID == id
	}
	selected := cli.SelectedConfig(choices)
	target := filepath.Join(t.TempDir(), "copy")
	plan, err := cli.PrepareConfigExport(t.Context(), switchStore, target, selected)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Private replacement")
	if err = plan.Apply(t.Context()); !errors.Is(err, cli.ErrExportSelectionChanged) {
		t.Fatal("expected a stale review", err)
	}
	if _, err = cli.PrepareConfigExport(
		t.Context(),
		switchStore,
		target,
		selected,
	); !errors.Is(
		err,
		cli.ErrExportSelectionChanged,
	) {
		t.Fatal("expected a changed selection on retry", err)
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("created a destination")
	}
}

func TestConfigExportCorrection(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "author")
	file := noteFile(t, home, "recipe.md", "Original recipe")
	approvedSource(t, "source", "init", dir, "--module", "team", "--file", "recipe="+file)
	approvedSource(t, "source", "add", dir, "--module", "team", "--to", "codex")
	const key = "author/team/recipe"
	approvedSource(t, "module", "correct", key, "--text", "Local recipe")
	original, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	review := runProject(t, 0, "config", "export", target, "--references", "--correction", key)
	if !strings.Contains(review, "Detached correction · "+key) || strings.Contains(review, "Local recipe") ||
		strings.Contains(review, home) {
		t.Fatal(review)
	}
	runProject(t, 0, "config", "export", target, "--references", "--correction", key, "--apply")
	raw, err := os.ReadFile(filepath.Join(target, "cairn.json"))
	var got models.Manifest
	if err != nil || json.Unmarshal(raw, &got) != nil || got.Validate() != nil ||
		len(got.Entries) != 1 || len(got.Plugins) != 1 || !got.Plugins[0].Modules[0].Enabled ||
		got.Entries[0].Extensions["cairn.module"] != key || bytes.Contains(raw, []byte(home)) {
		t.Fatal(string(raw), err)
	}
	checkFile(t, filepath.Join(target, got.Entries[0].Path), "Local recipe")
	checkFile(t, filepath.Join(home, ".cairn", "cairn.json"), string(original))
	if text := runProject(t, 0, "memory", "show", key); !strings.Contains(text, "Local recipe") {
		t.Fatal(text)
	}
	references := t.TempDir()
	runProject(t, 1, "config", "export", references, "--module", "author/team", "--pin-for-sharing", "--apply")
	runProject(t, 1, "config", "export", references, "--references", "--pin", "--apply")
	runProject(t, 0, "config", "export", references, "--references", "--apply")
	if files, e := os.ReadDir(references); e != nil || len(files) != 1 || files[0].Name() != "cairn.json" {
		t.Fatal("exported an unselected correction", files, e)
	}
}

func TestConfigExportLocal(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Public decision"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "memory", "add", "Hidden decision")
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['codex']\n")
	dir := filepath.Join(home, "author")
	file := noteFile(t, home, "recipe.md", "Shared recipe")
	approvedSource(t, "source", "init", dir, "--module", "team", "--file", "recipe="+file)
	approvedSource(t, "source", "add", dir, "--module", "team")
	target := t.TempDir()
	runProject(t, 0, "config", "export", target, "--module", "local", "--apply")
	raw, err := os.ReadFile(filepath.Join(target, "cairn.json"))
	var got models.Manifest
	if err != nil || json.Unmarshal(raw, &got) != nil || got.Validate() != nil || len(got.Entries) != 1 ||
		got.Entries[0].ID != id || len(got.Plugins) > 0 {
		t.Fatal(string(raw), err)
	}
	checkFile(t, filepath.Join(target, got.Entries[0].Path), "Public decision")
	if _, err = os.Stat(filepath.Join(target, "settings.toml")); !os.IsNotExist(err) {
		t.Fatal("included unselected preferences")
	}
}

func TestSelectedConfigCorrection(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "author")
	file := noteFile(t, home, "recipe.md", "Original recipe")
	approvedSource(t, "source", "init", dir, "--module", "team", "--file", "recipe="+file)
	approvedSource(t, "source", "add", dir, "--module", "team", "--to", "codex")
	approvedSource(t, "module", "correct", "author/team/recipe", "--text", "Local recipe")
	choices, err := cli.ConfigChoices(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range choices {
		choices[i].Selected = c.Explicit && strings.Contains(c.Label, "Detach correction")
	}
	selected := cli.SelectedConfig(choices)
	grants, err := filepath.Glob(filepath.Join(home, ".local/state/cairn/modules/*/author/team.json"))
	if err != nil || len(grants) != 1 || len(selected.Corrections) != 1 {
		t.Fatal("expected a single correction and grant", err)
	}
	grant := grants[0]
	target := filepath.Join(t.TempDir(), "copy")
	if err = os.Rename(grant, grant+".away"); err != nil {
		t.Fatal(err)
	}
	if _, err = cli.PrepareConfigExport(
		t.Context(),
		switchStore,
		target,
		selected,
	); !errors.Is(
		err,
		cli.ErrExportSelectionChanged,
	) {
		t.Fatal("missing grant did not invalidate the selection", err)
	}
	if err = os.Mkdir(grant, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err = cli.PrepareConfigExport(
		t.Context(),
		switchStore,
		target,
		selected,
	); err == nil ||
		errors.Is(err, cli.ErrExportSelectionChanged) {
		t.Fatal("read failure invalidated the selection", err)
	}
	if err = os.Remove(grant); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(grant+".away", grant); err != nil {
		t.Fatal(err)
	}
	plan, err := cli.PrepareConfigExport(t.Context(), switchStore, target, selected)
	if err != nil {
		t.Fatal("failed to retry the same correction", err)
	}
	approvedSource(t, "module", "correct", "author/team/recipe", "--text", "Another recipe")
	if err = plan.Apply(t.Context()); !errors.Is(err, cli.ErrExportSelectionChanged) {
		t.Fatal("edited correction did not invalidate the reviewed export", err)
	}
}
