package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

// MemoryHistory describes a single live memory. Revisions are newest first.
type MemoryHistory struct {
	ID                 string                `json:"id"`
	Gap                bool                  `json:"gap"`
	Revisions          []repository.Revision `json:"revisions"`
	live               ModuleMemory
	store, stream, key string
	library            moduleLibrary
}

// ReadMemoryHistory never opens a writer or fetches an upstream source.
func ReadMemoryHistory(ctx context.Context, prefs config.Settings, open OpenStore, id string) (MemoryHistory, error) {
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return MemoryHistory{}, err
	}
	defer db.DB.Close()
	return memoryHistory(ctx, prefs, db, id)
}

func memoryHistory(ctx context.Context, prefs config.Settings, db *repository.Notes, id string) (MemoryHistory, error) {
	h := MemoryHistory{ID: id}
	store, err := db.StoreID(ctx)
	if err != nil {
		return h, err
	}
	h.store = store
	var version int64
	switch parts := strings.Split(id, "/"); len(parts) {
	case 1:
		h.live.Note, err = db.Get(ctx, id)
		if err != nil {
			return h, err
		}
	case 3:
		h.library, err = loadModules(ctx, prefs, db)
		if err != nil {
			return h, err
		}
		sub := h.library.find(parts[0] + "/" + parts[1])
		if sub == nil || !sub.trusted || !sub.Choice.Enabled {
			return h, errors.New("memory requires an approved, enabled module")
		}
		n, ok := sub.State.Memory(parts[2])
		if !ok {
			return h, errors.New("no such enabled module memory")
		}
		h.live = ModuleMemory{Module: sub.key(), Note: n, Providers: sub.Choice.Providers}
		h.live.Pending = sub.State.MemoryPending(n.ID)
		h.stream = sub.historyStream(h.library.storage)
		version = sub.Version
	default:
		return h, errors.New("choose a local ID or alias/module/entry")
	}
	h.Revisions, err = db.Revisions(ctx, h.stream, h.live.Note)
	if err != nil {
		return h, err
	}
	if digestJSON(h.Revisions[0].Note) != digestJSON(h.live.Note) {
		return h, errors.New("current memory and retained version differ, refresh and review again")
	}
	if h.stream != "" && h.Revisions[0].Recorded == "" {
		h.Revisions[0].Reason = "Module source"
		if h.library.find(h.live.Module).State.Overrides[h.live.Note.ID] != "" {
			h.Revisions[0].Reason = "Private correction"
		}
	}
	var stamps []string
	var last int64
	for _, r := range slices.Backward(h.Revisions) {
		h.Gap = h.Gap || r.Recorded == "" || r.Version != last+1
		stamps = append(stamps, digestJSON(r.Note))
		last = r.Version
	}
	h.key = digestJSON([]any{prefs.StorageID(), h.store, h.stream, version, h.live, h.Revisions, stamps})
	return h, nil
}

func (h MemoryHistory) retained(version int64) (repository.Revision, error) {
	for _, r := range h.Revisions {
		if r.Version == version {
			return r, nil
		}
	}
	return repository.Revision{}, errors.New("version not retained")
}

func (h MemoryHistory) compare(from, to int64) (string, error) {
	a, err := h.retained(from)
	if err != nil {
		return "", err
	}
	b, err := h.retained(to)
	if err != nil {
		return "", err
	}
	diff := udiff.Unified(a.Summary(), b.Summary(), a.Note.Content, b.Note.Content)
	return reviewText(cmp.Or(diff, "No text changes")), nil
}

func (h MemoryHistory) current(ctx context.Context, open OpenStore) (MemoryHistory, config.Settings, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return MemoryHistory{}, prefs, err
	}
	fresh, err := ReadMemoryHistory(ctx, prefs, open, h.ID)
	if err == nil && (h.key == "" || h.key != fresh.key) {
		err = errors.New("memory history changed, reopen history")
	}
	return fresh, prefs, err
}

// Diff compares only the two explicitly selected, still retained versions.
func (h MemoryHistory) Diff(ctx context.Context, open OpenStore, from, to int64) (string, error) {
	fresh, _, err := h.current(ctx, open)
	if err != nil {
		return "", err
	}
	return fresh.compare(from, to)
}

