package service

import (
	"bytes"
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"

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

// Select requires an explicit, unambiguous set of candidate IDs.
func Select(items []models.Artifact, ids []string) ([]models.Artifact, error) {
	if len(ids) == 0 {
		return nil, errors.New("select at least one candidate ID")
	}
	byID := make(map[string]models.Artifact)
	for _, item := range items {
		if prior, ok := byID[item.ID]; ok && !sameFiles(prior.Files, item.Files) {
			return nil, errors.New("ambiguous candidate ID")
		}
		byID[item.ID] = item
	}
	selected := make([]models.Artifact, 0, len(ids))
	paths := make(map[string]models.Artifact)
	for _, id := range ids {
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
		if old, found := paths[item.Path]; found {
			if !sameFiles(old.Files, item.Files) || old.Activation != item.Activation || old.Scope != item.Scope ||
				!slices.Equal(old.Targets, item.Targets) {
				return nil, errors.New("conflicting candidates for the same path")
			}
			continue
		}
		if slices.ContainsFunc(item.Files, Sensitive) {
			return nil, errors.New("potentially private content, redact the source before import")
		}
		selected = append(selected, item)
		paths[item.Path] = item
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
	pattern := regexp.MustCompile(
		`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY|(?:api[_-]?key|password|token|secret)\s*[:=]\s*\S+|gh[pousr]_[a-zA-Z0-9]{20,}|/Users/[^/\s]+/|/home/[^/\s]+/|[A-Z]:\\Users\\|https?://[^/\s]+:[^/\s]+@)`,
	)
	return pattern.Match(file.Data)
}
