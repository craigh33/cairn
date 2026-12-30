package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

type sourceAuthor struct {
	module, name, project, approval                 string
	memory, skills, notes, bundles, files, remove   []string
	repo, ref, subdir, author, licence, description string
	repair, json                                    bool
}

// PublishChoices lists unchecked local entries, optionally showing short memory titles.
func PublishChoices(ctx context.Context, open OpenStore, title func(models.Memory) string) ([]ExportChoice, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return nil, err
	}
	cfg := prefs.Config
	plan := filesystem.NewPlan(cfg.Root)
	manifest, _, err := dotfiles.Load(plan)
	if err != nil {
		return nil, err
	}
	picker := publishPicker{plan: plan, title: title, choices: make([]ExportChoice, 0, len(manifest.Entries))}
	for _, entry := range manifest.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		picker.add(entry, "Portable", "")
	}
	if open != nil {
		cfg.ReadOnly = true
		db, openErr := open(ctx, cfg)
		if openErr != nil {
			return nil, openErr
		}
		defer db.DB.Close()
		notes, readErr := db.ListAll(ctx)
		if readErr != nil {
			return nil, readErr
		}
		copies := (Workspace{Root: cfg.Root}).PortableCopies(ctx, notes)
		for _, note := range notes {
			if copies[note.ID] != CopyCurrent && note.Source.Tool != "obsidian" {
				picker.add(note.Entry, "Private", note.Content)
			}
		}
	}
	slices.SortFunc(picker.choices, func(a, b ExportChoice) int { return strings.Compare(a.Label, b.Label) })
	return picker.choices, ctx.Err()
}

type publishPicker struct {
	plan    *filesystem.Plan
	title   func(models.Memory) string
	choices []ExportChoice
}

func (p *publishPicker) add(e models.Entry, source, content string) {
	kind := map[models.Kind]string{
		models.Note: "memory", models.Bundle: "skill",
		models.Guidance: "", models.Conditional: "",
	}[e.Kind]
	if kind == "" || e.Expiry != nil || service.Sensitive(models.File{Data: []byte(strings.Join(e.Tags, "\n"))}) {
		return
	}
	scope, name := e.Scope.Prefix(), e.ID
	if p.title != nil && source == "Portable" && e.Kind == models.Note &&
		(strings.HasPrefix(e.Path, scope+"/notes/") || strings.HasPrefix(e.Path, scope+"/memories/")) {
		const maxPreview = 256 << 10
		if data, ok, err := p.plan.ReadLimit(e.Path, maxPreview); err == nil && ok {
			content = string(data)
		}
	}
	if p.title != nil && content != "" && !service.Sensitive(models.File{Path: e.Path, Data: []byte(content)}) {
		line, _, _ := strings.Cut(strings.TrimSpace(p.title(models.Memory{Entry: e, Content: content})), "\n")
		if line != "" && !service.Sensitive(models.File{Data: []byte(line)}) {
			name = fmt.Sprintf("%.80s · %s", line, e.ID)
		}
	}
	if len(e.Tags) > 0 {
		scope += fmt.Sprintf(" · %q", e.Tags)
	}
	p.choices = append(p.choices, ExportChoice{
		Label:    fmt.Sprintf("%s · %s %s · %s · r%d", scope, source, kind, name, e.Revision),
		EntryID:  e.ID,
		Explicit: source == "Private",
		kind:     e.Kind,
	})
}

// PublishOptions identifies the catalogue, module and optional README terms.
type PublishOptions struct {
	Dir, Module, Licence string
}

// Publication binds a local review and README example to one set of inputs.
type Publication struct {
	Preview, Example string
	Updating         bool
	author           sourceAuthor
	open             OpenStore
	dir              string
}

