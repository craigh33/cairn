package cli

import (
	"context"
	"errors"
	"io"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Workspace exposes the same discovery and staging checks to both front ends.
type Workspace struct {
	Root, Project, Repo, Tool, Client string
}

// Init creates an empty manifest or reindexes a reviewed checkout.
func (w Workspace) Init(ctx context.Context, db *repository.Notes) error {
	return initialise(ctx, w.Root, db)
}

// Inventory reads portable artifacts without opening a database.
func (w Workspace) Inventory(ctx context.Context) ([]models.Artifact, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return nil, err
	}
	return dotfiles.Read(ctx, w.Root)
}

// Discover scans one provider and scope without writing to the checkout.
func (w Workspace) Discover(ctx context.Context, diagnostics io.Writer) ([]models.Artifact, error) {
	o := transfer{from: w.Tool, client: w.Client, project: w.Project, repo: w.Repo}
	return o.discover(ctx, diagnostics)
}

// Review holds the exact changes the user was shown.
type Review struct {
	plan        *filesystem.Plan
	Destination string
	PreviewOnly bool
}

// Files returns the proposed contents for review.
func (r Review) Files() []models.File { return r.plan.Preview() }

// Apply verifies baselines and refuses preview-only destinations.
func (r Review) Apply() error {
	if r.PreviewOnly {
		return errors.New("preview only")
	}
	return applyPlan(r.plan)
}

// Prepare plans an import, or a native transfer when a staging path is supplied.
func (w Workspace) Prepare(
	ctx context.Context,
	items []models.Artifact,
	ids []string,
	output string,
	diagnostics io.Writer,
) (Review, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return Review{}, err
	}
	selected, err := service.Select(items, ids)
	if err != nil {
		return Review{}, err
	}
	if output == "" {
		plan := filesystem.NewPlan(w.Root)
		if err = dotfiles.Import(plan, selected); err != nil {
			return Review{}, err
		}
		return Review{plan: plan, Destination: w.Root}, nil
	}
	o := restoreOptions{
		to:       w.Tool,
		output:   output,
		transfer: transfer{root: w.Root, client: w.Client, project: w.Project, preview: true},
	}
	plan, err := o.stagePlan(ctx, selected, diagnostics)
	if err != nil {
		return Review{}, err
	}
	return Review{plan: plan, Destination: output, PreviewOnly: w.Tool == cursorTool}, nil
}

// Baseline returns the original content captured during planning.
func (r Review) Baseline(name string) ([]byte, bool) { return r.plan.Baseline(name) }
