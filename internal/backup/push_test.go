package backup_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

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
	first, err := backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if git(t, b.Remote, "rev-parse", "main") != base || git(t, b.Remote, "show", "working:.tmux.conf") != "keep" {
		t.Fatal("changed base or unrelated content")
	}
	if git(t, dir, "status", "--porcelain") != before {
		t.Fatal("changed staged or untracked files")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err == nil {
		t.Fatal("accepted stale branch preview")
	}
	again, err := backup.Preview(ctx, b, files)
	if err != nil || !again.Empty() {
		t.Fatal("not a no-op", again, err)
	}
	same, err := backup.Publish(ctx, b, files, again.Approval, false, nil)
	if err != nil || first != same {
		t.Fatal("duplicated commit", err)
	}
}

func TestPublishPreferencePath(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	b := remote(t, true)
	note := models.Entry{
		ID:       "plan",
		Kind:     models.Note,
		Scope:    models.Scope{Project: "garden"},
		Source:   models.Origin{Tool: "cairn", Format: "markdown"},
		Path:     "projects/garden/preferences.toml",
		Revision: 1,
		Updated:  time.Now().UTC(),
	}
	raw, err := json.MarshalIndent(models.Manifest{Version: 1, Entries: []models.Entry{note}}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	files := backup.Inventory{Files: []models.File{
		{Path: note.Path, Data: []byte("Ordinary note")},
		{Path: "cairn.json", Data: append(raw, '\n')},
	}}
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

func TestRestore(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	b := remote(t, false)
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	p, err := backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	head, err := backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = backup.Restore(ctx, b, b.Base); err == nil {
		t.Fatal("restored the working branch for a missing base")
	}
	base := git(t, b.Remote, "commit-tree", "working^{tree}", "-p", head, "-m", "merged")
	git(t, b.Remote, "update-ref", "refs/heads/main", base)
	git(t, b.Remote, "update-ref", "refs/heads/unrelated", base)
	if _, _, err = backup.Restore(ctx, b, "unrelated"); err == nil {
		t.Fatal("accepted a branch outside the binding")
	}
	for branch, expected := range map[string]string{b.Base: base, b.Branch: head} {
		inventory, commit, restoreErr := backup.Restore(ctx, b, branch)
		if restoreErr != nil || commit != expected || len(inventory.Files) != 1 ||
			inventory.Files[0].Path != "cairn.json" {
			t.Fatal(branch, commit, restoreErr)
		}
	}
}

func TestPublishAddress(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stand-in SSH client")
	}
	b := remote(t, true)
	git(t, b.Remote, "branch", b.Branch, b.Base)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_REMOTE", b.Remote)
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(backupSSH), 0o700); err != nil {
		t.Fatal(err)
	}
	b.Remote = "git@example.invalid:fixture/dotfiles.git"
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	config := filepath.Join(home, ".gitconfig")
	const prefix = `[url "git@example.invalid:private/"]
`
	const rewrite = prefix + "pushInsteadOf = git@example.invalid:fixture/\n"
	for _, review := range []bool{false, true} {
		b.Review = review
		if err := os.WriteFile(config, []byte(prefix+"insteadOf = git@example.invalid:other/\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := backup.Preview(t.Context(), b, files)
		if err != nil {
			t.Fatal("unrelated rewrite", err)
		}
		_, err = backup.Publish(t.Context(), b, files, p.Approval, false, func() error {
			return os.WriteFile(config, []byte(rewrite), 0o600)
		})
		if err == nil || !strings.Contains(err.Error(), "Git URL") {
			t.Fatal("ignored a changed push destination", err)
		}
		if _, err = backup.Preview(t.Context(), b, files); err == nil || !strings.Contains(err.Error(), "Git URL") ||
			strings.Contains(err.Error(), "private") {
			t.Fatal("preview accepted a changed destination or disclosed it", err)
		}
	}
	calls, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil || strings.Contains(string(calls), "write") {
		t.Fatal("attempted a push to the rewritten destination", err)
	}
}

func TestPublishConcurrent(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	ctx := t.Context()
	dir := filepath.Dir(b.Remote)
	base := git(t, b.Remote, "rev-parse", "main")
	git(t, dir, "rm", "--cached", ".tmux.conf")
	before := git(t, dir, "status", "--porcelain")
	parent := base
	// Compete to create the branch, advance it directly and update a pull request.
	for _, round := range []struct {
		review bool
		themes [2]string
	}{
		{false, [2]string{"ocean", "heather"}},
		{false, [2]string{"plain", "auto"}},
		{true, [2]string{"ocean", "heather"}},
	} {
		b.Review = round.review
		var clients [2]struct {
			files            backup.Inventory
			approval, commit string
			err              error
		}
		for i, theme := range round.themes {
			files := backup.Inventory{Files: []models.File{
				{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)},
				{Path: "settings.toml", Data: []byte("version = 1\ntheme = '" + theme + "'\n")},
			}}
			p, err := backup.Preview(ctx, b, files)
			if err != nil {
				t.Fatal(err)
			}
			clients[i].files, clients[i].approval = files, p.Approval
		}
		var group sync.WaitGroup
		start := make(chan struct{})
		for i := range clients {
			c := &clients[i]
			group.Go(func() {
				<-start
				c.commit, c.err = backup.Publish(ctx, b, c.files, c.approval, false, nil)
			})
		}
		close(start)
		group.Wait()
		winner, loser := clients[0], clients[1]
		if winner.err != nil {
			winner, loser = loser, winner
		}
		if winner.err != nil || loser.err == nil || git(t, b.Remote, "rev-parse", b.Branch) != winner.commit ||
			git(t, b.Remote, "rev-parse", b.Branch+"^") != parent {
			t.Fatal("expected one approved child", winner.err, loser.err)
		}
		if _, err := backup.Publish(ctx, b, loser.files, loser.approval, false, nil); err == nil {
			t.Fatal("accepted stale approval")
		}
		if p, err := backup.Preview(ctx, b, winner.files); err != nil || !p.Empty() {
			t.Fatal("expected a clean retry", err)
		}
		parent = winner.commit
	}
	if git(t, b.Remote, "rev-parse", "main") != base || git(t, b.Remote, "show", "working:.tmux.conf") != "keep" ||
		git(t, dir, "status", "--porcelain") != before {
		t.Fatal("changed base, unrelated files or index")
	}
}

func TestPublishReview(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	b.Folder = "profiles/.cairn"
	base := git(t, b.Remote, "rev-parse", "main")
	git(t, b.Remote, "update-ref", "refs/heads/working", base)
	ctx := t.Context()
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	direct, err := backup.Preview(ctx, b, files)
	if err != nil || direct.Diff != nil {
		t.Fatal(direct, err)
	}
	b.Review = true
	p, err := backup.Preview(ctx, b, files)
	if err != nil || p.Tips.Head != base || p.Diff == nil || !slices.Equal(p.Diff.Added, []string{"cairn.json"}) {
		t.Fatal("equal tips", p, err)
	}
	if _, err = backup.Publish(ctx, b, files, direct.Approval, false, nil); err == nil {
		t.Fatal("reused direct approval")
	}
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil || git(t, b.Remote, "rev-parse", "working^") != base {
		t.Fatal(err)
	}
	files.Files = append(files.Files, models.File{Path: "settings.toml", Data: []byte("version = 1\n")})
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Added, []string{"settings.toml"}) ||
		p.Diff == nil || !slices.Equal(p.Diff.Added, []string{"cairn.json", "settings.toml"}) {
		t.Fatal("incomplete pull request", p, err)
	}
	first := b.Published
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil || git(t, b.Remote, "rev-parse", "working^") != first {
		t.Fatal("lost previous commit", err)
	}
	files.Files = files.Files[:1]
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Removed, []string{"settings.toml"}) ||
		p.Diff == nil || len(p.Diff.Removed) != 0 || !slices.Equal(p.Diff.Added, []string{"cairn.json"}) {
		t.Fatal("incremental removal", p, err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err == nil {
		t.Fatal("removed without incremental consent")
	}
}

func TestPublishReviewRemovals(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	b.Review = true
	ctx := t.Context()
	dir := filepath.Dir(b.Remote)
	files := backup.Inventory{Files: []models.File{
		{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)},
		{Path: "settings.toml", Data: []byte("version = 1\n")},
	}}
	if err := os.Mkdir(filepath.Join(dir, b.Folder), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range files.Files {
		if err := os.WriteFile(filepath.Join(dir, b.Folder, f.Path), f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", b.Folder)
	git(t, dir, "commit", "-m", "portable base")
	git(t, dir, "push", b.Remote, "main")
	p, err := backup.Preview(ctx, b, files)
	if err != nil || !p.Empty() || p.Diff == nil || !p.Diff.Empty() {
		t.Fatal("identical files", p, err)
	}
	head, err := backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil || head != "" || git(t, b.Remote, "branch", "--list", "working") != "" {
		t.Fatal("created empty branch", head, err)
	}
	files.Files = files.Files[:1]
	p, err = backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !p.Empty() || p.Diff == nil || !slices.Equal(p.Diff.Removed, []string{"settings.toml"}) {
		t.Fatal("previous removal hidden", p, err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err == nil {
		t.Fatal("approved a pull request removal without consent")
	}
	if head, err = backup.Publish(ctx, b, files, p.Approval, true, nil); err != nil || head != b.Published {
		t.Fatal("repeated removal", head, err)
	}
}

func TestPreviewRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a stand-in SSH client")
	}
	b := remote(t, true)
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	failure, err := exec.LookPath("false")
	if err != nil {
		t.Skip("requires false")
	}
	if err = os.Symlink(failure, filepath.Join(dir, "ssh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	denied := b
	denied.Remote = "git@example.invalid:me/dotfiles.git"
	if _, err = backup.Preview(
		t.Context(),
		denied,
		files,
	); err == nil ||
		!strings.Contains(err.Error(), "check Git access") {
		t.Fatal("missing recovery instructions", err)
	}
	p, err := backup.Preview(t.Context(), b, files)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(b.Remote)
	git(t, root, "commit", "--allow-empty", "-m", "another client")
	git(t, root, "push", b.Remote, "main")
	if _, err = backup.Publish(t.Context(), b, files, p.Approval, false, nil); err == nil {
		t.Fatal("published after base moved")
	}
}

func TestPublishRemovals(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	ctx := t.Context()
	dir := filepath.Dir(b.Remote)
	const sibling = ".cairn/projects/garden/other.toml"
	id := git(t, dir, "rev-parse", "main:.tmux.conf")
	git(t, dir, "update-index", "--add", "--cacheinfo", "100644,"+id+","+sibling)
	git(t, dir, "commit", "-m", "existing project file")
	git(t, dir, "push", b.Remote, "main")
	const preference = "projects/garden/preferences.toml"
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	files := backup.Inventory{
		Files: []models.File{
			{Path: "cairn.json", Data: []byte(manifest)},
			{Path: "personal/notes/a.md", Data: []byte("keep")},
			{Path: preference, Data: []byte("version=1\nproject='garden'\nrules=[]\n")},
		},
	}
	p, err := backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	files.Files = []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Removed, []string{"personal/notes/a.md", preference}) {
		t.Fatal(p, err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false, nil); err == nil {
		t.Fatal("removed without review")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, true, nil); err != nil {
		t.Fatal(err)
	}
	if got := git(t, b.Remote, "show", b.Branch+":"+sibling); got != "keep" {
		t.Fatal("changed the unrelated project file")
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
	commit, err := backup.Publish(t.Context(), b, files, preview.Approval, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	restored, tip, err := backup.Restore(t.Context(), b, b.Branch)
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
		{Path: "projects/garden/preferences.toml", Data: []byte("version=1\nproject='garden'\nrules=[]\n")},
	}}
	for _, name := range []string{
		".CAIRN/cairn.json",
		".cairn/personal/skills/Cedar/draft.md",
		".cairn/personal/notes/A.md",
		".cairn/personal/notes/a.md/draft.md",
		".cairn/personal/notes",
		".cairn/projects/garden/Preferences.toml",
		".cairn/projects/garden/preferences.toml/draft.md",
		".cairn/projects/Garden",
		".cairn/projects/other/preferences.toml",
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
			if got := git(t, b.Remote, "show", "main:"+name); got != "unrelated" {
				t.Fatal("changed the existing file", name)
			}
		})
	}
}
