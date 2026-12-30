package models

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"strings"
)

// File is an inert payload. Path is relative to the selected root.
type File struct {
	Path       string `json:"path"`
	Data       []byte `json:"-"`
	Executable bool   `json:"executable,omitempty"`
}

// Artifact is the preferred type for transferring instructions, rules and skills
// between providers. It holds one content file or an entire skill bundle.
// Files contain paths relative to the bundle, or the basename for a single file.
type Artifact struct {
	Entry

	Files    []File   `json:"files"`
	Warnings []string `json:"warnings,omitempty"`
}

// StableID derives a machine-independent identifier from logical source coordinates.
func StableID(tool string, scope Scope, relative string) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{tool, scope.Project, scope.Directory, relative}, "\x00")))
	const size = 12
	return hex.EncodeToString(digest[:size])
}

// Prefix returns the portable directory for a scope.
func (s Scope) Prefix() string {
	if s.Project == "" {
		return "personal"
	}
	return "projects/" + s.Project
}

// Levels returns the ordered ancestry within an already validated scope.
func (s Scope) Levels() []Scope {
	levels := []Scope{{Project: s.Project}}
	if s.Directory != "" {
		dir := ""
		for part := range strings.SplitSeq(s.Directory, "/") {
			dir = path.Join(dir, part)
			levels = append(levels, Scope{Project: s.Project, Directory: dir})
		}
	}
	return levels
}
