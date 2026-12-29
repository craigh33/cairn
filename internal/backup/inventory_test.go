package backup_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
)

func TestPinnedExport(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const data = `{"version":2,"entries":[],"plugins":[{"id":"team","repo":"team/demo","modules":[{"id":"one","enabled":true},{"id":"two","enabled":true}]}]}`
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	ref := strings.Repeat("a", 40)
	s := backup.Selection{References: true, Pin: true, Accepted: map[string]string{"team/one": ref}}
	if _, err := backup.Build(t.Context(), prefs, s, nil); err == nil {
		t.Fatal("pinned a missing revision")
	}
	s.Accepted["team/two"] = strings.Repeat("b", 40)
	if _, err := backup.Build(t.Context(), prefs, s, nil); err == nil {
		t.Fatal("collapsed distinct accepted commits")
	}
	s.Accepted["team/two"] = ref
	got, err := backup.Build(t.Context(), prefs, s, nil)
	if err != nil || len(got.Files) != 1 || !bytes.Contains(got.Files[0].Data, []byte(ref)) {
		t.Fatal(got, err)
	}
}

func TestSharedExport(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	data := `{"version":2,"entries":[],"plugins":[{"id":"team","repo":"acme/docs","modules":[{"id":"rules","enabled":true}]},{"id":"private","repo":"git@internal.example:company/hidden","modules":[{"id":"rules","enabled":true}]}]}`
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	for _, selection := range []backup.Selection{
		{Share: true, References: true}, {Share: true, All: true}, {Share: true, Modules: []string{"team/rules"}, Private: []string{"note"}},
	} {
		if _, err := backup.Build(t.Context(), prefs, selection, nil); err == nil {
			t.Fatal("included unreviewed content")
		}
	}
	ref := strings.Repeat("a", 40)
	choice := backup.Selection{
		Share:    true,
		Modules:  []string{"team/rules"},
		Accepted: map[string]string{"team/rules": ref},
	}
	output, err := backup.Build(t.Context(), prefs, choice, nil)
	if err != nil || len(output.Files) != 1 || len(output.References) != 1 ||
		strings.Contains(output.Summary(), "internal.example") ||
		strings.Contains(string(output.Files[0].Data), "private") ||
		!strings.Contains(output.Summary(), "confidential") {
		t.Fatal(output, err)
	}
}

func TestExportRetirements(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const data = `{"version":1,"entries":[],"retired":[{"id":"old","scope_id":"0123456789abcdef01234567","revision":1,"fingerprints":["0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"]}]}`
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	for _, s := range []backup.Selection{{All: true}, {Local: true}, {}} {
		got, err := backup.Build(t.Context(), prefs, s, nil)
		if err != nil || len(got.Files) != 1 || bytes.Contains(got.Files[0].Data, []byte("retired")) != s.All {
			t.Fatal(got, err)
		}
	}
}

