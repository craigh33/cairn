package cli

import (
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (p *SourcePlan) updatePin(l *moduleLibrary, prior, next models.Plugin) error {
	opts := p.options
	if opts.Alias == "" || prior.Path != next.Path || len(opts.Modules) != len(prior.Modules) {
		return errors.New("update a pin using the same alias, repository path and every subscribed module")
	}
	if opts.projectSet || opts.Project != "" || opts.Entries != nil || opts.Providers != nil || opts.Skills ||
		opts.ReviewRevisions {
		return errors.New("update a pin separately from changes to scope or access")
	}
	for _, choice := range prior.Modules {
		existing := l.find(prior.ID + "/" + choice.ID)
		if existing == nil || !existing.trusted || existing.State.Paused ||
			existing.Grant.Folder != p.folder || !slices.Contains(opts.Modules, choice.ID) ||
			!strings.EqualFold(existing.State.Current.Commit, prior.Ref) || len(existing.State.Pending) > 0 {
			return errors.New(
				"resolve pending changes and verify every subscribed module and folder before updating a pin",
			)
		}
		if override, ok := opts.Selections[choice.ID]; ok && !reflect.DeepEqual(override, choice) {
			return errors.New("keep the existing module choices during a pin update")
		}
	}
	p.PreviousPin = prior.Ref
	return nil
}

func (s *subscription) acceptsBinding(next subscription, previousPin string) bool {
	if !s.bound {
		return false
	}
	if previousPin != "" {
		if !s.trusted || s.Plugin.Ref != previousPin || !isPin(next.Plugin.Ref) ||
			!reflect.DeepEqual(s.Choice, next.Choice) {
			return false
		}
		next.Plugin.Ref = previousPin
	}
	return s.binding() == next.binding()
}

func validatePinUpdate(snapshot modules.Snapshot, old *subscription, next service.ModuleVersion) error {
	if !snapshot.IsAncestor(old.State.Current.Commit) {
		return errors.New("new pin does not descend from the approved commit")
	}
	for id, entry := range next.Entries {
		if before, ok := old.State.Current.Entries[id]; ok && !service.SamePortablePolicy(before.Entry, entry.Entry) {
			return errors.New("source restrictions changed, review a separate connection")
		}
	}
	return nil
}
