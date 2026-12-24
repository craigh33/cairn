package service

import (
	"crypto/sha256"
	"maps"
	"reflect"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
)

// PortableDecision preserves the original name for a library import decision.
type PortableDecision = ImportDecision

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
			old.fingerprint = NewImportDecision(item).Fingerprint
			seen[old.fingerprint] = append(seen[old.fingerprint], item.Entry)
		}
		entries[item.ID] = old
	}

	destinations := make(map[string]int, len(selected))
	for _, item := range selected {
		destinations[item.Path]++
	}
	decisions := make([]PortableDecision, 0, len(selected))
	var conflict bool
	for _, item := range selected {
		d := NewImportDecision(item)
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
		case destinations[item.Path] > 1:
			d.Action, d.Reason = PortableConflict, "multiple sources use this destination, select only one"
		case slices.ContainsFunc(seen[d.Fingerprint], func(e models.Entry) bool { return sameRestrictions(e, item.Entry) }):
			d.Action, d.Reason = PortableDuplicate, "same content and restrictions in this scope"
		default:
			d.Action, d.Reason = PortableNew, "new library entry"
			seen[d.Fingerprint] = append(seen[d.Fingerprint], item.Entry)
		}
		conflict = conflict || d.Action == PortableConflict
		decisions = append(decisions, d)
	}
	if conflict {
		for i, d := range decisions {
			decisions[i] = d.pending()
		}
	}
	return decisions
}

// SamePortablePolicy checks the source and restrictions preserved on reimport.
func SamePortablePolicy(old, current models.Entry) bool {
	return old.Path == current.Path && old.Source == current.Source && sameActivation(old, current) &&
		maps.Equal(old.Extensions, current.Extensions)
}

func sameActivation(a, b models.Entry) bool {
	return a.Scope == b.Scope && a.Kind == b.Kind && a.Activation == b.Activation &&
		reflect.DeepEqual(a.Expiry, b.Expiry) && slices.Equal(a.Targets, b.Targets)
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
