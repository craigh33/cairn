package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// SwitchOptions selects the destination and optional project memory access.
type SwitchOptions struct {
	Tool    string
	Project string
	Synced  bool // Recheck a suggestion selected from the project list.
	Recall  bool
	OnStart bool
	Capture bool
}

// SwitchPlan keeps the portable and destination previews together under one approval.
type SwitchPlan struct {
	Updates

	Library  Review
	Project  string
	Tool     string
	Skills   []string
	Recall   bool
	OnStart  bool
	Capture  bool
	Bind     bool
	Memories int
	Synced   string // Optional alternative when the selected scope is empty.
	apply    func() error
}

// Changed includes local authorisations and receipts even if the files already match.
func (s SwitchPlan) Changed() bool { return s.Bind || len(s.Library.Files()) > 0 || s.NeedsApproval() }

// Apply rechecks the whole selection before updating any files.
func (s SwitchPlan) Apply() error { return s.apply() }

type switchSnapshot struct {
	pendingFiles

	library                        *filesystem.Plan
	grant                          projectGrant
	bind, recall, onStart, capture bool
	skills                         []string
	memories                       int
	synced                         string
	sources                        []models.Artifact
}

// PrepareSwitch builds a deterministic preview for the current repository only.
func PrepareSwitch(ctx context.Context, opts SwitchOptions, open OpenStore) (SwitchPlan, error) {
	stamp := time.Now().UTC()
	snapshot, err := opts.preview(ctx, stamp, open)
	if err != nil {
		return SwitchPlan{}, err
	}
	return SwitchPlan{
		Updates:  snapshot.Updates,
		Library:  Review{plan: snapshot.library, Destination: snapshot.workspace.Root},
		Project:  snapshot.workspace.Project,
		Tool:     opts.Tool,
		Skills:   snapshot.skills,
		Recall:   snapshot.recall,
		OnStart:  snapshot.onStart,
		Capture:  snapshot.capture,
		Bind:     snapshot.bind,
		Memories: snapshot.memories,
		Synced:   snapshot.synced,
		apply: func() error {
			now, readErr := opts.preview(context.WithoutCancel(ctx), stamp, open)
			if readErr != nil || !reflect.DeepEqual(snapshot, now) {
				return errors.New("project, skill or destination changed, review again")
			}
			return snapshot.commit()
		},
	}, nil
}

func (s *switchSnapshot) commit() error {
	if err := applyPlan(s.library); err != nil {
		return err
	}
	if err := s.Review.Apply(); err != nil {
		if len(s.library.Paths()) == 0 {
			return fmt.Errorf("project setup incomplete, inspect the checkout and preview again: %w", err)
		}
		return fmt.Errorf("library saved, review the project again: %w", err)
	}
	if s.bind {
		if err := s.prefs.Change(config.ProjectKey, s.workspace.Project+"="+s.workspace.Repo); err != nil {
			return err
		}
		if err := s.prefs.Save(config.ProjectKey); err != nil {
			return errors.New("files saved, review again to bind this repository")
		}
	}
	if err := applyPlan(s.receipts); err != nil {
		return errors.New("files saved, review again to record local approval")
	}
	return nil
}

func (o SwitchOptions) begin(ctx context.Context, open OpenStore) (switchSnapshot, error) {
	var s switchSnapshot
	prefs, err := config.ReadSettings("")
	if err != nil {
		return s, err
	}
	if !slices.Contains(service.ProjectAgents(), o.Tool) || !slices.Contains(prefs.Portable.Providers, o.Tool) {
		return s, errors.New("enable the target in Settings and choose claude, codex or antigravity")
	}
	w, err := currentProject(prefs, o.Project)
	if err != nil {
		return s, err
	}
	w.Tool = o.Tool
	if o.Synced {
		current := w
		current.Project = prefs.Machine.Project
		if prefs.Machine.Repository != current.Repo || syncedProject(ctx, prefs, current, open) != w.Project {
			return s, errors.New("synced project changed, reopen Switch agent")
		}
	}
	s.pendingFiles, err = w.startUpdates()
	if err != nil {
		return s, err
	}
	s.grant, err = w.grant(s.prefs)
	if err != nil {
		return s, err
	}
	s.library = filesystem.NewPlan(w.Root)
	if err = profile().CheckPath(w.Root); err != nil {
		return s, err
	}
	return s, ctx.Err()
}