// RevisionPlan binds a restore or clear operation to one exact review.
type RevisionPlan struct {
	ID                string   `json:"id"`
	Version           int64    `json:"restore,omitempty"`
	Clear             bool     `json:"clear,omitempty"`
	Recipients        []string `json:"eligible,omitempty"`
	CommandRecipients []string `json:"command_recipients,omitempty"`
	ProjectRecall     string   `json:"project_recall,omitempty"`
	Portable          bool     `json:"portable,omitempty"`
	Code              string   `json:"approval"`
	summary           string
}

// Summary shows the local effect and possible future delivery, including a private diff on restore.
func (p RevisionPlan) Summary() string { return p.summary }

// Review previews restoring a retained version. Zero previews clearing previous versions.
func (h MemoryHistory) Review(ctx context.Context, open OpenStore, version int64) (RevisionPlan, error) {
	fresh, prefs, err := h.current(ctx, open)
	if err != nil {
		return RevisionPlan{}, err
	}
	return fresh.plan(ctx, prefs, version)
}

func (h MemoryHistory) plan(ctx context.Context, prefs config.Settings, version int64) (RevisionPlan, error) {
	p := RevisionPlan{ID: h.ID, Version: version, Clear: version == 0}
	switch {
	case len(h.Revisions) < 2 || h.store == "":
		return p, errors.New("no earlier versions retained")
	case p.Clear:
		p.summary = fmt.Sprintf(
			"Clear %d previous versions of %s? Keep the current memory, comparison data and backups.",
			len(h.Revisions)-1,
			h.ID,
		)
		p.Code = digestJSON([]any{h.key, p})[:16]
		return p, nil
	}
	target, err := h.retained(version)
	if err != nil || version == h.Revisions[0].Version {
		return p, errors.New("choose an earlier retained version")
	}
	if err = checkRetirement(prefs.Config.Root, h.ID); err != nil {
		return p, err
	}
	a, raw, err := readAccess(prefs)
	if err != nil || a.Store != "" && a.Store != h.store {
		return p, errors.New("review current memory sync settings first")
	}
	candidate := h.live
	candidate.Note.Content = target.Note.Content
	effect := "Create a new local revision under the current restrictions."
	eligible := portableCandidate(candidate.Note)
	switch {
	case candidate.Pending:
		eligible = false
		effect = "Save a private correction. The source remains unchanged. Resolve the pending change before delivery."
	case candidate.Module != "":
		effect = "Save a private correction. The source remains unchanged."
	case eligible && (a.Local || len(a.Providers) > 0):
		p.Portable = true
		effect += " Eligible for copying to .cairn."
	}
	var checkout ProjectSetup
	project := prefs.Machine.Project
	prefs.Config.ReadOnly = true
	switch {
	case candidate.Note.Expiry != nil && MemoryExpiries(ctx, prefs, []models.Memory{candidate.Note})[h.ID].Withheld:
		eligible = false
		effect += " The memory stays in Archive."
	case project != "" && eligibleMemory(candidate.Note, models.Scope{Project: project}):
		w := Workspace{Root: prefs.Config.Root, Repo: prefs.Machine.Repository, Project: project}
		checkout = projectSetup(prefs, w)
	}
	if checkout.Access &&
		(candidate.Module == "" || eligible && !slices.ContainsFunc(checkout.Agents, func(agent AgentSetup) bool {
			return !a.allows(agent.Tool, candidate)
		})) {
		p.ProjectRecall = checkout.Project
		effect += "\nProject recall · " + checkout.Project + " · Any local process in the approved checkout can search this note after sync."
	}
	if eligible {
		p.Recipients, p.CommandRecipients = a.recipients(candidate)
	}
	diff, err := h.compare(h.Revisions[0].Version, version)
	if err != nil {
		return p, err
	}
	p.summary = fmt.Sprintf(
		"Restore %s from v%d?\n%s\nStartup delivery after sync · %s\nExplicit command recall · %s\n%s",
		p.ID,
		p.Version,
		effect,
		cmp.Or(strings.Join(p.Recipients, ", "), "none"),
		cmp.Or(strings.Join(p.CommandRecipients, ", "), "none"),
		diff,
	)
	p.Code = digestJSON([]any{h.key, p, raw, checkout, checkout.grant.access})[:16]
	return p, nil
}

