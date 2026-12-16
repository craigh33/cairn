package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/antigravity"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/provider/cursor"
	"github.com/craigh33/cairn/pkg/provider/kiro"
	"github.com/craigh33/cairn/pkg/service"
)

const kiroTool = "kiro"
const antigravityTool = "antigravity"
const cursorTool = "cursor"
const claudeTool = "claude"
const manualTool = "manual"
const codexTool = "codex"

type transfer struct {
	root, from, repo, project, file, directory, memory, client, agent string
	preview, json, cursorCandidates, topics, inspect, keep            bool
	antigravityUser                                                   string
}

func registerTransferFlags(flags *flag.FlagSet, opts *transfer) {
	flags.StringVar(&opts.root, "root", opts.root, "portable checkout")
	flags.StringVar(&opts.from, "from", "", "claude, codex, cursor, kiro or antigravity")
	flags.StringVar(&opts.client, "client", "", "Antigravity app or cli, Kiro cli-3.7.1+ for shared roots")
	flags.StringVar(&opts.agent, "agent", "", "check a Kiro custom agent by name in the selected root")
	flags.StringVar(&opts.repo, "repo", "", "repository root")
	flags.StringVar(&opts.project, "project", "", "logical project")
	flags.StringVar(
		&opts.antigravityUser,
		"antigravity-user",
		"",
		"select a repository personal folder for Antigravity discovery",
	)
	flags.StringVar(&opts.directory, "directory", "", "working directory relative to repository")
	flags.BoolVar(&opts.topics, "memory", false, "resolve Claude memory for the selected repository and project")
	flags.StringVar(&opts.memory, "memory-dir", "", "selected Claude memory directory")
	flags.StringVar(&opts.file, "file", "", "reviewed Markdown note")
	flags.BoolVar(
		&opts.cursorCandidates,
		"cursor-skill-candidates",
		false,
		"compare Cursor and shared skill directories in this scope (scan only)",
	)
	flags.BoolVar(&opts.preview, "dry-run", false, "only show the proposed changes")
	flags.BoolVar(&opts.json, "json", false, "JSON output")
}

