package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/agentskills"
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

func (o sourceAuthor) publish(ctx context.Context, dir string, open OpenStore, out io.Writer) error {
	if o.module == "" || o.project != "" && !models.ValidName(o.project) {
		return errors.New("provide --module ID and a valid project if needed")
	}
	items, err := o.selection(ctx, open)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(items, func(item models.Artifact) bool { return item.Expiry != nil }) {
		return errors.New("a published module cannot verify a private memory expiry")
	}
	p := modules.Publication{Dir: dir, ID: o.module, Name: o.name, Entries: items, Remove: o.remove, Repair: o.repair}
	draft, err := p.Prepare(ctx)
	if err != nil {
		return err
	}
	defer draft.Close()
	if o.approval != "" {
		if err = draft.Apply(ctx, o.approval); err != nil {
			return err
		}
	}
	if o.json {
		return writeJSON(out, struct {
			Module   string   `json:"module"`
			Approval string   `json:"approval"`
			Applied  bool     `json:"applied"`
			Count    int      `json:"count"`
			Removed  []string `json:"removed,omitempty"`
		}{draft.Module.ID, draft.Code, o.approval != "", len(draft.Module.Entries), o.remove})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Module %q · %s/cairn.json · cairn.modules.json\n", draft.Module.Name, draft.Module.Path)
	if o.approval != "" {
		_, err = fmt.Fprintf(
			out,
			"%sSaved locally. Review with cairn source check %q before committing.\n",
			b.String(),
			dir,
		)
		return err
	}
	b.WriteString(
		"Review all text, scripts, attribution and redistribution rights. Git readers can see the whole repository and its history.\n",
	)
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
			describeSource(&b, label, old)
		case draft.Module.Entries[i].Revision == old.Revision:
			continue
		case o.repair && !slices.ContainsFunc(items, func(item models.Artifact) bool { return item.ID == old.ID }):
			fmt.Fprintf(&b, "Recorded %s r%d\n", old.ID, old.Revision)
		default:
			describeSource(&b, label, old)
		}
	}
	for _, item := range draft.Module.Entries {
		describeSource(&b, "Proposed", item)
	}
	fmt.Fprintf(&b, "Preview only. Repeat with --approve %s\n", draft.Code)
	_, err = io.WriteString(out, b.String())
	return err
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
	for _, f := range item.Files {
		fmt.Fprintf(b, "  %s · executable %t\n  %q\n", f.Path, f.Executable, f.Data)
	}
}

func (o sourceAuthor) selection(ctx context.Context, open OpenStore) ([]models.Artifact, error) {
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
	more, err := o.library(ctx, open)
	if err != nil {
		return nil, err
	}
	return append(items, more...), nil
}

func (o sourceAuthor) library(ctx context.Context, open OpenStore) ([]models.Artifact, error) {
	var items []models.Artifact
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if len(o.notes) > 0 {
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
	root, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return models.Artifact{}, errors.New("select a local skill directory")
	}
	defer root.Close()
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
	audience := "claude,codex"
	for _, item := range list {
		if item.Memories+item.Skills > 0 {
			ids = append(ids, item.ID)
		}
		if item.Skills > 0 && item.Memories == 0 {
			audience = "claude,cursor --skills"
		}
	}
	if len(ids) == 0 {
		b.WriteString("Add at least one memory or skill before sharing.\n")
		return nil
	}
	fmt.Fprintf(b, "cairn source add %s --as team --module %s --to %s", repo, strings.Join(ids, ","), audience)
	if o.ref != "" {
		fmt.Fprint(b, " --ref "+o.ref)
	}
	if o.subdir != "" {
		fmt.Fprint(b, " --path "+o.subdir)
	}
	fmt.Fprintf(b, "\ncairn module disable team/%s\ncairn module enable team/%s\n", ids[0], ids[0])
	b.WriteString(
		"Review the preview and repeat the add command with --approve CODE. Check permissions before enabling skills. Git readers can see every file and its history. Keep private dotfiles in a different repository.\n",
	)
	return nil
}