// PreparePublication reviews the selected local memories and complete skills without writing.
func PreparePublication(
	ctx context.Context,
	open OpenStore,
	opts PublishOptions,
	choices []ExportChoice,
) (Publication, error) {
	o := sourceAuthor{module: opts.Module, licence: opts.Licence}
	for _, c := range choices {
		if !c.Selected {
			continue
		}
		switch {
		case c.kind == models.Bundle:
			o.skills = append(o.skills, c.EntryID)
		case c.kind == models.Note && c.Explicit:
			o.notes = append(o.notes, c.EntryID)
		case c.kind == models.Note:
			o.memory = append(o.memory, c.EntryID)
		default:
			return Publication{}, errors.New("select a local memory or skill")
		}
	}
	draft, items, err := o.prepare(ctx, opts.Dir, open)
	if err != nil {
		return Publication{}, err
	}
	defer draft.Close()
	example, err := o.readmeExample(draft)
	if err != nil {
		return Publication{}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Selected %d of %d\n", len(items), len(choices))
	o.describe(&b, draft, items)
	o.approval = draft.Code
	return Publication{
		Preview:  b.String(),
		Example:  "Saved locally. In a Git repository, review and commit the module before subscribing.\n\n" + example,
		Updating: draft.Updating,
		author:   o,
		open:     open,
		dir:      opts.Dir,
	}, nil
}

// Apply rereads the selected inputs and requires the exact reviewed destination.
func (p Publication) Apply(ctx context.Context) error {
	draft, _, err := p.author.prepare(ctx, p.dir, p.open)
	if err != nil {
		return err
	}
	defer draft.Close()
	return draft.Apply(ctx, p.author.approval)
}

func sourceAuthorCommands(open OpenStore) []*cobra.Command {
	var publish, check sourceAuthor
	create := &cobra.Command{
		Use:   "init DIRECTORY",
		Short: "Preview or publish one reviewed local module",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := publish.publish(cmd.Context(), args[0], open, cmd.OutOrStdout()); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		},
	}
	f := create.Flags()
	f.StringVar(&publish.module, "module", "", "module ID")
	f.StringVar(&publish.name, "name", "", "display name")
	f.StringVar(&publish.licence, "licence", "", "licence or usage terms for the README example only")
	f.StringVar(&publish.project, "project", "", "project for supplied files")
	f.StringArrayVar(&publish.files, "file", nil, "reviewed Markdown path, optionally ID=path")
	f.StringArrayVar(&publish.bundles, "bundle", nil, "complete local skill directory")
	f.StringSliceVar(&publish.notes, "private", nil, "explicit private note IDs")
	f.StringSliceVar(&publish.memory, "memory", nil, "portable note IDs")
	f.StringSliceVar(&publish.skills, "skill", nil, "portable skill IDs")
	f.StringSliceVar(&publish.remove, "remove", nil, "remove previously published entry IDs")
	f.BoolVar(&publish.repair, "repair", false, "review content changes made directly in a module")
	f.StringVar(&publish.approval, "approve", "", "apply an exact preview")
	f.BoolVar(&publish.json, "json", false, "redacted preview without file contents")
	verify := &cobra.Command{
		Use:   "check DIRECTORY",
		Short: "Validate a local catalogue or standalone module",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := check.check(cmd.Context(), args[0], cmd.OutOrStdout()); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		},
	}
	g := verify.Flags()
	g.BoolVar(&check.json, "json", false, "redacted inventory and diagnostics")
	g.StringVar(&check.repo, "repo", "", "repository address for the setup example")
	g.StringVar(&check.ref, "ref", "", "branch, tag or commit for the setup example")
	g.StringVar(&check.subdir, "path", "", "catalogue subdirectory")
	g.StringVar(&check.author, "author", "", "author for the README example")
	g.StringVar(&check.licence, "licence", "", "licence or usage terms")
	g.StringVar(&check.description, "description", "", "description for the README example")
	return []*cobra.Command{create, verify}
}

func (o sourceAuthor) prepare(
	ctx context.Context,
	dir string,
	open OpenStore,
) (modules.Draft, []models.Artifact, error) {
	if dir == "" || o.module == "" || o.project != "" && !models.ValidName(o.project) {
		return modules.Draft{}, nil, errors.New("provide a directory, module ID and a valid project if needed")
	}
	if strings.HasPrefix(dir, "~") {
		return modules.Draft{}, nil, errors.New("use an absolute path or a directory relative to the current folder")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return modules.Draft{}, nil, err
	}
	target, err := config.ResolvePath(dir)
	if err != nil {
		return modules.Draft{}, nil, err
	}
	if err = backup.CheckExportPath(prefs, target); err != nil {
		return modules.Draft{}, nil, err
	}
	items, err := o.selection(ctx, open, prefs.Config)
	if err != nil {
		return modules.Draft{}, nil, err
	}
	if slices.ContainsFunc(items, func(item models.Artifact) bool { return item.Expiry != nil }) {
		return modules.Draft{}, nil, errors.New("a published module cannot verify a private memory expiry")
	}
	p := modules.Publication{
		Dir:     target,
		ID:      o.module,
		Name:    o.name,
		Licence: o.licence,
		Entries: items,
		Remove:  o.remove,
		Repair:  o.repair,
	}
	draft, err := p.Prepare(ctx)
	return draft, items, err
}

