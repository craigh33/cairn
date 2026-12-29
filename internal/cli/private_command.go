package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"reflect"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// privateResult deliberately omits source paths, note bodies and comparison hashes.
type privateResult struct {
	DryRun       bool     `json:"dry_run"`
	New          int      `json:"new"`
	Saved        int      `json:"saved"`
	Unchanged    int      `json:"unchanged"`
	Skipped      int      `json:"skipped"`
	DuplicateIDs []string `json:"duplicate_ids,omitempty"`
	IDs          []string `json:"ids"`
}

func (o transfer) privateCommand(
	ctx context.Context,
	cfg config.Config,
	open OpenStore,
	flags *flag.FlagSet,
	keep bool,
	out, diagnostics io.Writer,
) int {
	if err := o.validatePrivate(flags, cfg); err != nil {
		return report(diagnostics, err)
	}
	items, err := o.discover(ctx, diagnostics)
	if err != nil {
		return report(diagnostics, err)
	}
	ids := flags.Args()
	if o.file != "" && len(ids) == 0 && len(items) == 1 {
		ids = []string{items[0].ID}
	}
	selected, err := service.SelectSources(items, ids)
	if err != nil {
		return report(diagnostics, err)
	}
	if open == nil {
		return report(diagnostics, errors.New("private store unavailable"))
	}
	cfg.ReadOnly = o.preview || o.inspect
	db, err := open(ctx, cfg)
	if err != nil {
		return report(diagnostics, err)
	}
	defer db.DB.Close()
	w := Workspace{Project: o.project}
	plan, err := w.PrepareSelection(ctx, db, items, ids, o.file)
	if o.inspect {
		rows, check := plan.decisions(selected, err, keep)
		if check != nil {
			return report(diagnostics, check)
		}
		if check = writePrivateReport(out, rows, o.json); check != nil {
			return report(diagnostics, check)
		}
		return 0
	}
	if err != nil {
		return report(diagnostics, err)
	}
	summary := plan.summary(selected, o.preview, keep)
	if !o.preview {
		if err = o.checkSelectedSource(ctx, selected, ids); err != nil {
			return report(diagnostics, err)
		}
		err = plan.SaveSelection(ctx, db, o.file, keep)
		if err != nil {
			return report(diagnostics, err)
		}
		summary.Saved = summary.New
	}
	if err = summary.write(out, o.json); err != nil {
		return report(diagnostics, err)
	}
	return 0
}

func (o transfer) checkSelectedSource(ctx context.Context, selected []models.Artifact, ids []string) error {
	items, err := o.discover(ctx, io.Discard)
	if err != nil {
		return err
	}
	current, err := service.SelectSources(items, ids)
	if err != nil || !reflect.DeepEqual(selected, current) {
		return errors.New("source changed, review the selection again")
	}
	return nil
}

func (r NoteReview) summary(selected []models.Artifact, preview, keep bool) privateResult {
	result := privateResult{DryRun: preview, Unchanged: r.Unchanged, IDs: make([]string, 0, len(selected))}
	for _, item := range selected {
		result.IDs = append(result.IDs, item.ID)
	}
	for _, note := range r.Notes {
		if r.plan.Duplicate(note.ID) {
			result.DuplicateIDs = append(result.DuplicateIDs, note.ID)
			if !keep {
				result.Skipped++
				continue
			}
		}
		result.New++
	}
	return result
}

func (r privateResult) write(out io.Writer, json bool) error {
	if json {
		return writeJSON(out, r)
	}
	verb, count := statusSaved, r.Saved
	if r.DryRun {
		verb, count = "to save", r.New
	}
	if _, err := fmt.Fprintf(
		out,
		"Private memories · %d %s · %d unchanged · %d skipped\n",
		count,
		verb,
		r.Unchanged,
		r.Skipped,
	); err != nil {
		return errors.New("cannot write private summary")
	}
	for _, id := range r.DuplicateIDs {
		if _, err := fmt.Fprintln(out, "Possible duplicate", id); err != nil {
			return errors.New("cannot write duplicate summary")
		}
	}
	return nil
}

func (o transfer) validatePrivate(flags *flag.FlagSet, cfg config.Config) error {
	var root bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "root" {
			root = true
		}
	})
	if root || o.agent != "" || o.client != "" || o.antigravityUser != "" ||
		o.file == "" && !o.topics && o.memory == "" {
		return errors.New("use --private with --file or selected Claude memory topics only")
	}

	return cfg.CheckPrivateDatabase()
}
