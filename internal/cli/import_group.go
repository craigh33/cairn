package cli

import (
	"context"
	"errors"
	"io"
	"reflect"
	"slices"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ImportGroup is an explicit selection from a single scan and destination.
// Selections live in memory only. A private source can never become a Library write.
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
	selected, err := service.Select(items, ids)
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

// GroupReview holds a read-only preview for one approval.
type GroupReview struct {
	Portable                Review
	New, Unchanged, Skipped int
	Duplicates, Conflicts   int

	notes   NoteReview
	group   ImportGroup
	keep    bool
	actions map[string]string
}

func (g ImportGroup) current(ctx context.Context) (config.Settings, error) {
	prefs, err := config.ReadSettings("")
	w := g.workspace
	if err != nil || prefs.StorageID() != g.storage || w.Root != prefs.Config.Root ||
		w.Project != prefs.Machine.Project || w.Repo != prefs.Machine.Repository || !slices.Contains(prefs.Enabled(), w.Tool) {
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
		items, err = service.Select(items, g.ids)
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
	r := GroupReview{group: g, keep: keep, actions: make(map[string]string, len(g.ids))}
	w := g.workspace
	if g.source == "" {
		w.KeepDuplicates = keep
		r.Portable, err = w.Prepare(ctx, g.items, g.ids, "", io.Discard)
		for _, d := range r.Portable.decisions {
			countAction(&r, d.ID, d.Action)
		}
		return r, err
	}
	if open == nil {
		return r, errors.New("private store unavailable")
	}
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
	for _, d := range rows {
		countAction(&r, d.ID, d.Action)
	}
	if errors.Is(err, ErrPrivateEditKept) {
		r.actions[g.ids[0]] = "keep private edit"
	}
	if r.Conflicts != 0 {
		// No new or duplicate note can be processed while the group is blocked.
		r.New, r.Skipped = 0, 0
	}
	return r, err
}

func (g ImportGroup) file() string {
	if g.topics {
		return ""
	}
	return g.source
}

func countAction(r *GroupReview, id, action string) {
	r.actions[id] = action
	switch action {
	case service.PortableUnchanged:
		r.Unchanged++
	case service.PortableConflict:
		r.Conflicts++
	case service.PortableNew:
		r.New++
	case service.PortableDuplicate:
		r.Duplicates++
		if r.keep {
			r.New++
		} else {
			r.Skipped++
		}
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
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	return r.notes.SaveSelection(ctx, db, r.group.file(), r.keep)
}

// Items returns the reviewed source records, without unselected siblings.
func (g ImportGroup) Items() []models.Artifact { return cloneSelection(g.items) }

// Action describes the decision for a selected item, including duplicate policy.
func (r GroupReview) Action(id string) string {
	action := r.actions[id]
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
