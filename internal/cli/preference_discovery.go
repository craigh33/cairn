package cli

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// FoundPreference groups equivalent wording without merging the notes.
// Choose one exact source before saving a private suggestion.
type FoundPreference struct {
	Sources []MemorySuggestion
}

// DiscoverPreferences reads only the approved checkout's exact project
// scope. The returned previews never enter the saved list or startup hooks.
func (r PreferenceReview) DiscoverPreferences(ctx context.Context, open OpenStore) ([]FoundPreference, bool, error) {
	prefs, w, err := r.currentProject()
	if err != nil {
		return nil, false, err
	}
	if open == nil || !hasProjectAgent(prefs) {
		return nil, false, errors.New("connect a project agent first")
	}
	repo, err := checkoutInfo(w.Repo)
	if err != nil {
		return nil, false, errors.New("cannot verify the project directory")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return nil, false, err
	}
	defer db.DB.Close()
	notes, partial, err := db.PreferenceNotes(ctx, w.Project)
	if err != nil {
		return nil, false, err
	}
	base := MemorySuggestion{prefs: prefs, key: r.binding, repo: repo, next: r.Preferences, found: true}
	groups, texts := groupRules(w.Project, notes, base)
	seen, err := db.ReviewedWording(ctx, r.binding, texts)
	if err != nil {
		return nil, false, err
	}
	if !base.current() {
		return nil, false, errors.New("project access or settings changed, reopen project preferences")
	}
	return slices.DeleteFunc(groups, func(group FoundPreference) bool {
		return seen[group.Sources[0].Proposal().Text]
	}), partial, nil
}

func groupRules(project string, notes []models.Memory, base MemorySuggestion) ([]FoundPreference, []string) {
	var groups []FoundPreference
	var texts []string
	for _, note := range notes {
		tool := note.Source.Tool
		if tool != manualTool && tool != agentName && !slices.Contains(base.prefs.Portable.Providers, tool) {
			continue
		}
		plan := base
		plan.note = note
		if added, err := suggestRule(project, note, &plan.next); err != nil || !added {
			continue
		}
		text := plan.Proposal().Text
		i := slices.IndexFunc(texts, func(other string) bool { return strings.EqualFold(text, other) })
		if i < 0 {
			i = len(groups)
			groups = append(groups, FoundPreference{})
			texts = append(texts, text)
		}
		groups[i].Sources = append(groups[i].Sources, plan)
	}
	return groups, texts
}