func TestExportProjects(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const data = `{"version":1,"entries":[],"projects":[{"project":"garden","remote":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	for _, s := range []backup.Selection{{All: true}, {Local: true}, {}} {
		got, err := backup.Build(t.Context(), prefs, s, nil)
		if err != nil || len(got.Files) != 1 || bytes.Contains(got.Files[0].Data, []byte("garden")) != s.All {
			t.Fatal(got, err)
		}
	}
}

const exportedRule = "version=1\nproject='garden'\n[[rules]]\nsource='cursor'\ntext='Check formatting'\n"

func TestExportPreferences(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const name = "projects/garden/preferences.toml"
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(`{"version":1,"entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(exportedRule+"# Private comment"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	out, err := backup.Build(t.Context(), prefs, backup.Selection{All: true}, nil)
	if err != nil || len(out.Files) != 2 || out.Files[0].Path != name {
		t.Fatal(out, err)
	}
	summary := out.Summary()
	if !strings.Contains(summary, "inactive") || !strings.Contains(summary, name) ||
		strings.Contains(summary, "Check formatting") {
		t.Fatal(summary)
	}
	if data := out.Files[0].Data; !bytes.Contains(data, []byte("Check formatting")) ||
		bytes.Contains(data, []byte("Private comment")) {
		t.Fatal("unexpected preference content")
	}
	for _, selection := range []backup.Selection{{}, {Settings: true}, {Local: true}} {
		partial, issue := backup.Build(t.Context(), prefs, selection, nil)
		if issue != nil || len(partial.Files) != 1 || !strings.Contains(partial.Summary(), "--all") {
			t.Fatal(partial, issue)
		}
	}
}

func TestExportPreferencePath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const name = "projects/garden/preferences.toml"
	const manifest = `{"version":1,"entries":[{
		"id":"plan","kind":"note","scope":{"project":"garden"},"source":{"tool":"cairn","format":"markdown"},
		"path":"projects/garden/preferences.toml","revision":1,"updated":"2026-12-12T00:00:00Z"
	}]}`
	if err := os.MkdirAll(filepath.Join(root, "projects/garden"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("Ordinary note"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	ctx := t.Context()
	files, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil || len(files.Files) != 2 || files.Files[0].Path != name ||
		string(files.Files[0].Data) != "Ordinary note" {
		t.Fatal(files, err)
	}
	b := remote(t, true)
	p, err := backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err != nil {
		t.Fatal(err)
	}
	restored, tip, err := backup.Restore(ctx, b, b.Branch)
	if err != nil || restored.Digest() != files.Digest() {
		t.Fatal("changed the manifest note during restore", err)
	}
	if p, err = backup.Preview(ctx, b, restored); err != nil || !p.Empty() {
		t.Fatal("changed the manifest note on repeat backup", p, err)
	}
	if next, pushErr := backup.Publish(ctx, b, restored, p.Approval, false, nil); pushErr != nil || next != tip {
		t.Fatal("duplicated the restored backup", pushErr)
	}
}

func TestExportInvalidPreferences(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	prefs := config.Settings{Config: config.Config{Root: root}}
	file := filepath.Join(root, "projects", "garden", "preferences.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(`{"version":1,"entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		exportedRule + "targets=['codex']", strings.Replace(exportedRule, "garden", "cedar", 1), strings.Repeat(" ", 65537),
	} {
		if err := os.WriteFile(file, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := backup.Build(t.Context(), prefs, backup.Selection{All: true}, nil); err == nil {
			t.Fatal("copied an invalid preference file")
		}
	}
}

func TestExportExclusions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const data = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	if err := os.MkdirAll(filepath.Join(root, "personal/notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	for name, body := range map[string]string{"a.md": "token=SYNTHETIC", "b.md": "SQLite format 3\x00", "c.sqlite": "db", "profile.toml": "private"} {
		raw := strings.ReplaceAll(data, "a.md", name)
		if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "personal/notes", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := backup.Build(t.Context(), prefs, backup.Selection{All: true}, nil); err == nil {
			t.Fatal("accepted", name)
		}
		if out, err := backup.Build(t.Context(), prefs, backup.Selection{}, nil); err != nil || len(out.Files) != 1 {
			t.Fatal("failed blank selection", err)
		}
	}
}

func TestExportNestedEntry(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const manifest = `{"version":1,"entries":[
		{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":1,"updated":"2026-12-12T00:00:00Z"},
		{"id":"note","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/skills/cedar/note.md","revision":1,"updated":"2026-12-12T00:00:00Z"}
	]}`
	if err := os.MkdirAll(filepath.Join(root, "personal/skills/cedar"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"cairn.json":                     manifest,
		"personal/skills/cedar/SKILL.md": "---\nname: cedar\ndescription: Cedar guide\n---\nGuide",
		"personal/skills/cedar/note.md":  "Separate note",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prefs := config.Settings{Config: config.Config{Root: root}}
	if _, err := backup.Build(t.Context(), prefs, backup.Selection{Entries: []string{"cedar"}}, nil); err == nil {
		t.Fatal("exported an unselected note as a skill asset")
	}
	got, err := backup.Build(t.Context(), prefs, backup.Selection{Entries: []string{"note"}}, nil)
	if err != nil || len(got.Files) != 2 || string(got.Files[0].Data) != "Separate note" {
		t.Fatal("could not export just the note", err)
	}
}