func (o SwitchOptions) preview(ctx context.Context, stamp time.Time, open OpenStore) (switchSnapshot, error) {
	s, err := o.begin(ctx, open)
	if err != nil {
		return s, err
	}
	w := s.workspace
	s.items, err = dotfiles.ProjectSkills(ctx, w.Root, w.Project)
	if err != nil {
		return s, err
	}
	if err = s.collect(ctx, stamp); err != nil {
		return s, err
	}
	return o.withAccess(ctx, s, open)
}

func (o SwitchOptions) withAccess(ctx context.Context, s switchSnapshot, open OpenStore) (switchSnapshot, error) {
	w, prefs := s.workspace, s.prefs
	prior, _, err := s.receipts.ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil {
		return s, err
	}
	o.OnStart = o.OnStart || o.Capture
	if o.Recall || o.OnStart {
		if err = s.enableRecall(ctx, open, prior, o.OnStart); err != nil {
			return s, err
		}
	}
	if o.OnStart {
		if !s.recall {
			return s, fmt.Errorf("review the Cairn skill before enabling startup: %s", strings.Join(s.Notices, " · "))
		}
		if err = s.enableStartup(o.Capture, "--with-memory without --on-start or --capture"); err != nil {
			return s, err
		}
	}
	s.bind = (s.recall || len(s.skills) > 0) &&
		(w.Project != prefs.Machine.Project || w.Repo != prefs.Machine.Repository)
	if s.bind && w.Repo == prefs.Machine.Repository {
		s.Notices = append(s.Notices, "Changing the project keeps notes, preferences and handoffs separate.")
	}
	if !s.recall && bytes.Equal(prior, s.grant.access) {
		s.retainedHooks(nil)
		s.Notices = append(
			s.Notices,
			"Existing project memory approval applies here. Revoke with cairn agent disconnect.",
		)
	}
	return s, ctx.Err()
}

func (s *switchSnapshot) enableRecall(ctx context.Context, open OpenStore, old []byte, startup bool) error {
	ok, err := s.queueRecall(ctx)
	if err != nil || !ok {
		return err
	}
	if err = s.inspectRecall(ctx, open); err != nil {
		return err
	}
	if startup {
		return s.stageGrant(old, s.workspace.Tool)
	}
	return s.stageGrant(old)
}

func (s *switchSnapshot) queueRecall(ctx context.Context) (bool, error) {
	w := s.workspace
	before := len(s.Matches)
	err := s.queueWithReceipt(ctx, w.recallSkill(), w.Tool, recallReceipt)
	return len(s.Matches) > before, err
}

func (s *switchSnapshot) inspectRecall(ctx context.Context, open OpenStore) error {
	w := s.workspace
	if open == nil {
		return errors.New("private storage unavailable")
	}
	prefs := s.prefs
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	notes, err := db.List(ctx, models.Scope{Project: w.Project})
	if err != nil {
		return err
	}
	vault := approvedVault(prefs, w, cmdSearch)
	notes = activeMemories(ctx, prefs, notes)
	notes = append(notes, projectModules(ctx, prefs, db, models.Scope{Project: w.Project}, cmdSearch)...)
	for _, n := range notes {
		if _, ok := vault.candidate(ctx, n, models.Scope{Project: w.Project}, ""); ok {
			s.memories++
		}
	}
	s.recall = true
	if s.memories == 0 {
		project, dir := checkoutScope(prefs, w)
		if project != "" && hasSyncedTopic(ctx, prefs, db, models.Scope{Project: project}, dir) {
			s.synced = project
		}
	}
	return ctx.Err()
}

