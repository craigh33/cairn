package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/service"
)

// Workspace exposes the same discovery and staging checks to both front ends.
type Workspace struct {
	Root, Project, Repo, Tool, Client string
	KeepDuplicates                    bool
	bound                             bool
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
	return w.transfer().discover(ctx, diagnostics)
}

func (w Workspace) transfer() transfer {
	return transfer{
		from:    w.Tool,
		client:  w.Client,
		project: w.Project,
		repo:    w.Repo,
		root:    w.Root,
		keep:    w.KeepDuplicates,
	}
}

// Review holds the exact changes the user was shown.
type Review struct {
	plan           *filesystem.Plan
	check          func(context.Context) error
	Destination    string
	PreviewOnly    bool
	KeepDuplicates bool
	decisions      []service.PortableDecision
}

// Files returns the proposed contents for review.
func (r Review) Files() []models.File { return r.plan.Preview() }

// Apply verifies baselines and refuses preview-only destinations.
func (r Review) Apply() error { return r.ApplyContext(context.Background()) }

// ApplyContext rechecks a review under the current write operation.
func (r Review) ApplyContext(ctx context.Context) error {
	if r.PreviewOnly {
		return errors.New("preview only")
	}
	if r.check != nil {
		if err := r.check(ctx); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return applyPlan(r.plan)
}

// Prepare plans an import, or a native transfer when a staging path is supplied.
// Release the review after applying or discarding it.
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
		return w.transfer().preparePortable(ctx, selected, ids, diagnostics)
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

// TopicRoot resolves a Claude topic directory without listing any topics.
func (w Workspace) TopicRoot() (string, error) {
	if w.Tool != claudeTool || !models.ValidName(w.Project) || w.Repo == "" {
		return "", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("missing home")
	}
	config := os.Getenv("CLAUDE_CONFIG_DIR")
	dir := config
	if dir == "" {
		dir = filepath.Join(home, ".claude")
	}
	for _, path := range []string{dir, w.Repo} {
		if err = profile().CheckPath(path); err != nil {
			return "", err
		}
	}
	root, err := claude.New(w.Repo).WithConfigDir(config).TopicRoot(home, os.Getenv("CLAUDE_CODE_PROJECT_DIR_NAME"))
	if err != nil || root == "" {
		return "", err
	}
	if err = checkNotePath(root); err != nil {
		return "", err
	}
	return root, nil
}

// Topics reads Claude memory topics from a chosen or resolved project directory.
func (w Workspace) Topics(ctx context.Context, dir string, diagnostics io.Writer) ([]models.Artifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if w.Tool != claudeTool || !models.ValidName(w.Project) {
		return nil, errors.New("choose a project for Claude memory")
	}
	if dir == "" {
		root, err := w.TopicRoot()
		if err != nil {
			return nil, err
		}
		if root == "" {
			return nil, errors.New("choose a Claude memory directory with --memory-dir and --project")
		}
		dir = root
	}
	if err := checkNotePath(dir); err != nil {
		return nil, err
	}
	items, warnings, err := claude.New(dir).Topics(ctx, w.Project)
	if err != nil {
		return nil, err
	}
	if diagnostics == nil {
		return items, nil
	}
	for _, warning := range warnings {
		if _, err = fmt.Fprintln(diagnostics, warning); err != nil {
			return nil, errors.New("cannot write Claude diagnostics")
		}
	}
	return items, nil
}

// ReviewedFile reads a single, explicitly selected Markdown note for preview.
func (w Workspace) ReviewedFile(path string) ([]models.Artifact, error) {
	scope := models.Scope{Project: w.Project}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	items, err := selectedFile(path, w.Tool, scope)
	if err != nil {
		return nil, err
	}
	return service.Select(items, []string{items[0].ID})
}

// checkNotePath keeps explicit excerpts and topic scans out of generated stores.
func checkNotePath(path string) error {
	if err := profile().CheckPath(path); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return errors.New("cannot resolve the selected path")
	}
	// System temporary directories on macOS are aliases of /private/tmp and /private/var.
	if runtime.GOOS == "darwin" && (strings.HasPrefix(abs, "/tmp/") || strings.HasPrefix(abs, "/var/")) {
		abs = "/private" + abs
	}
	for current := abs; current != filepath.Dir(current); current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("select a readable path without links")
		}
		if strings.EqualFold(filepath.Base(current), "memories") {
			root := filepath.Dir(current)
			if strings.EqualFold(filepath.Base(root), ".kiro") ||
				strings.EqualFold(filepath.Base(filepath.Dir(root)), "identities") &&
					strings.EqualFold(filepath.Base(filepath.Dir(filepath.Dir(root))), ".kiro") {
				return errors.New("select a reviewed excerpt outside Kiro's private memory")
			}
		}
	}
	return nil
}
