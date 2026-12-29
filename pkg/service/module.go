package service

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/pkg/models"
)

// ModuleFile is part of a reviewed bundle held in the private snapshot.
type ModuleFile struct {
	Path       string `json:"path"`
	Data       []byte `json:"data"`
	Executable bool   `json:"executable"`
}

// ModuleEntry represents a memory or an inert skill in a subscription.
type ModuleEntry struct {
	models.Entry

	Content string       `json:",omitempty"`
	Files   []ModuleFile `json:",omitempty"`
}

// ModuleVersion contains the last accepted items, independent of pending changes.
type ModuleVersion struct {
	Commit string `json:"commit"`
	// A per-entry rollback can combine revisions from different commits.
	LocalSnapshot     bool                   `json:"local_snapshot,omitempty"`
	Entries           map[string]ModuleEntry `json:"entries"`
	Incomplete        bool                   `json:"incomplete,omitempty"`
	Rejected          map[string]bool        `json:"rejected,omitempty"`
	ReviewAfterRepair map[string]bool        `json:"review_after_repair,omitempty"`
}

// ModuleState keeps local edits, pending decisions and one rollback point private.
type ModuleState struct {
	// PendingCommit retains the origin of proposals kept across rollback.
	PendingCommit   string                 `json:"pending_commit,omitempty"`
	HistoryRef      string                 `json:"history_ref,omitempty"`
	Kept            map[string]ModuleEntry `json:"kept,omitempty"`
	Current         ModuleVersion          `json:"current"`
	Previous        *ModuleVersion         `json:",omitempty"`
	Pending         map[string]ModuleEntry `json:",omitempty"`
	Overrides       map[string]string      `json:",omitempty"`
	Dormant         map[string]ModuleEntry `json:",omitempty"`
	Excluded        map[string]bool        `json:",omitempty"`
	ExcludedChanges map[string]ModuleEntry `json:"excluded_changes,omitempty"`
	Removed         bool                   `json:"removed,omitempty"`
	Paused          bool                   `json:",omitempty"`
	ReviewRevisions bool                   `json:"review_revisions,omitempty"`
}

// SelectModule narrows a verified module to requested, safe content. An invalid
// bundle never disqualifies another entry in the same module.
func SelectModule(commit string, entries []models.Artifact, selection models.ModuleSelection) ModuleVersion {
	v := ModuleVersion{Commit: commit, Entries: make(map[string]ModuleEntry)}
	// Explicit skill IDs stay in the declaration after skills are withdrawn.
	declared := selection
	declared.Skills = true
	withdrawn := 0
	for _, a := range entries {
		if a.ID != "" && !selectedEntry(declared, a.Entry) {
			continue
		}
		if !selection.Skills && a.Kind == models.Bundle {
			withdrawn++
			continue
		}
		if item, ok := moduleEntry(a); ok {
			v.Entries[item.ID] = item
			continue
		}
		if v.Rejected == nil {
			v.Rejected = make(map[string]bool)
		}
		v.Rejected[a.ID] = true
	}
	v.Incomplete = len(v.Entries) == 0 || len(v.Entries)+withdrawn < len(selection.Entries)
	return v
}

func selectedEntry(selection models.ModuleSelection, item models.Entry) bool {
	return (len(selection.Entries) == 0 || slices.Contains(selection.Entries, item.ID)) &&
		(selection.Project == "" || item.Scope.Project == selection.Project) &&
		(item.Kind != models.Bundle || selection.Skills)
}

func moduleEntry(a models.Artifact) (ModuleEntry, bool) {
	item := ModuleEntry{Entry: a.Entry}
	if a.Validate() != nil || len(a.Warnings) > 0 || len(a.Files) == 0 {
		return item, false
	}
	if slices.ContainsFunc(a.Files, Sensitive) {
		return item, false
	}
	if a.Kind == models.Note && len(a.Files) == 1 {
		item.Content = string(a.Files[0].Data)
		return item, strings.TrimSpace(item.Content) != "" && !strings.ContainsRune(item.Content, 0)
	}
	if a.Kind != models.Bundle {
		return item, false
	}
	for _, f := range a.Files {
		item.Files = append(item.Files, ModuleFile{f.Path, f.Data, f.Executable})
	}
	return item, true
}

