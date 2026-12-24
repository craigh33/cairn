package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"

	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func cloneSelection(items []models.Artifact) []models.Artifact {
	selected := slices.Clone(items)
	for i := range selected {
		item := &selected[i]
		item.Extensions = maps.Clone(item.Extensions)
		item.Tags = slices.Clone(item.Tags)
		item.Targets = slices.Clone(item.Targets)
		item.Warnings = slices.Clone(item.Warnings)
		item.Files = slices.Clone(item.Files)
		for j := range item.Files {
			item.Files[j].Data = bytes.Clone(item.Files[j].Data)
		}
	}
	return selected
}

func (o transfer) preparePortable(
	ctx context.Context,
	selected []models.Artifact,
	ids []string,
	diagnostics io.Writer,
) (Review, error) {
	plan, decisions, err := dotfiles.ReviewImport(ctx, o.root, selected, o.keep)
	if err != nil {
		return Review{}, err
	}
	r := Review{plan: plan, decisions: decisions, Destination: o.root, KeepDuplicates: o.keep, PreviewOnly: o.inspect}
	if o.inspect {
		return r, nil
	}
	if err = r.describeSelection(selected, diagnostics); err != nil {
		plan.Release()
		return Review{PreviewOnly: true, decisions: decisions}, err
	}

	ids = slices.Clone(ids)
	selected = cloneSelection(selected)
	r.check = func(ctx context.Context) error {
		if err := o.checkSelectedSource(ctx, selected, ids); err != nil {
			return err
		}
		if err := profile().CheckPath(o.root); err != nil {
			return err
		}
		if err := plan.CheckRoot(); err != nil {
			return err
		}
		latest, current, err := dotfiles.ReviewImport(ctx, o.root, selected, o.keep)
		if err != nil {
			return err
		}
		defer latest.Release()
		if !slices.Equal(decisions, current) {
			return errors.New("library changed, review the selection again")
		}
		return ctx.Err()
	}
	return r, nil
}

// Release drops the checkout handle when a review is finished or cancelled.
func (r Review) Release() { r.plan.Release() }

// HasDuplicates reports whether this review offers a choice to keep both copies.
func (r Review) HasDuplicates() bool {
	return slices.ContainsFunc(
		r.decisions,
		func(d service.PortableDecision) bool { return d.Action == service.PortableDuplicate },
	)
}

func (r Review) describeSelection(selected []models.Artifact, diagnostics io.Writer) error {
	for i, d := range r.decisions {
		if d.Action == service.PortableConflict {
			return fmt.Errorf(
				"conflict for %q (%s): %s, deselect or resolve and scan again",
				displayPath(selected[i]),
				d.ID,
				d.Reason,
			)
		}
	}
	if r.KeepDuplicates || diagnostics == nil {
		return nil
	}
	for i, d := range r.decisions {
		if d.Action != service.PortableDuplicate {
			continue
		}
		if _, err := fmt.Fprintf(
			diagnostics,
			"Skipped possible duplicate %q (%s)\n",
			displayPath(selected[i]),
			d.ID,
		); err != nil {
			return errors.New("cannot write import diagnostics")
		}
	}
	return nil
}

func (r Review) reportImport(out io.Writer, json bool) error {
	if json {
		return writeJSON(out, r.decisions)
	}
	for _, d := range r.decisions {
		if _, err := fmt.Fprintf(
			out,
			"%s  %s  %s  %s  %s  %s\n",
			d.ID,
			d.Source.Tool,
			d.Kind,
			path.Join(d.Scope.Prefix(), d.Scope.Directory),
			d.Action,
			d.Reason,
		); err != nil {
			return errors.New("cannot write import report")
		}
	}
	return nil
}
