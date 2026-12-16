package service

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// PortableDecision describes one selected entry without exposing file contents.
type PortableDecision struct {
	ID          string            `json:"id"`
	Kind        models.Kind       `json:"kind"`
	Source      models.Origin     `json:"source"`
	Scope       models.Scope      `json:"scope"`
	Action      string            `json:"action"`
	Reason      string            `json:"reason"`
	Fingerprint [sha256.Size]byte `json:"-"`
}

const (
	// PortableNew adds an entry to the library.
	PortableNew = "new"
	// PortableUnchanged leaves an identical entry alone.
	PortableUnchanged = "unchanged"
	// PortableDuplicate needs explicit approval for a second copy.
	PortableDuplicate = "duplicate"
	// PortableConflict requires a fresh review of both copies.
	PortableConflict = "conflict"
)

// ComparePortable compares a validated selection with the library in selection
// order. Missing files reserve their destinations but never count as content.
func ComparePortable(stored, selected []models.Artifact) []PortableDecision {
	type existing struct {
		entry       models.Entry
		fingerprint [sha256.Size]byte
	}
	entries := make(map[string]existing)
	paths := make(map[string]bool)
	seen := make(map[[sha256.Size]byte][]models.Entry)
	for _, item := range stored {
		paths[item.Path] = true
		old := existing{entry: item.Entry}
		if len(item.Files) > 0 {
			old.fingerprint = portableDecision(item).Fingerprint
			seen[old.fingerprint] = append(seen[old.fingerprint], item.Entry)
		}
		entries[item.ID] = old
	}

	decisions := make([]PortableDecision, 0, len(selected))
	for _, item := range selected {
		d := portableDecision(item)
		old, found := entries[item.ID]
		switch {
		case found && !SamePortablePolicy(old.entry, item.Entry):
			d.Action, d.Reason = PortableConflict, "identity, destination or restrictions changed"
		case found && old.fingerprint != d.Fingerprint:
			d.Action, d.Reason = PortableConflict, "library content differs or is unavailable"
		case found:
			d.Action, d.Reason = PortableUnchanged, "already in the library"
		case paths[item.Path]:
			d.Action, d.Reason = PortableConflict, "destination already in use"
		case slices.ContainsFunc(seen[d.Fingerprint], func(e models.Entry) bool { return sameRestrictions(e, item.Entry) }):
			d.Action, d.Reason = PortableDuplicate, "same content and restrictions in this scope"
		default:
			d.Action, d.Reason = PortableNew, "new library entry"
			seen[d.Fingerprint] = append(seen[d.Fingerprint], item.Entry)
		}
		decisions = append(decisions, d)
	}
	return decisions
}

// SamePortablePolicy checks the source and restrictions preserved on reimport.
func SamePortablePolicy(old, current models.Entry) bool {
	return old.Path == current.Path && old.Source == current.Source && sameActivation(old, current) &&
		maps.Equal(old.Extensions, current.Extensions)
}

func sameActivation(a, b models.Entry) bool {
	return a.Scope == b.Scope && a.Kind == b.Kind && a.Activation == b.Activation && slices.Equal(a.Targets, b.Targets)
}

func sameRestrictions(a, b models.Entry) bool {
	// Native filenames and index links locate a copy without changing activation.
	restrictions := func(e models.Entry) map[string]string {
		ext := maps.Clone(e.Extensions)
		delete(ext, "native.path")
		delete(ext, "claude.index")
		return ext
	}
	return sameActivation(a, b) && maps.Equal(restrictions(a), restrictions(b))
}

func portableDecision(item models.Artifact) PortableDecision {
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
	return PortableDecision{
		ID: item.ID, Kind: item.Kind, Source: item.Source, Scope: item.Scope,
		Fingerprint: sha256.Sum256([]byte(content.String())),
	}
}
