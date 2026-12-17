package cli

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/pkg/service"
)

// ProjectPlan reviews one checkout-wide memory grant and the selected agents'
// built-in skills and hooks. It never imports or distributes other bundles.
type ProjectPlan struct {
	Project  string
	Memories int
	Synced   string

	snapshot switchSnapshot
	choices  []SwitchOptions
	apply    func() error
}

// Changed includes local approvals even when the files already match.
func (p ProjectPlan) Changed() bool {
	return p.snapshot.bind || p.snapshot.NeedsApproval()
}

// Apply rechecks every selected agent together before the first write.
func (p ProjectPlan) Apply() error { return p.apply() }

// PrepareProjectSetup checks a single project and previews a shared file plan.
// The selection is copied so UI changes cannot alter a pending approval.
func PrepareProjectSetup(ctx context.Context, selections []SwitchOptions, open OpenStore) (ProjectPlan, error) {
	choices := slices.Clone(selections)
	if err := checkSetupChoices(choices); err != nil {
		return ProjectPlan{}, err
	}
	s, err := setupSnapshot(ctx, choices, open)
	if err != nil {
		return ProjectPlan{}, err
	}
	return ProjectPlan{
		Project:  s.workspace.Project,
		Memories: s.memories,
		Synced:   s.synced,
		snapshot: s,
		choices:  choices,
		apply: func() error {
			current, readErr := setupSnapshot(context.WithoutCancel(ctx), choices, open)
			if readErr != nil || !reflect.DeepEqual(s, current) {
				return errors.New("project, access or files changed, review setup again")
			}
			return s.commit()
		},
	}, nil
}

func checkSetupChoices(choices []SwitchOptions) error {
	if len(choices) == 0 {
		return errors.New("choose at least one agent")
	}
	for i, choice := range choices {
		if choice.Project != choices[0].Project || choice.Synced != choices[0].Synced {
			return errors.New("choose one project for all agents")
		}
		if !choice.Recall || !slices.Contains(service.ProjectAgents(), choice.Tool) {
			return errors.New("choose memory access for Claude Code, Codex or Antigravity")
		}
		for _, prior := range choices[:i] {
			if prior.Tool == choice.Tool {
				return fmt.Errorf("choose one level for %s", choice.Tool)
			}
		}
	}
	return nil
}

func setupSnapshot(ctx context.Context, choices []SwitchOptions, open OpenStore) (switchSnapshot, error) {
	s, err := choices[0].begin(ctx, open)
	if err != nil {
		return s, err
	}
	w := s.workspace
	prior, _, err := s.receipts.ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil {
		return s, err
	}
	var startup []string
	for _, choice := range choices {
		s.workspace.Tool = choice.Tool
		ok, skillErr := s.queueRecall(ctx)
		if skillErr != nil {
			return s, skillErr
		}
		if !ok {
			return s, fmt.Errorf("cannot set up %s: %s", choice.Tool, strings.Join(s.Notices, " · "))
		}
		if choice.OnStart || choice.Capture {
			if err = s.enableStartup(choice.Capture, choice.Tool+":memory"); err != nil {
				return s, err
			}
			startup = append(startup, choice.Tool)
		}
	}
	if err = s.inspectRecall(ctx, open); err != nil {
		return s, err
	}
	s.bind = w.Project != s.prefs.Machine.Project || w.Repo != s.prefs.Machine.Repository
	err = s.stageGrant(prior, startup...)
	return s, err
}
