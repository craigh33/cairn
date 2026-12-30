package cli

import (
	"context"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ImportGroup is an explicit selection from a single scan and destination.
// Private notes are copied to dotfiles only under a reviewed sync policy.
type ImportGroup struct {
	workspace Workspace
	source    string
	topics    bool
	items     []models.Artifact
	ids       []string
	storage   string
}

// GroupImport retains only selected items, including companions of selected skills.
func (w Workspace) GroupImport(
	prefs config.Settings,
	items []models.Artifact,
	ids []string,
	source string,
	topics bool,
) (ImportGroup, error) {
	selectItems := service.Select
	if source != "" {
		selectItems = service.SelectSources
	}
	selected, err := selectItems(items, ids)
	if err != nil {
		return ImportGroup{}, err
	}
	if len(selected) != len(ids) || (topics && (w.Tool != claudeTool || source == "")) {
		return ImportGroup{}, errors.New("ambiguous import selection")
	}
	for _, item := range selected {
		if item.Scope.Project != w.Project || (item.Kind == models.Note) != (source != "") {
			return ImportGroup{}, errors.New("review notes and configuration separately in the current scope")
		}
	}
	return ImportGroup{
		workspace: w,
		source:    source,
		topics:    topics,
		items:     cloneSelection(selected),
		ids:       slices.Clone(ids),
		storage:   prefs.StorageID(),
	}, nil
}

// ErrImportSync means the private save succeeded but publication needs a retry.
var ErrImportSync = errors.New("sync incomplete, refresh to retry")

// GroupReview holds a read-only preview for one approval.
type GroupReview struct {
	Portable                Review
	New, Unchanged, Skipped int
	Duplicates, Conflicts   int
	SyncNotice              string

	local      bool
	generation string
	providers  []string
	filters    map[string]service.DeliveryFilter

	notes     NoteReview
	group     ImportGroup
	keep      bool
	decisions map[string]service.ImportDecision
}

// SyncNoticeWithNames labels recipients without changing the reviewed sync targets.
func (r GroupReview) SyncNoticeWithNames(names func([]string) string) string {
	switch {
	case len(r.providers) > 0:
		return "Eligible notes will sync to .cairn and " + names(slices.Clone(r.providers)) + ", subject to filters."
	case r.local:
		return "Eligible notes will also go to .cairn. No connected agents."
	default:
		return ""
	}
}

func (g ImportGroup) current(ctx context.Context) (config.Settings, error) {
	prefs, err := config.ReadSettings("")
	w := g.workspace
	manual := w.Tool == manualTool && g.source != "" && !g.topics
	if err != nil || prefs.StorageID() != g.storage || w.Root != prefs.Config.Root ||
		(!manual && !slices.Contains(prefs.Enabled(), w.Tool)) {
		return config.Settings{}, errors.New("settings changed, reopen Providers")
	}
	project, repo := prefs.Machine.Project, prefs.Machine.Repository
	if current, issue := currentProject(prefs, ""); issue == nil && current.bound {
		project, repo = current.Project, current.Repo
	}
	if w.Project != project || w.Repo != repo {
		return config.Settings{}, errors.New("settings changed, reopen Providers")
	}
	var items []models.Artifact
	switch {
	case g.topics:
		items, err = w.Topics(ctx, g.source, io.Discard)
	case g.source != "":
		items, err = w.ReviewedFile(g.source)
	default:
		err = w.transfer().checkSelectedSource(ctx, g.items, g.ids)
		return prefs, err
	}
	if err == nil {
		items, err = service.SelectSources(items, g.ids)
	}
	if err != nil || !reflect.DeepEqual(g.items, items) {
		return config.Settings{}, errors.New("source changed, scan again")
	}
	return prefs, ctx.Err()
}

// Preview validates the original source and uses the same plans as scripted imports.
// Release the portable review when the preview is replaced or closed.
func (g ImportGroup) Preview(ctx context.Context, open OpenStore, keep bool) (GroupReview, error) {
	prefs, err := g.current(ctx)
	if err != nil {
		return GroupReview{}, err
	}
	r := GroupReview{group: g, keep: keep}
	w := g.workspace
	if g.source == "" {
		w.KeepDuplicates = keep
		r.Portable, err = w.Prepare(ctx, g.items, g.ids, "", io.Discard)
		countActions(&r, r.Portable.decisions)
		return r, err
	}
	if open == nil {
		return r, errors.New("private store unavailable")
	}
	access, _, err := readAccess(prefs)
	if err != nil {
		return r, err
	}
	r.local, r.generation, r.providers, r.filters = access.Local, access.Generation, access.Providers, access.Filters
	r.SyncNotice = r.SyncNoticeWithNames(func(tools []string) string { return strings.Join(tools, ", ") })
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return r, err
	}
	defer db.DB.Close()
	r.notes, err = w.PrepareSelection(ctx, db, g.items, g.ids, g.file())
	rows, check := r.notes.decisions(g.items, err, keep)
	if check != nil {
		return r, check
	}
	countActions(&r, rows)
	if errors.Is(err, ErrPrivateEditKept) {
		d := rows[0]
		d.Action = "keep private edit"
		r.decisions[d.ID] = service.ImportDecision(d)
	}
	return r, err
}

