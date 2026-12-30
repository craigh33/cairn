package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// ExportOptions selects portable entries and explicitly requested private copies.
type ExportOptions = backup.Selection

// ExportChoice is a single, initially unchecked row of the configuration picker.
type ExportChoice struct {
	Label, EntryID     string
	Selected, Explicit bool
	selection          ExportOptions
	kind               models.Kind
	fingerprint        string
}

// ConfigChoices groups entries by scope and never includes note bodies.
func ConfigChoices(ctx context.Context, open OpenStore) ([]ExportChoice, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return nil, err
	}
	manifest, _, err := dotfiles.Load(filesystem.NewPlan(prefs.Config.Root))
	if err != nil {
		return nil, err
	}
	var choices []ExportChoice
	for _, entry := range manifest.Entries {
		choices = append(
			choices,
			ExportChoice{
				Label: fmt.Sprintf(
					"%s · %s · %s · r%d",
					entry.Scope.Prefix(),
					entry.Kind,
					entry.ID,
					entry.Revision,
				),
				EntryID:   entry.ID,
				selection: ExportOptions{Entries: []string{entry.ID}},
			},
		)
	}
	private, err := privateChoices(ctx, prefs, open)
	if err == nil {
		choices = append(choices, private...)
	}
	slices.SortFunc(choices, func(a, b ExportChoice) int {
		switch {
		case a.EntryID == "" && b.EntryID != "":
			return 1
		case a.EntryID != "" && b.EntryID == "":
			return -1
		default:
			return strings.Compare(a.Label, b.Label)
		}
	})
	choices = append(choices, ExportChoice{Label: "Portable settings", selection: ExportOptions{Settings: true}})
	for _, p := range manifest.Plugins {
		for _, m := range p.Modules {
			key := p.ID + "/" + m.ID
			choices = append(
				choices,
				ExportChoice{
					Label:     "Reference · " + key,
					Explicit:  true,
					selection: ExportOptions{Modules: []string{key}},
				},
			)
		}
	}
	if len(manifest.Plugins) > 0 {
		choices = append(
			choices,
			ExportChoice{
				Label:     "Pin for sharing · selected references only",
				Explicit:  true,
				selection: ExportOptions{Share: true},
			},
			ExportChoice{
				Label:     "Pin selected references to accepted commits",
				Explicit:  true,
				selection: ExportOptions{Pin: true},
			},
		)
	}
	return choices, ctx.Err()
}