// Reselect preserves private corrections and conflicts across a reviewed selection change.
func (s *ModuleState) Reselect(next ModuleVersion, selection models.ModuleSelection, rewind bool) error {
	if s.Paused && next.Commit != s.Current.Commit {
		return errors.New(
			"resume this module before selecting a different revision, or use cairn module share to change only recipients",
		)
	}
	current := make(map[string]ModuleEntry)
	dormant := make(map[string]ModuleEntry)
	maps.Copy(dormant, s.Dormant)
	for id, base := range s.Current.Entries {
		if selectedEntry(selection, base.Entry) {
			current[id] = base
		} else if s.Overrides[id] != "" {
			dormant[id] = base
		}
	}
	pending := make(map[string]ModuleEntry)
	excluded := make(map[string]ModuleEntry)
	for _, proposals := range []struct{ from, to map[string]ModuleEntry }{
		{s.Pending, pending},
		{s.ExcludedChanges, excluded},
	} {
		for id, proposal := range proposals.from {
			if selectedEntry(selection, proposal.Entry) {
				proposals.to[id] = proposal
			} else if _, known := current[id]; known {
				proposals.to[id] = ModuleEntry{Entry: models.Entry{ID: id}}
			}
		}
	}
	for id, entry := range next.Entries {
		_, known := current[id]
		_, unresolved := pending[id]
		switch {
		case known, unresolved:
			continue
		case s.Overrides[id] != "":
			base := dormant[id]
			if !SamePortablePolicy(base.Entry, entry.Entry) {
				return errors.New("a corrected memory changed scope, review your correction before reconnecting")
			}
			entry = base
			delete(dormant, id)
		case s.Excluded[id]:
			continue
		}
		current[id] = entry
	}
	s.Current.Entries, s.Dormant, s.Pending, s.Previous = current, dormant, pending, nil
	s.ExcludedChanges = excluded
	s.Refresh(next, rewind)
	return nil
}

// Refresh applies clean updates. A zero pending entry records upstream disappearance.
func (s *ModuleState) Refresh(next ModuleVersion, rewind bool) {
	if s.Paused {
		return
	}
	s.Removed = false
	s.PendingCommit = ""
	old := s.Current
	approved := maps.Clone(old.Entries)
	pending := make(map[string]ModuleEntry)
	next.ReviewAfterRepair = make(map[string]bool)
	for id, prior := range old.Entries {
		_, found := next.Entries[id]
		ack, kept := s.Kept[id]
		if next.Rejected[id] || next.Rejected[""] {
			_, unresolved := s.Pending[id]
			next.ReviewAfterRepair[id] = prior.Kind == models.Bundle || rewind || unresolved ||
				old.ReviewAfterRepair[id]
		} else if !found && (!kept || ack.Kind != "") {
			pending[id] = ModuleEntry{Entry: models.Entry{ID: id}}
		}
	}
	for id, in := range next.Entries {
		prior, known := old.Entries[id]
		if reflect.DeepEqual(prior, in) || reflect.DeepEqual(s.Kept[id], in) {
			continue
		}
		_, unresolved := s.Pending[id]
		if !known || rewind || unresolved || old.ReviewAfterRepair[id] ||
			s.Excluded[id] || s.Overrides[id] != "" || !s.compatibleUpdate(prior, in) {
			pending[id] = in
			continue
		}
		approved[id] = in
	}
	if !reflect.DeepEqual(approved, old.Entries) {
		s.Previous = &old
	}
	s.Current = next
	s.Current.Entries = approved
	s.ExcludedChanges = make(map[string]ModuleEntry)
	for id, change := range pending {
		if s.Excluded[id] {
			s.ExcludedChanges[id] = change
			delete(pending, id)
		}
	}
	s.Pending = pending
}

func (s *ModuleState) compatibleUpdate(old, in ModuleEntry) bool {
	if !SamePortablePolicy(old.Entry, in.Entry) || in.Revision <= old.Revision {
		return false
	}
	if in.Kind == models.Note {
		return !s.ReviewRevisions
	}
	if in.Kind != models.Bundle || len(old.Files) != len(in.Files) {
		return false
	}
	for i, f := range in.Files {
		if f.Path != old.Files[i].Path || f.Executable != old.Files[i].Executable {
			return false
		}
		if slices.Equal(f.Data, old.Files[i].Data) {
			continue
		}
		if f.Executable || strings.HasPrefix(f.Path, "scripts/") || !strings.HasSuffix(f.Path, ".md") {
			return false
		}
		if f.Path == "SKILL.md" {
			before, oldErr := agentskills.Frontmatter(old.Files[i].Data)
			after, err := agentskills.Frontmatter(f.Data)
			if oldErr != nil || err != nil || !slices.Equal(before, after) {
				return false
			}
		}
	}
	return true
}

// MemoryPending keeps an unresolved memory out of delivery even when the
// incoming revision is no longer available for approval during a repair.
func (s *ModuleState) MemoryPending(id string) bool {
	_, pending := s.Pending[id]
	return pending || s.Current.ReviewAfterRepair[id]
}