func (o sourceAuthor) publish(ctx context.Context, dir string, open OpenStore, out io.Writer) error {
	draft, items, err := o.prepare(ctx, dir, open)
	if err != nil {
		return err
	}
	defer draft.Close()
	example, err := o.readmeExample(draft)
	if err != nil {
		return err
	}
	if o.approval != "" {
		if err = draft.Apply(ctx, o.approval); err != nil {
			return err
		}
	}
	if o.json {
		return writeJSON(out, struct {
			Module           string   `json:"module"`
			Approval         string   `json:"approval"`
			Applied          bool     `json:"applied"`
			Count            int      `json:"count"`
			Removed          []string `json:"removed,omitempty"`
			RemovedFileCount int      `json:"removed_file_count,omitempty"`
		}{draft.Module.ID, draft.Code, o.approval != "", len(draft.Module.Entries), o.remove, len(draft.RemovedPaths)})
	}
	var b strings.Builder
	if o.approval != "" {
		_, err = fmt.Fprintf(
			out,
			"Module %q · %s/cairn.json · cairn.modules.json\nSaved locally. Review with cairn source check %q before committing.\n\n%s",
			draft.Module.Name,
			draft.Module.Path,
			dir,
			example,
		)
		return err
	}
	o.describe(&b, draft, items)
	fmt.Fprintf(&b, "Preview only. Repeat with --approve %s\n", draft.Code)
	_, err = io.WriteString(out, b.String())
	return err
}

func (o sourceAuthor) readmeExample(draft modules.Draft) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "README example · Run from %q\n", draft.Directory)
	if err := o.snippet(&b, []authorInventory{inventoryOf(draft.Module)}); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (o sourceAuthor) describe(b *strings.Builder, draft modules.Draft, items []models.Artifact) {
	fmt.Fprintf(b, "Local directory %q\nLicence %q (README only)\n", draft.Directory, cmp.Or(o.licence, "unspecified"))
	b.WriteString("Settings, subscriptions, caches and grants stay local.\n")
	fmt.Fprintf(b, "Module %q · %s/cairn.json · cairn.modules.json\n", draft.Module.Name, draft.Module.Path)
	b.WriteString(
		"Review all text, scripts, attribution and redistribution rights. Git readers can see the whole repository and its history.\n",
	)
	for _, name := range draft.RemovedPaths {
		fmt.Fprintf(b, "Remove file %s\n", name)
	}
	label := "Previous"
	if o.repair {
		label = "On disk"
		b.WriteString(
			"Review edits against the last commit or a saved copy. The manifest records a revision and digest only.\n",
		)
	}
	for _, old := range draft.Previous {
		i := slices.IndexFunc(draft.Module.Entries, func(a models.Artifact) bool { return a.ID == old.ID })
		switch {
		case i < 0:
			describeSource(b, label, old)
		case draft.Module.Entries[i].Revision == old.Revision:
			continue
		case o.repair && !slices.ContainsFunc(items, func(item models.Artifact) bool { return item.ID == old.ID }):
			fmt.Fprintf(b, "Recorded %s r%d\n", old.ID, old.Revision)
		default:
			describeSource(b, label, old)
		}
	}
	for _, item := range draft.Module.Entries {
		describeSource(b, "Proposed", item)
	}
}

func describeSource(b *strings.Builder, label string, item models.Artifact) {
	fmt.Fprintf(
		b,
		"%s %s · %s r%d · source %s · project %q · directory %q · tags %q · targets %q · activation %q\n",
		label,
		item.Path,
		item.ID,
		item.Revision,
		item.Source.Tool,
		item.Scope.Project,
		item.Scope.Directory,
		item.Tags,
		item.Targets,
		item.Activation,
	)
	if origin := item.Extensions["cairn.module"]; origin != "" {
		fmt.Fprintf(b, "Detached from %q. Confirm permission to redistribute.\n", origin)
	}
	for _, key := range slices.Sorted(maps.Keys(item.Extensions)) {
		if key != "cairn.module" && key != "cairn.content" {
			fmt.Fprintf(b, "  %q = %q\n", key, item.Extensions[key])
		}
	}
	for _, f := range item.Files {
		fmt.Fprintf(b, "  %s · executable %t\n  %q\n", f.Path, f.Executable, f.Data)
	}
}