func privateChoices(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
) ([]ExportChoice, error) {
	if open == nil {
		return nil, nil
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer db.DB.Close()
	notes, err := db.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	copies := (Workspace{Root: prefs.Config.Root}).PortableCopies(ctx, notes)
	var choices []ExportChoice
	for _, n := range notes {
		if copies[n.ID] == CopyCurrent {
			continue
		}
		choices = append(
			choices,
			ExportChoice{
				Label:       fmt.Sprintf("%s · Private copy · %s · r%d", n.Scope.Prefix(), n.ID, n.Revision),
				Explicit:    true,
				EntryID:     n.ID,
				selection:   ExportOptions{Private: []string{n.ID}},
				fingerprint: digestJSON(n),
			},
		)
	}
	modules, err := loadModules(ctx, prefs, db)
	if err != nil {
		return choices, nil
	}
	for _, sub := range modules.items {
		if !sub.trusted {
			continue
		}
		for id := range sub.State.Overrides {
			n, ok := sub.State.Memory(id)
			if !ok {
				continue
			}
			key := sub.key() + "/" + id
			choices = append(
				choices,
				ExportChoice{
					Label:       "Detach correction · " + key,
					Explicit:    true,
					selection:   ExportOptions{Corrections: []string{key}},
					fingerprint: digestJSON(detachedMemory(key, n)),
				},
			)
		}
	}
	return choices, nil
}

// SelectedConfig copies the picked IDs before starting the asynchronous review.
func SelectedConfig(choices []ExportChoice) ExportOptions {
	out := ExportOptions{Reviewed: make(map[string]string)}
	for _, choice := range choices {
		if !choice.Selected {
			continue
		}
		s := choice.selection
		for _, id := range s.Private {
			out.Reviewed[id] = choice.fingerprint
		}
		for _, key := range s.Corrections {
			out.Reviewed[key] = choice.fingerprint
		}
		out.Settings = out.Settings || s.Settings
		out.Pin = out.Pin || s.Pin
		out.Share = out.Share || s.Share
		out.Entries = append(out.Entries, s.Entries...)
		out.Private = append(out.Private, s.Private...)
		out.Corrections = append(out.Corrections, s.Corrections...)
		out.Modules = append(out.Modules, s.Modules...)
	}
	return out
}

// ConfigExport binds a preview to its inputs and an independent new config.
type ConfigExport struct {
	destination backup.Destination
	inventory   backup.Inventory
	choice      ExportOptions
	open        OpenStore
	storage     string
}

// PrepareConfigExport performs no writes, network requests or permission changes.
func PrepareConfigExport(
	ctx context.Context,
	open OpenStore,
	destination string,
	selection ExportOptions,
) (ConfigExport, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return ConfigExport{}, err
	}
	target, err := backup.NewDestination(prefs, destination)
	if err != nil {
		return ConfigExport{}, err
	}
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return ConfigExport{}, err
	}
	selection.Entries = slices.Clone(selection.Entries)
	var references []string
	for _, key := range selection.Modules {
		if key == LocalModule {
			selection.Local = true
		} else {
			references = append(references, key)
		}
	}
	selection.Modules = references
	for _, id := range selection.Private {
		if slices.Contains(selection.Entries, id) {
			return ConfigExport{}, errors.New("choose either the private or portable revision of each note")
		}
	}
	selection.Private = slices.Clone(selection.Private)
	selection.Reviewed = maps.Clone(selection.Reviewed)
	selection.Corrections = slices.Clone(selection.Corrections)
	p := ConfigExport{destination: target, choice: selection, open: open, storage: storage}
	p.inventory, err = p.collect(ctx, prefs)
	if err != nil {
		return ConfigExport{}, err
	}
	return p, nil
}

// ErrExportSelectionChanged requires a new selection before exporting a changed private copy.
var ErrExportSelectionChanged = errors.New("private copy changed, select the export again")

func (p ConfigExport) checkPrivate(key string, n models.Memory, err error) error {
	if err != nil && !errors.Is(err, repository.ErrNoteNotFound) && !errors.Is(err, errCorrectionMissing) {
		return err
	}
	if expected, ok := p.choice.Reviewed[key]; ok && (err != nil || expected != digestJSON(n)) {
		return ErrExportSelectionChanged
	}
	return err
}

