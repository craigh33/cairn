package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/service"
)

// ProviderFilters returns the machine-local selection for one recipient.
func ProviderFilters(prefs config.Settings, provider string) (service.DeliveryFilter, error) {
	if !slices.Contains(config.Providers(), provider) {
		return service.DeliveryFilter{}, errors.New("choose a supported provider")
	}
	a, _, err := readAccess(prefs)
	return a.Filters[provider], err
}

// SetProviderFilters replaces one recipient's selection. Narrowing never opens
// the database. Widening requires a successful fresh review of eligible notes.
func SetProviderFilters(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	provider string,
	filter service.DeliveryFilter,
) error {
	if err := filter.Validate(); err != nil {
		return err
	}
	a, prior, err := readAccess(prefs)
	if err != nil {
		return err
	}
	if !slices.Contains(a.Providers, provider) {
		return errors.New("connect the provider before setting delivery filters")
	}
	narrower := filter.Narrows(a.Filters[provider])
	if a.Filters == nil {
		a.Filters = map[string]service.DeliveryFilter{}
	}
	a.Filters[provider] = filter
	if !narrower {
		if open == nil {
			return errors.New("reconnect to review wider access")
		}
		p, reviewErr := PrepareProviderSync(ctx, prefs, open, a.Providers)
		if reviewErr != nil {
			return reviewErr
		}
		if !bytes.Equal(prior, p.prior) || p.database == "" || (a.Store != "" && a.Store != p.database) {
			return errors.New("memory settings changed, review filters again")
		}
		p.access.Filters = a.Filters
		return p.Apply(ctx, open)
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return err
	}
	current, raw, err := readAccess(prefs)
	if err != nil || !bytes.Equal(raw, prior) || a.Storage != current.Storage {
		_ = lock.Close()
		return errors.New("memory settings changed, review filters again")
	}
	a.restrict()
	if err = errors.Join(a.save(prefs, prior), lock.Close()); err != nil {
		return err
	}
	return reconcileAfterApproval(ctx, prefs, nil, true)
}

func filtersCommand(open OpenStore) *cobra.Command {
	var filter service.DeliveryFilter
	var reset, apply, jsonOut bool
	cmd := &cobra.Command{
		Use:       "filters PROVIDER",
		Short:     "Review or replace a provider's complete memory selection",
		Args:      cobra.ExactArgs(1),
		ValidArgs: config.Providers(),
	}
	flags := cmd.Flags()
	flags.StringSliceVar(&filter.Sources, "source", nil, "exclude tool or binding/module")
	flags.StringSliceVar(&filter.Projects, "project", nil, "exclude project or @personal")
	flags.StringSliceVar(&filter.Entries, "entry", nil, "exclude ID or binding/module/ID")
	flags.StringSliceVar(&filter.OnlySources, "only-source", nil, "allow only these tools or binding/module pairs")
	flags.StringSliceVar(&filter.OnlyProjects, "only-project", nil, "allow only these projects or @personal")
	flags.StringSliceVar(&filter.OnlyEntries, "only-entry", nil, "allow only these IDs or binding/module/ID")
	flags.BoolVar(&reset, "clear", false, "clear all restrictions for this provider")
	flags.BoolVar(&apply, "apply", false, "apply the entire selection")
	flags.BoolVar(&jsonOut, "json", false, "print a JSON report")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := runFilters(cmd, open, args[0], filter, reset, apply, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func runFilters(
	cmd *cobra.Command,
	open OpenStore,
	provider string,
	filter service.DeliveryFilter,
	reset, apply, jsonOut bool,
) error {
	flags := cmd.Flags()
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	current, err := ProviderFilters(prefs, provider)
	if err != nil {
		return err
	}
	changed := false
	for _, key := range []string{"source", "project", "entry", "only-source", "only-project", "only-entry"} {
		changed = changed || flags.Changed(key)
	}
	if reset && changed || apply && !reset && !changed {
		return errors.New("use --clear alone or supply the complete replacement selection")
	}
	state := "Current"
	if !changed && !reset {
		filter = current
	} else {
		state = "Preview only"
		if err = filter.Validate(); err != nil {
			return err
		}
	}
	if apply {
		if err = SetProviderFilters(cmd.Context(), prefs, open, provider, filter); err != nil {
			return err
		}
		state = "Saved"
	}
	if jsonOut {
		return writeJSON(cmd.OutOrStdout(), map[string]any{"provider": provider, "filter": filter, cmdStatus: state})
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s · %s · %s\n", provider, state, filterSummary(filter))
	return err
}

func filterSummary(f service.DeliveryFilter) string {
	var lines []string
	for _, item := range []struct {
		label  string
		values []string
	}{
		{"Exclude sources", f.Sources}, {"Exclude projects", f.Projects}, {"Exclude entries", f.Entries},
		{"Only sources", f.OnlySources}, {"Only projects", f.OnlyProjects}, {"Only entries", f.OnlyEntries},
	} {
		if len(item.values) > 0 {
			lines = append(lines, item.label+" "+strings.Join(item.values, ", "))
		}
	}
	if len(lines) == 0 {
		return "All eligible memories"
	}
	return strings.Join(lines, " · ")
}