func transferCommand(ctx context.Context, command string, args []string, out, errOut io.Writer, open OpenStore) int {
	cfg, err := config.Load()
	if err != nil {
		return report(errOut, err)
	}
	opts := transfer{root: cfg.Root}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	registerTransferFlags(flags, &opts)
	var private bool
	if command != cmdScan {
		flags.BoolVar(&private, "private", false, "save inactive notes to the configured private store")
		flags.BoolVar(&opts.keep, "keep-duplicates", false, "include identical entries under different IDs")
		flags.BoolVar(&opts.inspect, "report", false, "explain portable import decisions without writing files")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if opts.cursorCandidates && command != cmdScan {
		return report(errOut, errors.New("--cursor-skill-candidates is for scan only"))
	}
	if private {
		if opts.inspect {
			return report(errOut, errors.New("--report is for portable imports only"))
		}
		return opts.privateCommand(ctx, cfg, open, flags, opts.keep, out, errOut)
	}
	return opts.portableCommand(ctx, command, flags.Args(), out, errOut)
}

func (o transfer) portableCommand(ctx context.Context, command string, ids []string, out, errOut io.Writer) int {
	items, err := o.discover(ctx, errOut)
	if err != nil {
		return report(errOut, err)
	}
	if command != cmdScan {
		items, err = service.Select(items, ids)
		if err != nil {
			return report(errOut, err)
		}
	}
	if err := o.checkSource(ctx, items, errOut); err != nil {
		return report(errOut, err)
	}
	if command == cmdScan {
		if err := display(out, items, o.json); err != nil {
			return report(errOut, err)
		}
		return 0
	}
	if err := profile().CheckPath(o.root); err != nil {
		return report(errOut, err)
	}
	review, err := o.preparePortable(ctx, items, ids, errOut)
	if err != nil {
		return report(errOut, err)
	}
	defer review.Release()
	if o.inspect {
		if err = review.reportImport(out, o.json); err != nil {
			return report(errOut, err)
		}
		return 0
	}
	if review.HasDuplicates() && !o.keep {
		if _, err = fmt.Fprintln(errOut, "Use --keep-duplicates to include these entries."); err != nil {
			return report(errOut, errors.New("cannot write import diagnostics"))
		}
	}
	if err = showPlan(out, review.plan, o); err != nil {
		return report(errOut, err)
	}
	if o.preview {
		return 0
	}
	if err = review.ApplyContext(ctx); err != nil {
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
			displayPath(item),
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

type inventory interface {
	service.InstructionReader
	service.SkillReader
}

func profile() codex.Provider {
	home, _ := os.UserHomeDir()
	return codex.New(home).WithHome(os.Getenv("CODEX_HOME"))
}

func (o transfer) discover(ctx context.Context, diagnostics io.Writer) ([]models.Artifact, error) {
	if o.antigravityUser != "" && (o.from != antigravityTool || o.repo == "" || !models.ValidName(o.antigravityUser)) {
		return nil, errors.New("select a valid Antigravity user and repository")
	}
	scope := models.Scope{Project: o.project, Directory: o.directory}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if o.topics || o.memory != "" {
		return o.discoverTopics(ctx, diagnostics)
	}
	if o.cursorCandidates {
		return o.candidates(ctx, scope)
	}
	if o.file != "" {
		if o.repo != "" || o.directory != "" {
			return nil, errors.New("select only one reviewed note")
		}
		return selectedFile(o.file, o.from, scope)
	}
	reader, err := o.reader(diagnostics)
	if err != nil {
		return nil, err
	}
	items, err := reader.Instructions(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("instructions and rules: %w", err)
	}
	skills, err := reader.Skills(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("skills: %w", err)
	}
	return append(items, skills...), nil
}

func (o transfer) reader(diagnostics io.Writer) (inventory, error) {
	if (o.repo == "") != (o.project == "") {
		return nil, errors.New("use --repo and --project together")
	}
	base := o.repo
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	if err := profile().CheckPath(base); err != nil {
		return nil, err
	}
	switch o.from {
	case kiroTool:
		home, _ := os.UserHomeDir()
		p := kiro.New(base).WithHome(home).WithEngine(o.client)
		if o.client == "cli-3.7.1+" {
			p = p.WithSharedSkills()
		}
		return p, nil
	case cursorTool:
		return cursor.New(base), nil
	case antigravityTool:
		p, err := antigravity.New(base, o.client)
		return p.WithUser(o.antigravityUser), err
	case claudeTool:
		dir := os.Getenv("CLAUDE_CONFIG_DIR")
		if dir == "" && o.project != "" {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, ".claude")
		}
		if dir != "" {
			if err := profile().CheckPath(dir); err != nil {
				return nil, err
			}
		}
		return claude.New(base).WithConfigDir(dir), nil
	case codexTool:
		stores, err := profile().MemoryStores()
		if err != nil {
			return nil, err
		}
		if len(stores) > 0 {
			_, _ = fmt.Fprintln(
				diagnostics,
				"Private generated stores excluded:",
				strings.Join(stores, ", "),
				". Native memory writes are unsupported.",
			)
		}
		home, _ := os.UserHomeDir()
		configHome := os.Getenv("CODEX_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".codex")
		}
		return codex.New(base).WithHome(configHome), nil
	default:
		return nil, errors.New("choose a supported provider or --file")
	}
}

func selectedFile(file, tool string, scope models.Scope) ([]models.Artifact, error) {
	if tool == "" {
		tool = manualTool
	}
	if tool == cursorTool && scope.Project == "" {
		return nil, errors.New("select a project for Cursor memories")
	}
	if !slices.Contains([]string{manualTool, codexTool, claudeTool, cursorTool, antigravityTool, kiroTool}, tool) {
		return nil, errors.New("unknown note provider")
	}
	if err := checkNotePath(file); err != nil {
		return nil, err
	}
	name := filepath.Base(file)
	if !strings.HasSuffix(name, ".md") || !models.ValidPath(name) {
		return nil, errors.New("expected a Markdown file")
	}
	data, exists, err := filesystem.NewPlan(filepath.Dir(file)).Read(name)
	if err != nil || !exists || !utf8.Valid(data) || len(bytes.TrimSpace(data)) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("cannot read selected Markdown file")
	}
	item := models.Artifact{Entry: models.Entry{
		ID: models.StableID(
			tool,
			scope,
			"notes/"+name,
		),
		Scope:  scope,
		Source: models.Origin{Tool: tool, Format: markdownFormat},
		Kind:   models.Note,
		Path:   scope.Prefix() + "/notes/" + name,
	}, Files: []models.File{{Path: name, Data: data}}}
	return []models.Artifact{item}, nil
}

func displayPath(item models.Artifact) string {
	if native := item.Extensions["native.path"]; native != "" {
		return native
	}
	return item.Path
}

func checkAgent(ctx context.Context, root, agent string, items []models.Artifact, diagnostics io.Writer) error {
	warnings, err := kiro.New(root).CheckResources(ctx, agent, items)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		if _, err := fmt.Fprintln(diagnostics, warning); err != nil {
			return errors.New("cannot write Kiro diagnostics")
		}
	}
	return nil
}

func (o transfer) checkSource(ctx context.Context, items []models.Artifact, diagnostics io.Writer) error {
	if o.agent == "" {
		return nil
	}
	if o.from != kiroTool || o.file != "" || o.memory != "" {
		return errors.New("--agent requires a Kiro profile or workspace")
	}
	base := o.repo
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	return checkAgent(ctx, base, o.agent, items, diagnostics)
}

func (o transfer) candidates(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if o.from != cursorTool || o.file != "" || o.memory != "" || (o.repo == "") != (o.project == "") {
		return nil, errors.New("select a Cursor profile or a project and repository for skill candidates")
	}
	base := o.repo
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("missing home")
		}
		base = home
	}
	if err := profile().CheckPath(base); err != nil {
		return nil, err
	}
	return cursor.New(base).SkillCandidates(ctx, scope)
}

func (o transfer) discoverTopics(ctx context.Context, diagnostics io.Writer) ([]models.Artifact, error) {
	if o.from != claudeTool || o.cursorCandidates || o.directory != "" || o.file != "" || o.agent != "" ||
		o.client != "" {
		return nil, errors.New("choose only Claude memory with --from claude and --project")
	}
	if o.topics && (o.memory != "" || o.repo == "") || o.memory != "" && o.repo != "" {
		return nil, errors.New("use --memory with --repo or specify --memory-dir separately")
	}
	return (Workspace{Project: o.project, Repo: o.repo, Tool: o.from}).Topics(ctx, o.memory, diagnostics)
}
