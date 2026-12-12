package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

func initialise(ctx context.Context, root string, db *repository.Notes) error {
	if err := profile().CheckPath(root); err != nil {
		return err
	}
	plan := filesystem.NewPlan(root)
	if err := dotfiles.Import(plan, nil); err != nil {
		return err
	}
	if err := plan.Apply(""); err != nil {
		return err
	}
	items, err := dotfiles.Read(ctx, root)
	if err != nil {
		return err
	}
	return db.Reindex(ctx, root, items)
}

type restoreOptions struct {
	transfer

	to, output string
}

func restoreCommand(ctx context.Context, command string, args []string, out, errOut io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		return report(errOut, err)
	}
	var opts restoreOptions
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.StringVar(&opts.root, "root", cfg.Root, "portable checkout")
	flags.BoolVar(&opts.json, "json", false, "JSON output")
	if command != cmdInventory {
		flags.StringVar(&opts.to, "to", "", "destination provider")
		flags.StringVar(&opts.project, "project", "", "logical project")
		flags.StringVar(&opts.output, "output", "", "explicit staging directory")
		flags.BoolVar(&opts.preview, "dry-run", false, "preview only")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := profile().CheckPath(opts.root); err != nil {
		return report(errOut, err)
	}
	items, err := dotfiles.Read(ctx, opts.root)
	if err != nil {
		return report(errOut, err)
	}
	if command == cmdInventory {
		if err := display(out, items, opts.json); err != nil {
			return report(errOut, err)
		}
		return 0
	}
	selected, err := service.Select(items, flags.Args())
	if err != nil {
		return report(errOut, err)
	}
	opts.preview = opts.preview || command == "diff"
	if err := opts.stage(ctx, selected, out, errOut); err != nil {
		return report(errOut, err)
	}
	return 0
}

func (o restoreOptions) stage(ctx context.Context, items []models.Artifact, out, diagnostics io.Writer) error {
	if o.output == "" {
		return errors.New("choose a staging directory with --output")
	}
	if err := profile().CheckPath(o.output); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("missing home")
	}
	if err := checkStaging(home, o.root, o.output); err != nil {
		return err
	}
	dest := service.Renderers{Tool: o.to}
	switch o.to {
	case claudeTool:
		p := claude.New(o.output)
		dest.Instructions, dest.Skills, dest.Rules = p, p, p
	case codexTool:
		p := codex.New(o.output)
		dest.Instructions, dest.Skills = p, p
		_, _ = fmt.Fprintln(
			diagnostics,
			"Shared paths may also be read by Claude, Cursor, Kiro and Antigravity. Review before installation.",
		)
	default:
		return errors.New("choose --to claude or --to codex")
	}
	files, err := dest.Render(ctx, o.project, items)
	if err != nil {
		return err
	}
	plan := filesystem.NewPlan(o.output)
	for _, file := range files {
		if err := plan.Add(file, nil); err != nil {
			return err
		}
	}
	if err := showPlan(out, plan, o.transfer); err != nil {
		return err
	}
	if o.preview {
		return nil
	}
	return plan.Apply(filepath.Join(home, ".local", "state", "cairn", "backups"))
}

func checkStaging(home, root, output string) error {
	dir, err := canonical(output)
	if err != nil {
		return err
	}
	checkout, err := canonical(root)
	if err != nil {
		return err
	}
	user, err := canonical(home)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(checkout, dir)
	if dir == user || dir == checkout || err == nil && filepath.IsLocal(rel) {
		return errors.New("choose a separate staging directory")
	}
	return nil
}

func canonical(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", errors.New("invalid staging path")
	}
	if _, statErr := os.Lstat(abs); errors.Is(statErr, os.ErrNotExist) {
		parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
		if err != nil {
			return "", errors.New("choose an existing parent directory")
		}
		return filepath.Join(parent, filepath.Base(abs)), nil
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.IsDir() {
		return "", errors.New("expected a directory without links")
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errors.New("cannot resolve directory")
	}
	return resolved, nil
}