func (o sourceAuthor) selection(ctx context.Context, open OpenStore, cfg config.Config) ([]models.Artifact, error) {
	var items []models.Artifact
	for _, file := range o.files {
		id, name, explicit := strings.Cut(file, "=")
		if !explicit {
			name = file
		}
		notes, err := (Workspace{Project: o.project}).ReviewedFile(name)
		if err != nil {
			return nil, err
		}
		item := notes[0]
		if explicit {
			item.ID = id
		}
		item.Path = path.Join("memories", filepath.Base(name))
		items = append(items, item)
	}
	for _, dir := range o.bundles {
		item, err := authorBundle(ctx, dir, o.project)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if len(o.notes)+len(o.skills)+len(o.memory) == 0 {
		return items, nil
	}
	more, err := o.library(ctx, open, cfg)
	if err != nil {
		return nil, err
	}
	return append(items, more...), nil
}

func (o sourceAuthor) library(ctx context.Context, open OpenStore, cfg config.Config) ([]models.Artifact, error) {
	var items []models.Artifact
	if len(o.notes) > 0 {
		if open == nil {
			return nil, errors.New("select a private database for private memories")
		}
		cfg.ReadOnly = true
		db, openErr := open(ctx, cfg)
		if openErr != nil {
			return nil, openErr
		}
		defer db.DB.Close()
		for _, id := range o.notes {
			note, readErr := db.Get(ctx, id)
			if readErr != nil || note.Source.Tool == "obsidian" {
				return nil, errors.New("select an eligible private note")
			}
			note.Path = "memories/" + note.ID + ".md"
			items = append(
				items,
				models.Artifact{
					Entry: note.Entry,
					Files: []models.File{{Path: path.Base(note.Path), Data: []byte(note.Content)}},
				},
			)
		}
	}
	if len(o.memory)+len(o.skills) > 0 {
		more, readErr := o.portable(ctx, cfg.Root)
		if readErr != nil {
			return nil, readErr
		}
		items = append(items, more...)
	}
	return items, nil
}

func (o sourceAuthor) portable(ctx context.Context, root string) ([]models.Artifact, error) {
	m, _, err := dotfiles.Load(filesystem.NewPlan(root))
	if err != nil {
		return nil, err
	}
	var items []models.Artifact
	for _, entry := range m.Entries {
		if (entry.Kind != models.Note || !slices.Contains(o.memory, entry.ID)) &&
			(entry.Kind != models.Bundle || !slices.Contains(o.skills, entry.ID)) {
			continue
		}
		item, readErr := dotfiles.ReadEntry(ctx, root, entry)
		if readErr != nil || len(item.Warnings) > 0 {
			return nil, errors.New("review selected portable entry")
		}
		delete(item.Extensions, managedKey)
		item.Path = "skills/" + path.Base(item.Path)
		if entry.Kind == models.Note {
			item.Path = "memories/" + entry.ID + ".md"
		}
		items = append(items, item)
	}
	if len(items) != len(o.memory)+len(o.skills) {
		return nil, errors.New("select existing portable memory and skill IDs")
	}
	return items, nil
}

func authorBundle(ctx context.Context, dir, project string) (models.Artifact, error) {
	if err := checkNotePath(dir); err != nil {
		return models.Artifact{}, err
	}
	selected, err := os.Stat(dir)
	if err != nil || !selected.IsDir() {
		return models.Artifact{}, errors.New("select a local skill directory")
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return models.Artifact{}, errors.New("cannot resolve the selected skill directory")
	}
	root, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return models.Artifact{}, errors.New("select a local skill directory")
	}
	defer root.Close()
	current, err := root.Stat(filepath.Base(dir))
	if err != nil || !os.SameFile(selected, current) {
		return models.Artifact{}, errors.New("select the skill directory without links")
	}
	item, err := agentskills.Bundle(ctx, root, "cairn", filepath.Base(dir), models.Scope{Project: project})
	if err != nil {
		return models.Artifact{}, errors.New("select a valid local skill bundle")
	}
	item.Path = "skills/" + path.Base(item.Path)
	return item, nil
}

