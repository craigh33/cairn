package claude

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// TopicRoot resolves a single Claude memory location for the selected repository.
// home and projectDirName come from the user profile, never repository settings.
// An empty result means that the user needs to choose a directory explicitly.
func (p Provider) TopicRoot(home, projectDirName string) (string, error) {
	if !filepath.IsAbs(home) || p.root == "" {
		return "", nil
	}
	repo, err := filepath.Abs(p.root)
	if err != nil {
		return "", errors.New("cannot resolve repository")
	}
	repo, err = filepath.EvalSymlinks(repo)
	if err != nil {
		return "", errors.New("cannot resolve repository")
	}
	if !safeDirectory(repo) || ambiguousSettings(repo) {
		return "", nil
	}
	config := p.config
	if config == "" {
		config = filepath.Join(home, ".claude")
	}
	if !filepath.IsAbs(config) || !safeDirectory(config) || inside(repo, config) {
		return "", nil
	}
	override, err := memorySetting(config, home)
	if err != nil {
		return "", err
	}
	if override != "" {
		if inside(repo, override) || !safeDirectory(override) || filepath.Dir(override) == override ||
			filepath.Clean(override) == filepath.Clean(home) {
			return "", nil
		}
		return override, nil
	}
	name := projectDirName
	if name == "" {
		name = projectKey(repo)
	} else if p.config == "" || !models.ValidName(name) {
		return "", nil
	}
	if name == "" {
		return "", nil
	}
	dir := filepath.Join(config, "projects", name, "memory")
	if !safeDirectory(dir) {
		return "", nil
	}
	return dir, nil
}

func inside(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && filepath.IsLocal(rel)
}

func memorySetting(config, home string) (string, error) {
	data, exists, err := filesystem.NewPlan(config).Read("settings.json")
	if err != nil || !exists {
		return "", err
	}
	var settings struct {
		Root string `json:"autoMemoryDirectory"`
	}
	if json.Unmarshal(data, &settings) != nil {
		return "", errors.New("check Claude user settings or select a memory directory")
	}
	dir := settings.Root
	if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(home, dir[2:])
	}
	if dir != "" && !filepath.IsAbs(dir) {
		return "", errors.New("the Claude memory override must be an absolute path")
	}
	if dir != "" {
		dir = filepath.Clean(dir)
	}
	return dir, nil
}

// A project memory override requires a user decision, even when a default
// store still exists. Never resolve or open the location named in the project.
func ambiguousSettings(repo string) bool {
	plan := filesystem.NewPlan(repo)
	for _, name := range []string{".claude/settings.json", ".claude/settings.local.json"} {
		data, exists, err := plan.Read(name)
		if err != nil {
			return true
		}
		var fields map[string]json.RawMessage
		if exists && (json.Unmarshal(data, &fields) != nil || fields["autoMemoryDirectory"] != nil) {
			return true
		}
	}
	return false
}

// Reject linked parents before examining their children.
func safeDirectory(dir string) bool {
	return checkDirectory(dir) == nil
}

func checkDirectory(dir string) error {
	dir = filepath.Clean(dir)
	if runtime.GOOS == "darwin" && (dir == "/tmp" || dir == "/var") {
		dir = "/private" + dir
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := checkDirectory(parent); err != nil {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected an unlinked directory")
	}
	return nil
}

func projectKey(repo string) string {
	marker := filepath.Join(repo, ".git")
	info, err := os.Lstat(marker)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		repo = worktreeRoot(marker)
		if repo == "" {
			return ""
		}
	}
	// Longer keys have a client-specific digest. Do not guess or search by prefix.
	const maxKey = 200
	if len(repo) > maxKey || !regexp.MustCompile(`^[ -~]+$`).MatchString(repo) {
		return ""
	}
	return regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
}

// Linked worktrees point at <main>/.git/worktrees/<id>. Require the
// reciprocal gitdir link and standard commondir before using that identity.
func worktreeRoot(marker string) string {
	entry, ok := strings.CutPrefix(readMarker(marker), "gitdir: ")
	if !ok || !filepath.IsAbs(entry) || entry != filepath.Clean(entry) {
		return ""
	}
	worktrees := filepath.Dir(entry)
	git := filepath.Dir(worktrees)
	if filepath.Base(worktrees) != "worktrees" || filepath.Base(git) != ".git" || !safeDirectory(entry) {
		return ""
	}
	if filepath.ToSlash(readMarker(filepath.Join(entry, "commondir"))) != "../.." ||
		readMarker(filepath.Join(entry, "gitdir")) != marker {
		return ""
	}
	return filepath.Dir(git)
}

func readMarker(file string) string {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	const maxMarker = 4096
	data, err := io.ReadAll(io.LimitReader(f, maxMarker+1))
	if err != nil || len(data) > maxMarker {
		return ""
	}
	return strings.TrimRight(string(data), "\r\n")
}
