// Package models defines Cairn's portable records.
package models

import (
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// Kind identifies the semantics of a portable entry.
type Kind string

const (
	// Note is inactive until explicitly promoted.
	Note Kind = "note"
	// Guidance is unconditional within its scope.
	Guidance Kind = "instruction"
	// Conditional needs a native activation rule.
	Conditional Kind = "rule"
	// Bundle is an Agent Skills directory.
	Bundle Kind = "skill"
)

// Scope binds a record to a logical project and optional subdirectory.
// The zero value represents personal scope.
type Scope struct {
	Project   string `json:"project,omitempty"`
	Directory string `json:"directory,omitempty"`
}

// Origin identifies a source without recording a local machine path.
type Origin struct {
	Tool   string `json:"tool"`
	Format string `json:"format"`
}

// Entry describes a portable content file or skill directory.
type Entry struct {
	ID         string            `json:"id"`
	Kind       Kind              `json:"kind"`
	Scope      Scope             `json:"scope"`
	Source     Origin            `json:"source"`
	Path       string            `json:"path"`
	Revision   int64             `json:"revision"`
	Updated    time.Time         `json:"updated"`
	Tags       []string          `json:"tags,omitempty"`
	Targets    []string          `json:"targets,omitempty"`
	Activation string            `json:"activation,omitempty"`
	Extensions map[string]string `json:"extensions,omitempty"`
	Expiry     *Expiry           `json:"expiry,omitempty"`
}

// Manifest indexes the selected content of a portable checkout.
type Manifest struct {
	Version  int               `json:"version"`
	Entries  []Entry           `json:"entries"`
	Plugins  []Plugin          `json:"plugins,omitempty"`
	Retired  []Retirement      `json:"retired,omitempty"`
	Projects []ProjectIdentity `json:"projects,omitempty"`
}

// Retirement identifies the known versions of one withdrawn local note.
type Retirement struct {
	ID           string   `json:"id"`
	ScopeID      string   `json:"scope_id"`
	Revision     int64    `json:"revision"`
	Fingerprints []string `json:"fingerprints"`
}

// Validate permits only stable note IDs, positive revisions and distinct digests.
func (r Retirement) Validate() error {
	if !ValidName(r.ID) || r.Revision < 1 || len(r.Fingerprints) == 0 || len(r.ScopeID) != 24 {
		return errors.New("invalid retired memory")
	}
	if _, err := hex.DecodeString(r.ScopeID); err != nil || strings.ToLower(r.ScopeID) != r.ScopeID {
		return errors.New("invalid retirement scope")
	}
	seen := map[string]bool{}
	for _, hash := range r.Fingerprints {
		if len(hash) != 64 || seen[hash] || hash != strings.ToLower(hash) {
			return errors.New("invalid retirement fingerprint")
		}
		if _, err := hex.DecodeString(hash); err != nil {
			return errors.New("invalid retirement fingerprint")
		}
		seen[hash] = true
	}
	return nil
}

// Merge combines the reviewed revisions of the same retired memory.
func (r Retirement) Merge(other Retirement) (Retirement, error) {
	if r.ID != other.ID || r.ScopeID != other.ScopeID {
		return Retirement{}, errors.New("retirement identity or scope changed, review again")
	}
	if err := r.Validate(); err != nil {
		return Retirement{}, err
	}
	if err := other.Validate(); err != nil {
		return Retirement{}, err
	}
	r.Revision = max(r.Revision, other.Revision)
	r.Fingerprints = slices.Concat(r.Fingerprints, other.Fingerprints)
	slices.Sort(r.Fingerprints)
	r.Fingerprints = slices.Compact(r.Fingerprints)
	return r, nil
}

// MergeRetirements returns known revisions only for markers declared in this manifest.
func (m Manifest) MergeRetirements(known map[string]Retirement) ([]Retirement, error) {
	records := slices.Clone(m.Retired)
	for i, marker := range m.Retired {
		if prior, ok := known[marker.ID]; ok {
			merged, err := marker.Merge(prior)
			if err != nil {
				return nil, err
			}
			records[i] = merged
		}
	}
	return records, nil
}

// Memory is a reviewed, inactive note.
type Memory struct {
	Entry

	Content string `json:"content"`
}

// Instruction is guidance active throughout the entry's scope.
// Use [Artifact] for provider transfers.
type Instruction struct {
	Entry

	Content string `json:"content"`
}

// Rule retains the native activation expression alongside its text.
// Use [Artifact] for provider transfers.
type Rule struct {
	Entry

	Content string `json:"content"`
}

// Skill represents a complete bundle with relative filenames.
// Use [Artifact] for provider transfers.
type Skill struct {
	Entry

	Files map[string][]byte
}

// ValidName accepts 1 to 128 ASCII letters, digits, dots, underscores or
// hyphens. The first byte must be a letter or digit.
func ValidName(value string) bool {
	const maxLength = 128
	if len(value) == 0 || len(value) > maxLength {
		return false
	}
	for i := range len(value) {
		c := value[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		if i == 0 || (c != '.' && c != '_' && c != '-') {
			return false
		}
	}
	return true
}

// ValidPath accepts only portable, slash-separated relative paths.
func ValidPath(path string) bool {
	return path != "." && fs.ValidPath(path) && !strings.ContainsAny(path, "\\:\x00")
}

// Validate checks project identity and relative scope.
func (s Scope) Validate() error {
	if s.Project == "" && s.Directory == "" {
		return nil
	}
	if !ValidName(s.Project) || (s.Directory != "" && !ValidPath(s.Directory)) {
		return errors.New("invalid project scope")
	}
	return nil
}

// Validate checks required identity, provenance and activation.
func (e Entry) Validate() error {
	if !ValidName(e.ID) || !ValidName(e.Source.Tool) || !ValidName(e.Source.Format) || !ValidPath(e.Path) {
		return errors.New("invalid record identity, origin or path")
	}
	if e.Revision < 1 || e.Updated.IsZero() {
		return errors.New("missing record revision or timestamp")
	}
	if e.Expiry != nil && (e.Kind != Note || !e.Expiry.Valid(e.Scope.Project)) {
		return errors.New("invalid memory expiry")
	}
	switch e.Kind {
	case Note, Guidance:
		if e.Activation != "" {
			return errors.New("unexpected activation for note or instruction")
		}
	case Conditional:
		if strings.TrimSpace(e.Activation) == "" {
			return errors.New("missing rule activation")
		}
	case Bundle:
	default:
		return errors.New("unknown record kind")
	}
	return e.Scope.Validate()
}

// Validate rejects unsupported versions, collisions and invalid entries.
func (m Manifest) Validate() error {
	if m.Entries == nil || (m.Version != 1 && m.Version != 2) || (m.Version == 1 && m.Plugins != nil) {
		return errors.New("unsupported manifest version or missing entries")
	}
	if err := validatePlugins(m.Plugins); err != nil {
		return err
	}
	if err := validateProjects(m.Projects); err != nil {
		return err
	}
	ids, paths := map[string]bool{}, map[string]bool{}
	for _, r := range m.Retired {
		if r.Validate() != nil || ids[r.ID] {
			return errors.New("invalid or duplicate retirement")
		}
		ids[r.ID] = true
	}
	for _, e := range m.Entries {
		if err := e.Validate(); err != nil {
			return err
		}
		if ids[e.ID] || paths[e.Path] {
			return errors.New("duplicate record ID or path")
		}
		ids[e.ID], paths[e.Path] = true, true
	}
	return nil
}