func (s *switchSnapshot) stageGrant(old []byte, startup ...string) error {
	w := s.workspace
	name := w.checkoutHintPath()
	prior, _, err := s.receipts.ReadLimit(name, setupFileLimit)
	if err != nil {
		return err
	}
	data, err := json.Marshal(checkoutHint{Project: w.Project, Checkout: s.grant.checkout, Storage: s.grant.storage})
	if err != nil {
		return err
	}
	if err = s.receipts.Add(models.File{Path: name, Data: data}, prior); err != nil {
		return err
	}
	choice, found, err := s.receipts.ReadLimit(w.projectFile(), setupFileLimit)
	if err != nil {
		return err
	}
	var local projectChoice
	if found && json.Unmarshal(choice, &local) == nil && !local.Skipped && local.Project != w.Project &&
		local.Checkout == s.grant.checkout && local.Storage == s.grant.storage {
		if err = s.receipts.Add(models.File{Path: w.projectFile(), Data: data}, choice); err != nil {
			return err
		}
	}
	if bytes.Equal(old, s.grant.access) {
		s.retainedHooks(startup)
		return nil
	}
	// Drop stale hook approvals before reconnecting. Switching back to a
	// previous checkout or database must not make those hooks active again.
	if err = w.disableStartup(s.receipts, startup...); err != nil {
		return err
	}
	return s.receipts.Add(models.File{Path: w.accessFile(), Data: s.grant.access}, old)
}

func (s *switchSnapshot) loadSource(ctx context.Context) error {
	w := s.workspace
	source := claudeTool
	if w.Tool == claudeTool {
		source = codexTool
	}
	if slices.Contains(s.prefs.Portable.Providers, source) {
		if !safeProfile(source) {
			return errors.New("choose a provider profile without links")
		}
		reader, err := (transfer{from: source, repo: w.Repo, project: w.Project}).reader(io.Discard)
		if err != nil {
			return err
		}
		s.sources, err = reader.Skills(ctx, models.Scope{Project: w.Project})
		if err != nil {
			return fmt.Errorf("cannot check %s project skills: %w", source, err)
		}
	}
	return nil
}

func (s *switchSnapshot) collect(ctx context.Context, stamp time.Time) error {
	if err := s.loadSource(ctx); err != nil {
		return err
	}
	w := s.workspace
	candidates := s.candidates(stamp)
	var changes []models.Artifact
	for _, item := range candidates {
		before := len(s.Matches)
		if err := s.queue(ctx, item, w.Tool); err != nil {
			return err
		}
		if before == len(s.Matches) {
			continue
		}
		label := item.Path + " · " + item.Source.Tool
		if item.Activation != "" {
			label += " · " + item.Activation
		}
		s.skills = append(s.skills, label)
		for _, warning := range item.Warnings {
			s.Notices = append(s.Notices, item.Path+" · "+warning)
		}
		tools := Destinations(item)
		if slices.Contains(tools, w.Tool) {
			continue
		}
		item.Extensions = maps.Clone(item.Extensions)
		if s.library.Exists(item.Path) {
			setDestinations(&item.Entry, append(tools, w.Tool))
			item.Updated = stamp
		} else {
			item.Extensions[managedKey] = item.Source.Tool + "," + w.Tool
		}
		changes = append(changes, item)
	}
	return dotfiles.StageSkills(s.library, changes)
}

func (s *switchSnapshot) candidates(stamp time.Time) []models.Artifact {
	w := s.workspace
	var candidates []models.Artifact
	seen := map[string]bool{}
	for _, item := range s.items {
		seen[item.Path] = true
		if path.Base(item.Path) == agentName {
			s.Notices = append(s.Notices, "cairn · reserved for memory access")
			continue
		}
		if item.Source.Tool == w.Tool && !slices.Contains(Destinations(item), w.Tool) {
			continue
		}
		if !s.matchSource(item) {
			continue
		}
		candidates = append(candidates, item)
	}
	for _, item := range s.sources {
		if seen[item.Path] || path.Base(item.Path) == agentName {
			continue
		}
		if s.library.Exists(item.Path) {
			s.Notices = append(s.Notices, item.Path+" · untracked library files")
			continue
		}
		item.Extensions = maps.Clone(item.Extensions)
		item.Extensions[managedKey] = item.Source.Tool
		item.Revision, item.Updated = 1, stamp
		candidates = append(candidates, item)
	}
	return candidates
}

func (s *switchSnapshot) matchSource(item models.Artifact) bool {
	for _, source := range s.sources {
		if source.ID != item.ID {
			if item.Source.Tool != s.workspace.Tool && source.Path == item.Path {
				s.Notices = append(s.Notices, item.Path+" · different source in library")
				return false
			}
			continue
		}
		if !reflect.DeepEqual(source.Files, item.Files) || source.Activation != item.Activation ||
			!slices.Equal(source.Targets, item.Targets) {
			s.Notices = append(s.Notices, item.Path+" · source differs from library")
			return false
		}
	}
	return true
}