type authorInventory struct {
	ID       string   `json:"id"`
	Root     string   `json:"root"`
	Memories int      `json:"memories"`
	Skills   int      `json:"skills"`
	Projects []string `json:"projects,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

func inventoryOf(m modules.Module) authorInventory {
	entry := authorInventory{ID: m.ID, Root: m.Path, Warnings: m.Warnings}
	for _, a := range m.Entries {
		if a.Kind == models.Note {
			entry.Memories++
		} else {
			entry.Skills++
		}
		if !slices.Contains(entry.Projects, a.Scope.Project) {
			entry.Projects = append(entry.Projects, a.Scope.Project)
		}
	}
	return entry
}

func (o sourceAuthor) check(ctx context.Context, dir string, out io.Writer) error {
	snapshot, err := modules.CheckAt(ctx, dir, o.subdir)
	if err != nil {
		if o.json {
			return errors.Join(err, writeJSON(out, map[string]string{"error": err.Error()}))
		}
		return err
	}
	var list []authorInventory
	valid := true
	for _, m := range snapshot.Modules {
		entry := inventoryOf(m)
		entry.Root = path.Join(o.subdir, entry.Root)
		if len(m.Warnings) > 0 {
			valid = false
		}
		list = append(list, entry)
	}
	if o.json {
		err = writeJSON(out, list)
	} else {
		var b strings.Builder
		for _, item := range list {
			fmt.Fprintf(
				&b,
				"%s · %s · memories %d · skills %d · project labels %q\n",
				item.ID,
				path.Join(item.Root, moduleManifest),
				item.Memories,
				item.Skills,
				item.Projects,
			)
			for _, warning := range item.Warnings {
				fmt.Fprintln(&b, "  "+warning)
			}
		}
		if valid {
			if err = o.snippet(&b, list); err != nil {
				return err
			}
		}
		_, err = io.WriteString(out, b.String())
	}
	if err == nil && !valid {
		return errors.New("review the reported module files")
	}
	return err
}

func (o sourceAuthor) snippet(b *strings.Builder, list []authorInventory) error {
	repo := cmp.Or(o.repo, "./")
	if o.repo != "" && (!models.ValidRepository(repo) || strings.HasPrefix(repo, "local:")) ||
		!models.ValidRef(o.ref) || o.subdir != "" && !models.ValidPath(o.subdir) {
		return errors.New("review repository, ref or catalogue path")
	}
	if strings.ContainsAny(repo+o.ref+o.subdir, "\n\r\t '\";$&|`\\<>(){}*!?#[]") {
		return errors.New("unsafe example arguments")
	}
	for _, field := range []struct{ label, value string }{
		{"Description", o.description}, {"Author", o.author}, {"Licence", o.licence},
	} {
		if field.value == "" {
			continue
		}
		if service.Sensitive(models.File{Data: []byte(field.value)}) {
			return errors.New("redact the example metadata")
		}
		fmt.Fprintf(b, "%s · %q\n", field.label, field.value)
	}
	var ids []string
	skillFlag := ""
	for _, item := range list {
		switch {
		case item.Memories+item.Skills == 0:
			continue
		case item.Memories == 0:
			skillFlag = " --skills"
		}
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		b.WriteString("Add at least one memory or skill before sharing.\n")
		return nil
	}
	add := fmt.Sprintf("cairn source add %s --as team --module %s", repo, strings.Join(ids, ","))
	if o.ref != "" {
		add += " --ref " + o.ref
	}
	if o.subdir != "" {
		add += " --path " + o.subdir
	}
	fmt.Fprintln(b, add+skillFlag)
	if skillFlag != "" && isPin(o.ref) {
		fmt.Fprintln(b, "Update an existing pin for these modules and keep access unchanged")
		fmt.Fprintln(b, add)
	}
	fmt.Fprintf(b, "cairn module disable team/%s\ncairn module enable team/%s\n", ids[0], ids[0])
	b.WriteString(
		"New subscriptions start private. Review the selection and skill permissions before repeating a command with --approve CODE.\n" +
			"Connect agents in Agents → Manage sharing. Choose recipients in each module's Sharing menu.\n" +
			"Skills need approval for every client that reads the installation directory.\n" +
			"Git readers can see every file and its history. Keep private dotfiles in a different repository.\n",
	)
	return nil
}