func (p ConfigExport) collect(ctx context.Context, prefs config.Settings) (backup.Inventory, error) {
	var extra []models.Memory
	if err := p.choice.CheckSharing(0); err != nil {
		return backup.Inventory{}, err
	}
	if len(p.choice.Private)+len(p.choice.Corrections) == 0 && !p.choice.Pin && !p.choice.Share {
		return backup.Build(ctx, prefs, p.choice, nil)
	}
	if p.open == nil {
		return backup.Inventory{}, errors.New("select a private database for private copies or accepted pins")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := p.open(ctx, cfg)
	if err != nil {
		return backup.Inventory{}, err
	}
	defer db.DB.Close()
	if p.choice.Pin || p.choice.Share {
		l, e := loadModules(ctx, prefs, db)
		if e != nil {
			return backup.Inventory{}, e
		}
		p.choice.Accepted, err = l.acceptedPins(p.choice)
		if err != nil {
			return backup.Inventory{}, err
		}
	}
	for _, id := range p.choice.Private {
		n, e := db.Get(ctx, id)
		if err = p.checkPrivate(id, n, e); err != nil {
			return backup.Inventory{}, err
		}
		extra = append(extra, n)
	}
	for _, key := range p.choice.Corrections {
		n, e := ModuleCorrection(ctx, prefs, db, key)
		if err = p.checkPrivate(key, n, e); err != nil {
			return backup.Inventory{}, err
		}
		extra = append(extra, n)
	}
	return backup.Build(ctx, prefs, p.choice, extra)
}

func (l *moduleLibrary) acceptedPins(choice ExportOptions) (map[string]string, error) {
	accepted := map[string]string{}
	for _, s := range l.items {
		if !choice.All && !choice.References && !slices.Contains(choice.Modules, s.key()) {
			continue
		}
		if strings.HasPrefix(s.Plugin.Repo, "local:") && s.Plugin.Ref == "" {
			continue
		}
		current := s.State.Current
		if !s.trusted || len(s.State.Pending) != 0 || current.LocalSnapshot || !isPin(current.Commit) ||
			isPin(s.Plugin.Ref) && !strings.EqualFold(s.Plugin.Ref, current.Commit) {
			continue
		}
		if s.State.Removed || current.Incomplete || len(current.Rejected) > 0 || len(current.Entries) == 0 {
			return nil, fmt.Errorf(
				"cannot pin %s at this revision, select available entries with cairn source add or export without this module",
				s.key(),
			)
		}
		accepted[s.key()] = current.Commit
	}
	return accepted, nil
}

// Summary lists the selected files and repository references without note text.
func (p ConfigExport) Summary() string {
	header := "New configuration · " + p.destination.Path + "\n"
	if len(p.choice.Private)+len(p.choice.Corrections) > 0 {
		header += fmt.Sprintf(
			"Making %d private notes and %d corrections portable.\n",
			len(p.choice.Private),
			len(p.choice.Corrections),
		)
	}
	return header + "Unselected private notes and corrections stay in this profile.\n" + p.inventory.Summary()
}

// Apply refuses stale selections and never activates the exported configuration.
func (p ConfigExport) Apply(ctx context.Context) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	key, err := prefs.GrantStorageID()
	if err != nil || key != p.storage {
		return errors.New("profile changed, review again")
	}
	latest, err := p.collect(ctx, prefs)
	if err != nil {
		return err
	}
	if latest.Digest() != p.inventory.Digest() {
		return errors.New("configuration changed, review again")
	}
	return p.destination.Write(ctx, latest)
}

func configCommand(open OpenStore) *cobra.Command {
	var choice ExportOptions
	var apply, jsonOut bool
	group := &cobra.Command{Use: "config", Short: "Create a standalone configuration"}
	cmd := &cobra.Command{
		Use:     "export DESTINATION",
		Example: "  cairn config export ./team/.cairn --entry NOTE_ID --module team/style",
		Short:   "Preview selected files and references in a new configuration",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := PrepareConfigExport(cmd.Context(), open, args[0], choice)
			if err == nil && apply {
				err = p.Apply(cmd.Context())
			}
			if err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			if jsonOut {
				err = writeJSON(cmd.OutOrStdout(), p.inventory)
			} else {
				action := "Preview only. Add --apply to write."
				if apply {
					action = "Configuration saved. No agents connected."
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), p.Summary()+action)
			}
			if err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(
		&choice.All,
		"all",
		false,
		"include all portable entries, exported project preferences, settings and module references",
	)
	f.BoolVar(&choice.Settings, "settings", false, "include validated portable settings")
	f.BoolVar(&choice.References, "references", false, "include all module references")
	f.BoolVar(&choice.Pin, "pin", false, "pin selected references to their locally accepted commits")
	f.BoolVar(&choice.Share, "pin-for-sharing", false, "export only explicitly selected, accepted module pins")
	f.StringSliceVar(&choice.Entries, "entry", nil, "portable local entry ID")
	f.StringSliceVar(
		&choice.Modules,
		"module",
		nil,
		"choose local for portable entries or alias/module for a reference",
	)
	f.StringSliceVar(&choice.Private, "private", nil, "make this private note ID portable in the new config")
	f.StringSliceVar(&choice.Corrections, "correction", nil, "detach an attributed alias/module/entry correction")
	f.BoolVar(&apply, "apply", false, "write the selected configuration")
	f.BoolVar(&jsonOut, "json", false, "print the file inventory without note text")
	group.AddCommand(cmd, refreshPinsCommand(open))
	return group
}
