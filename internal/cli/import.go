package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

type transfer struct {
	root, from, repo, project, file string
	preview, json                   bool
}

func transferCommand(ctx context.Context, command string, args []string, out, errOut io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		return report(errOut, err)
	}
	opts := transfer{root: cfg.Root}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.StringVar(&opts.root, "root", cfg.Root, "portable checkout")
	flags.StringVar(&opts.from, "from", "", "provider: claude or codex")
	flags.StringVar(&opts.repo, "repo", "", "repository root")
	flags.StringVar(&opts.project, "project", "", "logical project")
	flags.StringVar(&opts.file, "file", "", "reviewed Markdown note")
	flags.BoolVar(&opts.preview, "dry-run", false, "only show the proposed changes")
	flags.BoolVar(&opts.json, "json", false, "JSON output")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	items, err := opts.discover(ctx)
	if err != nil {
		return report(errOut, err)
	}
	if command == "scan" {
		if err := display(out, items, opts.json); err != nil {
			return report(errOut, err)
		}
		return 0
	}
	selected, err := service.Select(items, flags.Args())
	if err != nil {
		return report(errOut, err)
	}
	plan := filesystem.NewPlan(opts.root)
	if err := dotfiles.Import(plan, selected); err != nil {
		return report(errOut, err)
	}
	if err := showPlan(out, plan, opts); err != nil {
		return report(errOut, err)
	}
	if opts.preview {
		return 0
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return report(errOut, errors.New("missing home"))
	}
	if err := plan.Apply(filepath.Join(home, ".local", "state", "cairn", "backups")); err != nil {
		return report(errOut, err)
	}
	return 0
}

func display(out io.Writer, items []models.Artifact, asJSON bool) error {
	if asJSON {
		return writeJSON(out, items)
	}
	for _, item := range items {
		if _, err := fmt.Fprintf(
			out,
			"%s  %s  %s  %s  %s\n",
			item.ID,
			item.Source.Tool,
			item.Kind,
			item.Path,
			strings.Join(item.Warnings, ", "),
		); err != nil {
			return errors.New("cannot write inventory")
		}
	}
	return nil
}

func showPlan(out io.Writer, plan *filesystem.Plan, opts transfer) error {
	if opts.json {
		return writeJSON(out, plan.Paths())
	}
	for _, file := range plan.Preview() {
		if _, err := fmt.Fprintln(out, "write", file.Path); err != nil {
			return errors.New("cannot write plan")
		}
		if opts.preview && utf8.Valid(file.Data) {
			if _, err := fmt.Fprintf(out, "%q\n", file.Data); err != nil {
				return errors.New("cannot write preview")
			}
		}
	}
	return nil
}

func (o transfer) discover(ctx context.Context) ([]models.Artifact, error) {
	scope := models.Scope{Project: o.project}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if o.file != "" {
		if o.from != "" || o.repo != "" {
			return nil, errors.New("select either one note or a provider")
		}
		return selectedFile(o.file, scope)
	}
	if (o.repo == "") != (o.project == "") {
		return nil, errors.New("use --repo and --project together")
	}
	base := o.repo
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("missing home")
		}
		base = home
	}
	var reader service.SkillReader
	switch o.from {
	case "claude":
		reader = claude.New(base)
	case "codex":
		reader = codex.New(base)
	default:
		return nil, errors.New("use --from claude, --from codex or --file")
	}
	return reader.Skills(ctx, scope)
}

func selectedFile(file string, scope models.Scope) ([]models.Artifact, error) {
	name := filepath.Base(file)
	if !strings.HasSuffix(name, ".md") || !models.ValidPath(name) {
		return nil, errors.New("expected a Markdown file")
	}
	data, exists, err := filesystem.NewPlan(filepath.Dir(file)).Read(name)
	if err != nil || !exists || len(data) == 0 {
		return nil, errors.New("cannot read selected Markdown file")
	}
	item := models.Artifact{Entry: models.Entry{
		ID: models.StableID(
			"manual",
			scope,
			name,
		),
		Scope:  scope,
		Source: models.Origin{Tool: "manual", Format: "markdown"},
		Kind:   models.Note,
		Path:   scope.Prefix() + "/notes/" + name,
	}, Files: []models.File{{Path: name, Data: data}}}
	return []models.Artifact{item}, nil
}