// Apply rechecks the live note, selected version, store and delivery permissions before changing anything.
func (p RevisionPlan) Apply(ctx context.Context, open OpenStore) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	if strings.Contains(p.ID, "/") {
		lock, lockErr := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
		if lockErr != nil {
			return lockErr
		}
		defer lock.Close()
	}
	db, err := GuardDelivery(open)(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	h, err := memoryHistory(ctx, prefs, db, p.ID)
	if err != nil {
		return err
	}
	next, err := h.plan(ctx, prefs, p.Version)
	if err != nil || p.Code == "" || p.Code != next.Code {
		return errors.New("memory or approvals changed, review again")
	}
	if next.Clear {
		return db.ClearRevisions(ctx, h.stream, h.Revisions)
	}
	target, err := h.retained(next.Version)
	if err != nil {
		return err
	}
	if sub := h.library.find(h.live.Module); sub != nil {
		if err = sub.State.Correct(h.live.Note.ID, target.Note.Content); err != nil {
			return err
		}
		sub.restore = &target
		err = h.library.save(ctx, prefs, db, []subscription{*sub})
	} else {
		err = db.RestoreRevision(ctx, h.live.Note, target)
	}
	if err != nil {
		return err
	}
	if err = SyncAfterSave(ctx, prefs.Config, db); err != nil {
		return errors.New("restored privately, retry cairn sync")
	}
	return nil
}

type historyOptions struct {
	diff                 []int64
	restore              int64
	approval             string
	clearHistory, asJSON bool
}

func historyCommand(open OpenStore) *cobra.Command {
	var o historyOptions
	cmd := &cobra.Command{Use: "history ID", Args: cobra.ExactArgs(1), SilenceUsage: true, SilenceErrors: true}
	f := cmd.Flags()
	f.Int64SliceVar(&o.diff, "diff", nil, "compare two versions, for example 1,3")
	f.Int64Var(&o.restore, "restore", 0, "restore text from this version")
	f.BoolVar(&o.clearHistory, "clear", false, "clear older versions of this memory")
	f.StringVar(&o.approval, "approve", "", "code from the exact restore or clear preview")
	f.BoolVar(&o.asJSON, "json", false, "print metadata without note text")
	cmd.MarkFlagsMutuallyExclusive("diff", "restore", "clear")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if f.Changed("diff") && (len(o.diff) != 2 || o.asJSON) || f.Changed("restore") && o.restore < 1 ||
			o.approval != "" && !o.clearHistory && o.restore == 0 {
			return errors.New("choose --diff A,B, --restore VERSION or --clear")
		}
		if err := o.run(cmd, open, args[0]); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func (o historyOptions) run(cmd *cobra.Command, open OpenStore, id string) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	h, err := ReadMemoryHistory(ctx, prefs, open, id)
	if err != nil {
		return err
	}
	switch {
	case len(o.diff) == 2:
		text, diffErr := h.compare(o.diff[0], o.diff[1])
		if diffErr != nil {
			return diffErr
		}
		_, err = fmt.Fprintln(out, text)
	case o.clearHistory || o.restore > 0:
		p, planErr := h.plan(ctx, prefs, o.restore)
		if planErr != nil {
			return planErr
		}
		return p.run(cmd, open, o.approval, o.asJSON)
	case o.asJSON:
		return writeJSON(out, h)
	default:
		var b strings.Builder
		for _, r := range h.Revisions {
			fmt.Fprintln(&b, r.Summary())
		}
		if h.Gap {
			b.WriteString("Earlier versions may be missing. Only retained versions are available.\n")
		}
		_, err = fmt.Fprint(out, b.String())
	}
	return err
}

func (p RevisionPlan) run(cmd *cobra.Command, open OpenStore, approval string, asJSON bool) error {
	if approval != "" {
		if p.Code != approval {
			return errors.New("memory or approvals changed, review again")
		}
		if err := p.Apply(cmd.Context(), open); err != nil {
			return err
		}
	}
	out := cmd.OutOrStdout()
	if asJSON {
		return writeJSON(out, p)
	}
	if approval == "" {
		_, err := fmt.Fprintln(out, p.Summary()+"\nConfirm with --approve "+p.Code)
		return err
	}
	_, err := fmt.Fprintln(out, "Updated history for", p.ID)
	return err
}