// Memory resolves an item privately. An outstanding conflict blocks automatic delivery.
func (s *ModuleState) Memory(id string) (models.Memory, bool) {
	item, ok := s.Current.Entries[id]
	if !ok || item.Kind != models.Note || s.Excluded[id] {
		return models.Memory{}, false
	}
	n := models.Memory{Entry: item.Entry, Content: item.Content}
	if text := s.Overrides[id]; text != "" {
		n.Content = text
	}
	return n, true
}

// Correct records a private override without changing the accepted source bytes.
func (s *ModuleState) Correct(id, text string) error {
	if _, ok := s.Memory(id); !ok || strings.TrimSpace(text) == "" || Sensitive(models.File{Data: []byte(text)}) {
		return errors.New("expected a known memory and safe text")
	}
	if s.Overrides == nil {
		s.Overrides = map[string]string{}
	}
	s.Overrides[id] = text
	return nil
}

// Include restores a hidden entry without approving a deferred change.
func (s *ModuleState) Include(id string) error {
	if !s.Excluded[id] {
		return errors.New("entry is not excluded")
	}
	delete(s.Excluded, id)
	change, deferred := s.ExcludedChanges[id]
	if saved := s.Current.Entries[id]; saved.Kind == models.Bundle {
		// A rollback can bring back a previously accepted skill under a rejected ID.
		s.Current.Entries = maps.Clone(s.Current.Entries)
		delete(s.Current.Entries, id)
		if !deferred {
			change, deferred = saved, true
		}
	}
	if deferred {
		if s.Pending == nil {
			s.Pending = map[string]ModuleEntry{}
		}
		s.Pending[id] = change
		delete(s.ExcludedChanges, id)
	}
	return nil
}

// Exclude hides a saved memory or rejected proposal from search, delivery and review.
func (s *ModuleState) Exclude(id string) error {
	if s.Excluded[id] {
		return errors.New("entry is already excluded")
	}
	entry, known := s.Current.Entries[id]
	change, pending := s.Pending[id]
	if known && entry.Kind != models.Note || !known && !pending {
		return errors.New("expected an existing memory or new proposal")
	}
	if s.Excluded == nil {
		s.Excluded = map[string]bool{}
	}
	s.Excluded[id] = true
	if pending {
		if s.ExcludedChanges == nil {
			s.ExcludedChanges = map[string]ModuleEntry{}
		}
		s.ExcludedChanges[id] = change
		delete(s.Pending, id)
	}
	return nil
}

// Resolve accepts the reviewed item or preserves a private override or exclusion.
func (s *ModuleState) Resolve(id string, incoming bool) error {
	changed, ok := s.Pending[id]
	if !ok {
		return errors.New("no pending change for this entry")
	}
	prior, known := s.Current.Entries[id]
	if !incoming && known && prior.Kind == models.Bundle {
		return errors.New("disable the skill or review the new bundle")
	}
	switch {
	case incoming:
		delete(s.Overrides, id)
		delete(s.Excluded, id)
	case !known:
		if err := s.Exclude(id); err != nil {
			return err
		}
	case s.Overrides[id] == "":
		if err := s.Correct(id, prior.Content); err != nil {
			return err
		}
	}
	if !incoming && known && (changed.Kind == "" || !SamePortablePolicy(prior.Entry, changed.Entry)) {
		if s.Kept == nil {
			s.Kept = map[string]ModuleEntry{}
		}
		s.Kept[id] = changed
	} else {
		delete(s.Kept, id)
	}
	s.acceptRevision(id, incoming, known, prior, changed)
	return nil
}

func (s *ModuleState) acceptRevision(id string, incoming, known bool, prior, changed ModuleEntry) {
	prev := s.Current
	s.Current.Entries = maps.Clone(prev.Entries)
	s.Current.ReviewAfterRepair = maps.Clone(prev.ReviewAfterRepair)
	delete(s.Current.ReviewAfterRepair, id)
	s.Previous = &prev
	if changed.Kind == "" {
		if incoming {
			delete(s.Current.Entries, id)
		}
	} else if incoming || known && SamePortablePolicy(prior.Entry, changed.Entry) {
		s.Current.Entries[id] = changed
	}
	if s.PendingCommit != "" && s.PendingCommit != prev.Commit && !reflect.DeepEqual(prev.Entries, s.Current.Entries) {
		s.Current.LocalSnapshot = true
	}
	delete(s.Pending, id)
	if len(s.Pending) == 0 && len(s.ExcludedChanges) == 0 {
		s.PendingCommit = ""
	}
}
