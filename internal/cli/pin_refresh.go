package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// PinRefresh changes only commits in a previously exported sharing configuration.
type PinRefresh struct {
	Summary   string `json:"summary"`
	Code      string `json:"approval,omitempty"`
	path      string
	directory string
	plan      *filesystem.Plan
}

// PreparePinRefresh compares a team declaration with locally accepted versions without fetching.
func PreparePinRefresh(ctx context.Context, open OpenStore, path string) (PinRefresh, error) {
	var p PinRefresh
	prefs, err := config.ReadSettings("")
	if err != nil {
		return p, err
	}
	if path == "" || checkNotePath(path) != nil {
		return p, errors.New("choose the existing sharing directory without links")
	}
	p.path, err = config.ResolvePath(path)
	if err != nil {
		return p, err
	}
	if err = backup.CheckExportPath(prefs, p.path); err != nil {
		return p, err
	}
	p.directory, err = filesystem.DirectoryID(p.path)
	if err != nil {
		return p, err
	}
	p.plan = filesystem.NewPlan(p.path)
	manifest, raw, err := dotfiles.Load(p.plan)
	if err != nil || len(manifest.Plugins) == 0 || len(manifest.Entries) > 0 {
		return p, errors.New("choose a configuration exported with --pin-for-sharing")
	}
	choice := ExportOptions{Share: true}
	for _, plugin := range manifest.Plugins {
		if !isPin(plugin.Ref) {
			return p, errors.New("every source needs a full accepted commit")
		}
		for _, m := range plugin.Modules {
			choice.Modules = append(choice.Modules, plugin.ID+"/"+m.ID)
		}
	}
	export := ConfigExport{choice: choice, open: open}
	next, err := export.collect(ctx, prefs)
	if err != nil {
		return p, err
	}
	changes, err := comparePins(manifest, next)
	if err != nil {
		return p, err
	}
	if changes == "" {
		p.Summary = "All pins match accepted commits."
		return p, nil
	}
	p.Summary = "Refresh pins in " + p.path + "\n" + changes + next.Disclosure
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return p, err
	}
	p.Code = digestJSON([]any{p.path, p.directory, storage, raw, next.Digest()})[:16]
	return p, p.plan.Add(next.Files[0], raw)
}

func comparePins(old models.Manifest, next backup.Inventory) (string, error) {
	var changes strings.Builder
	if len(old.Plugins) != len(next.References) || len(next.Files) != 1 {
		return "", errors.New("source selection changed")
	}
	for i, plugin := range next.References {
		before := old.Plugins[i].Ref
		if before != plugin.Ref {
			fmt.Fprintf(&changes, "%s · %s → %s\n", plugin.ID, before, plugin.Ref)
		}
		old.Plugins[i].Ref = plugin.Ref
	}
	data, err := json.MarshalIndent(old, "", "  ")
	if err != nil || !bytes.Equal(append(data, '\n'), next.Files[0].Data) {
		return "", errors.New("repository, selection or access changed, export a new configuration for review")
	}
	return changes.String(), nil
}

// Apply requires the same destination, declaration and approved commits as the review.
func (p PinRefresh) Apply(ctx context.Context, open OpenStore) error {
	current, err := PreparePinRefresh(ctx, open, p.path)
	if err != nil {
		return err
	}
	if p.Code == "" || current.Code != p.Code {
		return errors.New("pins changed, review the configuration again")
	}
	if err = current.plan.BindRoot(); err != nil {
		return err
	}
	defer current.plan.Release()
	if id, issue := filesystem.DirectoryID(current.path); issue != nil || id != current.directory {
		return errors.New("sharing directory changed, review the configuration again")
	}
	return applyPlan(current.plan)
}

func refreshPinsCommand(open OpenStore) *cobra.Command {
	var approval string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "refresh-pins DIRECTORY",
		Short: "Review changes to the commits in a shared configuration",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().StringVar(&approval, "approve", "", "apply this exact review")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "print the proposed pin changes")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		p, err := PreparePinRefresh(cmd.Context(), open, args[0])
		if err == nil && approval != "" {
			p.Code = approval
			err = p.Apply(cmd.Context(), open)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if jsonOut {
			return writeJSON(cmd.OutOrStdout(), p)
		}
		cmd.Println(p.Summary)
		if approval != "" {
			cmd.Println("Pins refreshed. Review the Git diff before sharing.")
		} else if p.Code != "" {
			cmd.Println("Repeat with --approve", p.Code)
		}
		return nil
	}
	return cmd
}
