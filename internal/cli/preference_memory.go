package cli

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// MemorySuggestion holds the private, unapproved copy shown in Memories.
type MemorySuggestion struct {
	note  models.Memory
	prefs config.Settings
	key   string
	repo  os.FileInfo
	next  service.Preferences
	found bool
}

// Proposal returns the proposed preference without its source note contents.
func (s MemorySuggestion) Proposal() service.Preference {
	if len(s.next.Items) == 0 {
		return service.Preference{}
	}
	rule := s.next.Items[len(s.next.Items)-1]
	memory := *rule.Memory
	rule.Memory = &memory
	return rule
}

// SuggestFromMemory prepares one proposal from the same settings and exact
// private record displayed in the browser. No agent is given a recipient grant.
func SuggestFromMemory(
	ctx context.Context,
	open OpenStore,
	settings config.Settings,
	note models.Memory,
) (MemorySuggestion, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return MemorySuggestion{}, err
	}
	if !reflect.DeepEqual(prefs, settings) || open == nil {
		return MemorySuggestion{}, errors.New("settings changed, reopen Cairn")
	}
	repo, err := checkoutInfo(w.Repo)
	if err != nil {
		return MemorySuggestion{}, errors.New("cannot verify the project directory")
	}
	if !hasProjectAgent(prefs) {
		return MemorySuggestion{}, errors.New("connect a project agent first")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return MemorySuggestion{}, err
	}
	defer db.DB.Close()
	current, err := db.Get(ctx, note.ID)
	if err != nil || !reflect.DeepEqual(current, note) {
		return MemorySuggestion{}, errors.New("memory changed, reopen Memories")
	}
	key := w.accessFile()
	rules, err := db.Preferences(ctx, key)
	if err != nil {
		return MemorySuggestion{}, err
	}
	added, err := suggestRule(w.Project, current, &rules)
	if err != nil {
		return MemorySuggestion{}, err
	}
	if !added {
		return MemorySuggestion{}, errors.New("already in Project preferences")
	}
	return MemorySuggestion{note: current, prefs: prefs, key: key, repo: repo, next: rules}, nil
}

func hasProjectAgent(prefs config.Settings) bool {
	return slices.ContainsFunc(service.ProjectAgents(), func(tool string) bool {
		return slices.Contains(prefs.Portable.Providers, tool)
	})
}

func suggestRule(project string, note models.Memory, rules *service.Preferences) (bool, error) {
	if note.Expiry != nil {
		return false, errors.New("a project preference cannot preserve a memory expiry")
	}
	if note.Source.Tool == claudeTool && note.Source.Format == "auto-memory" {
		// Check the whole source before excluding metadata from the proposal.
		if !eligibleMemory(note, models.Scope{Project: project}) {
			return false, errors.New("choose an unrestricted memory from the current project")
		}
		body, err := claude.FeedbackBody(note.Content)
		if err != nil {
			return false, err
		}
		note.Content = body
	}
	return rules.SuggestMemory(project, note)
}

// On Windows Stat on the open directory captures its ID before it can move.
func checkoutInfo(repo string) (os.FileInfo, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Stat(".")
}

func (s MemorySuggestion) current() bool {
	prefs, w, err := reviewProject()
	if err != nil || w.accessFile() != s.key || !reflect.DeepEqual(prefs, s.prefs) {
		return false
	}
	info, err := checkoutInfo(w.Repo)
	return err == nil && os.SameFile(info, s.repo)
}

// Save rechecks the approval and records only the reviewed pending suggestion.
func (s MemorySuggestion) Save(ctx context.Context, open OpenStore) error {
	return s.commit(ctx, open, false)
}

// Hide skips this wording in future discoveries for this checkout. An
// explicit request from Memories can still create a private suggestion.
func (s MemorySuggestion) Hide(ctx context.Context, open OpenStore) error {
	if !s.found {
		return errors.New("choose a discovered preference")
	}
	return s.commit(ctx, open, true)
}

func (s MemorySuggestion) commit(ctx context.Context, open OpenStore, hide bool) error {
	if open == nil || !s.current() {
		return errors.New("project access or settings changed, reopen Memories")
	}
	db, err := open(ctx, s.prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if !s.current() {
		return errors.New("project access or settings changed, reopen Memories")
	}
	if s.found {
		return db.ReviewFoundPreference(ctx, s.key, s.next, s.note, hide)
	}
	return db.SaveMemorySuggestion(ctx, s.key, s.next, s.note)
}
