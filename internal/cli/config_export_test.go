package cli_test

import (
	"bytes"
	"encoding/json"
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
	if !strings.Contains(review, p.Repo) {
		t.Fatal(review)
	}
	var got models.Manifest
	raw, err := os.ReadFile(filepath.Join(target, "cairn.json"))
	if err != nil || json.Unmarshal(raw, &got) != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	subset := t.TempDir()
	runProject(t, 0, "config", "export", subset, "--module", "team/two", "--apply")
	raw, err = os.ReadFile(filepath.Join(subset, "cairn.json"))
	if err != nil || bytes.Contains(raw, []byte("one")) || !bytes.Contains(raw, []byte("two")) {
		t.Fatal(string(raw), err)
	}
	checkFile(t, filepath.Join(home, ".cairn/cairn.json"), string(data))
}
