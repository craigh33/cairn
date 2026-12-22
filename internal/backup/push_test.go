package backup_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPublish(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	dir := filepath.Dir(b.Remote)
	for _, name := range []string{".tmux.conf", ".zshrc"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("pending"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", ".tmux.conf")
	before := git(t, dir, "status", "--porcelain")
	ctx := t.Context()
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	base := git(t, b.Remote, "rev-parse", "main")
	p, err := backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Added, []string{"cairn.json"}) {
		t.Fatal("preview", p, err)
	}
	first, err := backup.Publish(ctx, b, files, p.Approval, false)
	if err != nil {
		t.Fatal(err)
	}
	if git(t, b.Remote, "rev-parse", "main") != base || git(t, b.Remote, "show", "working:.tmux.conf") != "keep" {
		t.Fatal("changed base or unrelated content")
	}
	if git(t, dir, "status", "--porcelain") != before {
		t.Fatal("changed staged or untracked files")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false); err == nil {
		t.Fatal("accepted stale branch preview")
	}
	again, err := backup.Preview(ctx, b, files)
	if err != nil || !again.Empty() {
		t.Fatal("not a no-op", again, err)
	}
	same, err := backup.Publish(ctx, b, files, again.Approval, false)
	if err != nil || first != same {
		t.Fatal("duplicated commit", err)
	}
}

func TestPublishRemovals(t *testing.T) {
	t.Parallel()
	b := remote(t, false)
	ctx := t.Context()
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	files := backup.Inventory{
		Files: []models.File{
			{Path: "cairn.json", Data: []byte(manifest)},
			{Path: "personal/notes/a.md", Data: []byte("keep")},
		},
	}
	p, err := backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, false)
	if err != nil {
		t.Fatal(err)
	}
	files.Files = []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Removed, []string{"personal/notes/a.md"}) {
		t.Fatal(p, err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false); err == nil {
		t.Fatal("removed without review")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, true); err != nil {
		t.Fatal(err)
	}
	if _, err = backup.Preview(ctx, b, files); err == nil {
		t.Fatal("overwrote competing branch update")
	}
}

func TestPublishSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	b := remote(t, true)
	dir := filepath.Dir(b.Remote)
	const skill = "personal/skills/cedar"
	folder := filepath.Join(dir, b.Folder, skill)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "draft.md"), []byte("unrelated draft"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".cairn")
	git(t, dir, "commit", "-m", "unrelated draft")
	git(t, dir, "push", b.Remote, "main")
	const manifest = `{"version":1,"entries":[{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	files := backup.Inventory{Files: []models.File{
		{Path: "cairn.json", Data: []byte(manifest)},
		{Path: skill + "/SKILL.md", Data: []byte("---\nname: cedar\ndescription: Cedar guide\n---\nGuide")},
		{Path: skill + "/scripts/example", Data: []byte("inert fixture"), Executable: true},
	}}
	if _, err := backup.Preview(t.Context(), b, files); err == nil {
		t.Fatal("adopted an unrelated remote file as a skill asset")
	}
	git(t, dir, "mv", ".cairn/"+skill+"/draft.md", ".cairn/draft.md")
	git(t, dir, "commit", "-m", "move draft outside the skill")
	git(t, dir, "push", b.Remote, "main")
	preview, err := backup.Preview(t.Context(), b, files)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := backup.Publish(t.Context(), b, files, preview.Approval, false)
	if err != nil {
		t.Fatal(err)
	}
	restored, tip, err := backup.Restore(t.Context(), b)
	if err != nil || tip != commit || len(restored.Files) != len(files.Files) {
		t.Fatal("incorrect restored inventory", tip, err)
	}
	asset := restored.Files[1]
	if asset.Path != skill+"/scripts/example" || string(asset.Data) != "inert fixture" ||
		runtime.GOOS != "windows" && !asset.Executable {
		t.Fatal("changed skill asset")
	}
	if git(t, b.Remote, "show", "working:.cairn/draft.md") != "unrelated draft" {
		t.Fatal("changed the unrelated remote file")
	}
}

func TestPreviewLargeFile(t *testing.T) {
	t.Parallel()
	b := remote(t, false)
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	const size = gittransport.MaxOutput + 1
	files := backup.Inventory{Files: []models.File{
		{Path: "cairn.json", Data: []byte(manifest)},
		{Path: "personal/notes/a.md", Data: make([]byte, size)},
	}}
	if _, err := backup.Preview(t.Context(), b, files); err == nil {
		t.Fatal("accepted a backup larger than restore can read")
	}
}

func TestPreviewLargeBackup(t *testing.T) {
	t.Parallel()
	b := remote(t, false)
	var files backup.Inventory
	data := make([]byte, gittransport.MaxOutput)
	var entries []string
	for i := range gittransport.MaxTransfer / gittransport.MaxOutput {
		id := strconv.Itoa(i)
		name := "personal/notes/" + id + ".md"
		entries = append(
			entries,
			`{"id":"`+id+`","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"`+name+`","revision":1,"updated":"2026-12-12T00:00:00Z"}`,
		)
		files.Files = append(files.Files, models.File{Path: name, Data: data})
	}
	manifest := `{"version":1,"entries":[` + strings.Join(entries, ",") + `]}`
	files.Files = append(files.Files, models.File{Path: "cairn.json", Data: []byte(manifest)})
	if _, err := backup.Preview(t.Context(), b, files); err == nil || !strings.Contains(err.Error(), "restore limits") {
		t.Fatal("expected the manifest to exceed the total restore limit", err)
	}
}

func TestPreviewConflictingPaths(t *testing.T) {
	t.Parallel()
	const manifest = `{"version":1,"entries":[
		{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":1,"updated":"2026-12-12T00:00:00Z"},
		{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}
	]}`
	files := backup.Inventory{Files: []models.File{
		{Path: "cairn.json", Data: []byte(manifest)},
		{
			Path: "personal/skills/cedar/SKILL.md",
			Data: []byte("---\nname: cedar\ndescription: Cedar guide\n---\nGuide"),
		},
		{Path: "personal/notes/a.md", Data: []byte("note")},
	}}
	for _, name := range []string{
		".CAIRN/cairn.json",
		".cairn/personal/skills/Cedar/draft.md",
		".cairn/personal/notes/A.md",
		".cairn/personal/notes/a.md/draft.md",
		".cairn/personal/notes",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := remote(t, true)
			dir := filepath.Dir(b.Remote)
			target := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("unrelated"), 0o600); err != nil {
				t.Fatal(err)
			}
			git(t, dir, "add", name)
			git(t, dir, "commit", "-m", "existing file")
			git(t, dir, "push", b.Remote, "main")
			if _, err := backup.Preview(t.Context(), b, files); err == nil {
				t.Fatal("accepted a collision with", name)
			}
		})
	}
}
