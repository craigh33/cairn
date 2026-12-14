// Package discovery reports local agent signals without reading agent content.
package discovery

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	installed    = "installed"
	configured   = "configured"
	unavailable  = "unavailable"
	denied       = "access denied"
	absent       = "not detected"
	sharedDoc    = "AGENTS.md"
	sharedSkills = ".agents/skills/"
	claude       = "claude"
	codex        = "codex"
	cursor       = "cursor"
	kiro         = "kiro"
	antigravity  = "antigravity"
)

// Provider describes hints and supported readers for one scope, never content counts.
type Provider struct {
	Tool         string `json:"tool"`
	Scope        string `json:"scope"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
	Installed    bool   `json:"installed"`
	Configured   bool   `json:"configured"`
	Shared       bool   `json:"shared"`
	NeedsProject bool   `json:"needs_project"`
	Memory       string `json:"memory"`
	Instructions bool   `json:"instructions"`
	Rules        bool   `json:"rules"`
	Skills       bool   `json:"skills"`
}

// Locations binds detection to one user home or a single selected repository.
type Locations struct {
	Home, Repo, ClaudeHome, CodexHome string
}

// Detect checks fixed markers for enabled tools in preference order.
// It never launches a client, walks a directory or opens a marker.
func (l Locations) Detect(ctx context.Context, enabled []string) ([]Provider, error) {
	results := make([]Provider, 0, len(enabled))
	for _, tool := range enabled {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := capabilities(tool, l.Repo != "")
		if p.Status != unavailable {
			p.Installed = onPath(tool)
			p.observe(l)
		}
		results = append(results, p)
	}
	return results, ctx.Err()
}

func capabilities(tool string, project bool) Provider {
	p := Provider{
		Tool:         tool,
		Scope:        "personal",
		Memory:       "reviewed Markdown",
		Instructions: true,
		Rules:        true,
		Skills:       true,
	}
	if project {
		p.Scope = "project"
	}
	switch tool {
	case claude:
		if project {
			p.Memory = "Claude topics"
		}
	case codex:
		p.Rules = false
	case cursor:
		p.NeedsProject = !project
		p.Instructions, p.Rules, p.Skills = project, project, project
	case kiro, antigravity:
	default:
		return Provider{Scope: p.Scope, Status: unavailable, Reason: "Unsupported provider"}
	}
	return p
}

func onPath(tool string) bool {
	names := []string{tool}
	switch tool {
	case cursor:
		names = []string{"cursor", "cursor-agent", "agent"}
	case kiro:
		names = []string{"kiro-cli", "kiro"}
	case antigravity:
		names = []string{"agy", "antigravity"}
	}
	for _, name := range names {
		if _, err := exec.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

// A trailing slash denotes a directory. Shared paths can be read by several clients.
func (l Locations) markers(tool string) (string, []string, []string) {
	if l.Repo != "" {
		switch tool {
		case claude:
			return l.Repo, []string{".claude/", "CLAUDE.md"}, []string{sharedDoc}
		case codex:
			return l.Repo, []string{".codex/", "AGENTS.override.md"}, []string{sharedDoc, sharedSkills}
		case cursor:
			return l.Repo, []string{".cursor/", ".cursorrules"}, []string{sharedDoc}
		case kiro:
			return l.Repo, []string{".kiro/"}, []string{sharedDoc}
		case antigravity:
			return l.Repo, []string{"GEMINI.md", ".agent/", "_agent/", "_agents/"}, []string{sharedDoc, ".agents/"}
		}
	}
	switch tool {
	case claude:
		return l.Home, []string{".claude/"}, nil
	case codex:
		return l.Home, []string{".codex/"}, []string{sharedSkills}
	case cursor:
		return l.Home, []string{".cursor/"}, nil
	case kiro:
		return l.Home, []string{".kiro/"}, nil
	default:
		return l.Home, []string{".gemini/"}, nil
	}
}

func (p *Provider) observe(l Locations) {
	err := p.checkMarkers(l)
	switch {
	case errors.Is(err, fs.ErrPermission):
		p.Status, p.Reason = denied, "Permission denied while checking markers"
	case err != nil:
		p.Status, p.Reason = unavailable, "Missing root, link or invalid marker"
	case p.Installed:
		p.Status, p.Reason = installed, "Executable found on PATH"
	case p.Configured:
		p.Status, p.Reason = configured, "Local marker found"
	case p.Shared:
		p.Status, p.Reason = "shared", "Shared guidance or skill location found"
	default:
		p.Status, p.Reason = absent, "No known marker or executable"
	}
}

func (p *Provider) checkMarkers(l Locations) error {
	base, native, shared := l.markers(p.Tool)
	if l.Repo == "" {
		override := map[string]string{claude: l.ClaudeHome, codex: l.CodexHome}[p.Tool]
		if override != "" {
			native = nil
			ok, err := marker(os.Lstat, override, true)
			if err != nil {
				return err
			}
			p.Configured = ok
		}
	}
	info, err := os.Lstat(base)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fs.ErrInvalid
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	p.Configured, err = anyMarker(root, native, p.Configured)
	if err != nil {
		return err
	}
	p.Shared, err = anyMarker(root, shared, false)
	return err
}

func anyMarker(root *os.Root, names []string, found bool) (bool, error) {
	for _, name := range names {
		// Do not follow a linked parent, even if it points back inside the root.
		if name == sharedSkills {
			ok, err := marker(root.Lstat, ".agents", true)
			if err != nil {
				return found, err
			}
			if !ok {
				continue
			}
		}
		ok, err := marker(root.Lstat, filepath.Clean(name), strings.HasSuffix(name, "/"))
		if err != nil {
			return found, err
		}
		found = found || ok
	}
	return found, nil
}

func marker(lstat func(string) (os.FileInfo, error), path string, dir bool) (bool, error) {
	info, err := lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if dir && info.IsDir() || !dir && info.Mode().IsRegular() {
		return true, nil
	}
	return false, fs.ErrInvalid
}
