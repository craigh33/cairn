package models

import (
	"errors"
	"net/url"
	"strings"
)

// Plugin records the requested modules from a Git catalogue, never a local grant.
type Plugin struct {
	ID      string            `json:"id"`
	Repo    string            `json:"repo"`
	Ref     string            `json:"ref,omitempty"`
	Path    string            `json:"path,omitempty"`
	Modules []ModuleSelection `json:"modules"`
}

// ModuleSelection narrows a subscription. An empty recipient list means private.
type ModuleSelection struct {
	ID        string   `json:"id"`
	Enabled   bool     `json:"enabled"`
	Providers []string `json:"providers,omitempty"`
	Entries   []string `json:"entries,omitempty"`
	Project   string   `json:"project,omitempty"`
	Skills    bool     `json:"skills,omitempty"`
}

func validatePlugins(plugins []Plugin) error {
	seen := map[string]bool{}
	for _, p := range plugins {
		id := strings.ToLower(p.ID)
		if !ValidName(p.ID) || id == "local" || seen[id] || len(p.Modules) == 0 {
			return errors.New("invalid or duplicate repository alias")
		}
		seen[id] = true
		if !ValidRepository(p.Repo) || !ValidRef(p.Ref) || (p.Path != "" && !modulePath(p.Path)) {
			return errors.New("invalid module repository, path or ref")
		}
		if err := validateSelections(p.Modules); err != nil {
			return err
		}
	}
	return nil
}

func validateSelections(modules []ModuleSelection) error {
	seen := map[string]bool{}
	for _, m := range modules {
		id := strings.ToLower(m.ID)
		if !ValidName(m.ID) || seen[id] || m.Project != "" && !ValidName(m.Project) {
			return errors.New("invalid or duplicate module selection")
		}
		seen[id] = true
		providers := map[string]bool{"claude": true, "codex": true, "antigravity": true, "cursor": true, "kiro": true}
		for _, provider := range m.Providers {
			if !providers[provider] {
				return errors.New("invalid or repeated module provider")
			}
			delete(providers, provider)
		}
		entries := map[string]bool{}
		for _, entry := range m.Entries {
			if !ValidName(entry) || entries[entry] {
				return errors.New("invalid or duplicate module entry")
			}
			entries[entry] = true
		}
	}
	return nil
}

func modulePath(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		if !ValidName(part) {
			return false
		}
	}
	return true
}

// ValidRepository accepts a credential-free Git remote or a machine-local alias.
func ValidRepository(repo string) bool {
	if alias, local := strings.CutPrefix(repo, "local:"); local {
		return ValidName(alias)
	}
	if strings.HasPrefix(repo, "git@") {
		host, path, ok := strings.Cut(repo[4:], ":")
		return ok && ValidName(host) && modulePath(path)
	}
	if !strings.Contains(repo, ":") {
		return strings.Count(repo, "/") == 1 && modulePath(repo)
	}
	u, err := url.Parse(repo)
	if err != nil || !ValidName(u.Hostname()) || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery ||
		u.RawPath != "" ||
		!modulePath(strings.TrimPrefix(u.Path, "/")) {
		return false
	}
	return (u.Scheme == "https" && u.User == nil) || (u.Scheme == "ssh" && (u.User == nil || u.User.String() == "git"))
}

// ValidRef accepts an optional branch, tag or revision.
func ValidRef(ref string) bool {
	if ref == "" {
		return true
	}
	if len(ref) > 512 || strings.Contains(ref, "..") || strings.ContainsAny(ref, " ~^:?*[\\") ||
		strings.Contains(ref, "@{") ||
		strings.HasPrefix(ref, "-") ||
		strings.HasSuffix(ref, ".") {
		return false
	}
	for _, r := range ref {
		if r < 32 || r == 127 {
			return false
		}
	}
	for part := range strings.SplitSeq(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return ref != "@"
}
