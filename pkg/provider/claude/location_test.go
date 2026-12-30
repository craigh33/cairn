package claude_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/pkg/provider/claude"
)

func testProject(t *testing.T) (string, string, string) {
	t.Helper()
	const project = "tiny.test_Topic-j j"
	base, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Allow ten digits for MkdirTemp's suffix within Claude's 200-byte ASCII key.
	if len(filepath.Join(base, "cairn-0000000000", project)) > 200 ||
		!regexp.MustCompile(`^[ -~]+$`).MatchString(base) {
		base = "/tmp"
		if runtime.GOOS == "windows" {
			base = filepath.Join(os.Getenv("SystemRoot"), "Temp")
		}
	}
	dir, err := os.MkdirTemp(base, "cairn-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	home, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(home, project)
	put(t, repo, ".git/HEAD", "ref: refs/heads/main")
	// The prefix varies by temp directory. The final segment was observed with Claude 2.1.346.
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(home, "-") + "-tiny-test-Topic-j-j"
	root := filepath.Join(home, ".claude", "projects", key, "memory")
	put(t, root, "linked.md", "Use Go.")
	return home, repo, root
}

func TestTopicRoot(t *testing.T) {
	t.Parallel()
	home, repo, memory := testProject(t)
	p := claude.New(repo)
	if dir, err := p.TopicRoot(home, ""); err != nil || dir != memory {
		t.Fatalf("default directory %q, %v", dir, err)
	}
	put(t, memory, "MEMORY.md", "[one](linked.md)\n[twice](./linked.md)\n[missing](missing.md)")
	put(t, memory, "free.md", "another topic")
	put(t, memory, "transcript.jsonl", "skip this")
	put(t, memory, "child/more.md", "ignore")
	items, warnings, err := claude.New(memory).Topics(t.Context(), "demo")
	if err != nil || len(items) != 2 || len(warnings) != 1 || items[1].Extensions["claude.index"] != "linked" ||
		len(items[0].Warnings) != 1 {
		t.Fatal(items, warnings, err)
	}
	if err := os.Remove(filepath.Join(memory, "MEMORY.md")); err != nil {
		t.Fatal(err)
	}
	fresh, warnings, err := claude.New(memory).Topics(t.Context(), "demo")
	if err != nil || len(fresh) != 2 || len(warnings) != 1 || fresh[1].ID != items[1].ID {
		t.Fatal("missing index changed candidate identity")
	}
}

func TestTopicOverrides(t *testing.T) {
	t.Parallel()
	home, repo, _ := testProject(t)
	config := filepath.Join(home, "custom")
	shared := filepath.Join(config, "projects", "shared-project", "memory")
	put(t, shared, "topic.md", "original")
	p := claude.New(repo).WithConfigDir(config)
	if dir, err := p.TopicRoot(home, "shared-project"); err != nil || dir != shared {
		t.Fatalf("custom folder %q, %v", dir, err)
	}
	if dir, err := p.TopicRoot(home, "../shared-project"); err != nil || dir != "" {
		t.Fatal("accepted unsafe name")
	}
	put(t, config, "settings.json", `{"autoMemoryDirectory":"~/alternate"}`)
	put(t, home, "alternate/topic.md", "custom")
	if dir, err := p.TopicRoot(home, "shared-project"); err != nil || dir != filepath.Join(home, "alternate") {
		t.Fatal("user override missing")
	}
	put(t, repo, ".claude/settings.local.json", `{"autoMemoryDirectory":"~/unknown"}`)
	if dir, err := p.TopicRoot(home, "shared-project"); err != nil || dir != "" {
		t.Fatal("accepted an ambiguous project mapping")
	}
}

func TestSharedWorktree(t *testing.T) {
	t.Parallel()
	home, repo, memory := testProject(t)
	worktree := filepath.Join(home, "feature")
	record := filepath.Join(repo, ".git", "worktrees", "feature")
	put(t, worktree, ".git", "gitdir: "+record+"\n")
	put(t, record, "commondir", "../..\n")
	p := claude.New(worktree)
	if dir, err := p.TopicRoot(home, ""); err != nil || dir != "" {
		t.Fatal("trusted unverified pointer")
	}
	put(t, record, "gitdir", filepath.Join(worktree, ".git")+"\n")
	if dir, err := p.TopicRoot(home, ""); err != nil || dir != memory {
		t.Fatalf("shared root %q, %v", dir, err)
	}
}

func TestTopicRootAlias(t *testing.T) {
	t.Parallel()
	home, repo, memory := testProject(t)
	keyDir := filepath.Dir(memory)
	moved := filepath.Join(home, "unrelated")
	if err := os.Rename(keyDir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, keyDir); err != nil {
		t.Skip("symlink unavailable")
	}
	if dir, err := claude.New(repo).TopicRoot(home, ""); err != nil || dir != "" {
		t.Fatal("followed parent link")
	}
	if _, _, err := claude.New(memory).Topics(t.Context(), "demo"); err == nil {
		t.Fatal("read a topic through a linked parent")
	}
}