func (g ImportGroup) file() string {
	if g.topics {
		return ""
	}
	return g.source
}

func countActions[D service.PortableDecision | service.PrivateDecision](r *GroupReview, rows []D) {
	r.decisions = make(map[string]service.ImportDecision, len(rows))
	for _, row := range rows {
		d := service.ImportDecision(row)
		r.decisions[d.ID] = d
		switch d.Action {
		case service.PortableUnchanged:
			r.Unchanged++
		case service.PortableConflict:
			r.Conflicts++
		case service.PortableNew:
			r.New++
		case service.PortableDuplicate:
			r.Duplicates++
		}
	}
	switch {
	case r.Conflicts > 0:
		r.New = 0
	case r.keep:
		r.New += r.Duplicates
	default:
		r.Skipped = r.Duplicates
	}
}

// Save commits this selection only, after checking the same scope, inputs and baselines.
func (r GroupReview) Save(ctx context.Context, open OpenStore) error {
	if r.New == 0 || r.Conflicts > 0 {
		return errors.New("no approved changes")
	}
	prefs, err := r.group.current(ctx)
	if err != nil {
		return err
	}
	if r.group.source == "" {
		return r.Portable.ApplyContext(ctx)
	}
	if open == nil {
		return errors.New("private store unavailable")
	}
	access, _, err := readAccess(prefs)
	if err != nil || r.generation != access.Generation || !slices.Equal(r.providers, access.Providers) ||
		!reflect.DeepEqual(r.filters, access.Filters) || r.local != access.Local {
		return errors.New("sync settings changed, review the import again")
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if err = r.notes.SaveSelection(ctx, db, r.group.file(), r.keep); err != nil {
		return err
	}
	if (r.local || len(r.providers) > 0) && SyncAfterSave(ctx, prefs.Config, db) != nil {
		return ErrImportSync
	}
	return nil
}

// Items returns the reviewed source records, without unselected siblings.
func (g ImportGroup) Items() []models.Artifact { return cloneSelection(g.items) }

// Reason explains a classification without revealing another entry's contents.
func (r GroupReview) Reason(id string) string { return r.decisions[id].Reason }

// Action describes the decision for a selected item, including duplicate policy.
func (r GroupReview) Action(id string) string {
	action := r.decisions[id].Action
	if action == "" {
		return service.PortableUnchanged
	}
	if r.Conflicts > 0 && (action == service.PortableNew || action == service.PortableDuplicate) {
		return "pending"
	}
	if action == service.PortableDuplicate {
		if r.keep {
			return "keep duplicate"
		}
		return "skip duplicate"
	}
	return action
}
