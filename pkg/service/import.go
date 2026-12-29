package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// SkillReader inventories a single scope without installing anything.
type SkillReader interface {
	Skills(context.Context, models.Scope) ([]models.Artifact, error)
}

// InstructionReader resolves native project or personal guidance.
type InstructionReader interface {
	Instructions(context.Context, models.Scope) ([]models.Artifact, error)
}

// ImportDecision describes one selected artifact. Private reports expose only
// the ID, kind, action and reason. The fingerprint never leaves the comparison.
type ImportDecision struct {
	ID          string            `json:"id"`
	Kind        models.Kind       `json:"kind"`
	Source      models.Origin     `json:"source"`
	Scope       models.Scope      `json:"scope"`
	Action      string            `json:"action"`
	Reason      string            `json:"reason"`
	Fingerprint [sha256.Size]byte `json:"-"`
}

// NewImportDecision captures identity and content before destination checks.
// Bundle names and executable modes matter. Single-file names and revisions do not.
func NewImportDecision(item models.Artifact) ImportDecision {
	files := slices.Clone(item.Files)
	slices.SortFunc(files, func(a, b models.File) int { return strings.Compare(a.Path, b.Path) })
	var content strings.Builder
	for _, file := range files {
		name := file.Path
		if item.Kind != models.Bundle {
			name = ""
		}
		fmt.Fprintf(&content, "%q %t %x\n", name, file.Executable, sha256.Sum256(file.Data))
	}
	return ImportDecision{
		ID: item.ID, Kind: item.Kind, Source: item.Source, Scope: item.Scope,
		Fingerprint: sha256.Sum256([]byte(content.String())),
	}
}

func (d ImportDecision) pending() ImportDecision {
	if d.Action == PortableNew || d.Action == PortableDuplicate {
		d.Reason = "pending conflict review"
	}
	return d
}

// Select requires unambiguous candidate IDs and distinct portable destinations.
func Select(items []models.Artifact, ids []string) ([]models.Artifact, error) {
	selected, err := SelectSources(items, ids)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(selected))
	for _, item := range selected {
		key := filesystem.PortablePathKey(item.Path)
		if old, found := paths[key]; found {
			return nil, fmt.Errorf(
				"%s and %s share a portable path, rename one source file before importing",
				old,
				item.ID,
			)
		}
		paths[key] = item.ID
	}
	return selected, nil
}

// SelectSources validates the requested IDs and source files before comparing
// them with private memories. Use Select for writes to portable destinations.
func SelectSources(items []models.Artifact, ids []string) ([]models.Artifact, error) {
	if len(ids) == 0 {
		return nil, errors.New("select at least one candidate ID")
	}
	byID := make(map[string]models.Artifact)
	for _, item := range items {
		if prior, ok := byID[item.ID]; ok &&
			(!sameFiles(prior.Files, item.Files) || !SamePortablePolicy(prior.Entry, item.Entry)) {
			return nil, errors.New("ambiguous candidate ID")
		}
		byID[item.ID] = item
	}
	selected := make([]models.Artifact, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		item, ok := byID[id]
		if !ok {
			return nil, errors.New("unknown candidate ID")
		}
		if item.Extensions["cursor.candidate"] != "" {
			return nil, errors.New("unverified Cursor skill locations are scan-only")
		}
		if item.Extensions["antigravity.personal"] != "" {
			return nil, errors.New("repository personal overrides are scan-only")
		}
		if slices.ContainsFunc(item.Files, Sensitive) {
			return nil, errors.New("potentially private content, redact the source before import")
		}
		selected = append(selected, item)
		seen[id] = true
	}
	return selected, nil
}

func sameFiles(a, b []models.File) bool {
	return slices.EqualFunc(a, b, func(x, y models.File) bool {
		return x.Path == y.Path && x.Executable == y.Executable && bytes.Equal(x.Data, y.Data)
	})
}

// Sensitive flags common credentials and machine-specific paths before preview.
func Sensitive(file models.File) bool {
	name := strings.ToLower(file.Path)
	if strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key") ||
		strings.HasPrefix(path.Base(name), ".env") {
		return true
	}
	return sensitiveContent().Match(file.Data)
}

func sensitiveContent() *regexp.Regexp {
	return regexp.MustCompile(
		`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY|(?:api[_-]?key|password|token|secret)\s*[:=]\s*\S+|gh[pousr]_[a-zA-Z0-9]{20,}|/Users/[^/\s]+/|/home/[^/\s]+/|[A-Z]:\\Users\\|https?://[^/\s]+:[^/\s]+@)`,
	)
}
