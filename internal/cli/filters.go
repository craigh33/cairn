package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"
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
	if !slices.Contains(config.Providers(), provider) {
		return errors.New("choose a supported provider")
	}
	connected := slices.Contains(a.Providers, provider)
	narrower := filter.Narrows(a.Filters[provider])
	if a.Filters == nil {
		a.Filters = map[string]service.DeliveryFilter{}
	}
	a.Filters[provider] = filter
	if connected && !narrower {
		return a.widenFilters(ctx, prefs, open, prior)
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
	if connected {
		a.restrict()
		if err = errors.Join(a.save(prefs, prior), lock.Close()); err != nil {
			return err
		}
		return reconcileAfterApproval(ctx, prefs, nil, true)
	}
	defer lock.Close()
	if a.Storage == "" {
		if err = profile().CheckPath(prefs.Config.Root); err != nil {
			return err
		}
		if err = os.MkdirAll(prefs.Config.Root, 0o700); err != nil {
			return err
		}
		if a.Storage, err = syncStorage(prefs); err != nil {
			return err
		}
		a.Generation = uuid.NewString()
	}
	return a.save(prefs, prior)
}

func (a *providerAccess) widenFilters(ctx context.Context, prefs config.Settings, open OpenStore, prior []byte) error {
	if open == nil {
		return errors.New("reconnect to review wider access")
	}
	p := ProviderPlan{prefs: prefs}
	if err := p.review(ctx, open); err != nil {
		return err
	}
	current, err := config.ReadSettings("")
	if err != nil || current.StorageID() != prefs.StorageID() || !slices.Equal(current.Enabled(), prefs.Enabled()) ||
		p.database == "" || (a.Store != "" && a.Store != p.database) {
		return errors.New("memory settings changed, review filters again")
	}
	db, err := open(ctx, current.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	a.Store = p.database
	if err = a.publish(ctx, current, db, &SyncReport{}, p.portable, prior); err != nil {
		return err
	}
	return reconcileAfterApproval(ctx, current, open, false)
}

func (a *providerAccess) preview(tool string, filter service.DeliveryFilter, items map[string]ModuleMemory) string {
	next := providerAccess{Providers: []string{tool}, Filters: map[string]service.DeliveryFilter{tool: filter}}
	accepted, added, removed, filtered, restricted := 0, 0, 0, 0, 0
	for id, n := range items {
		switch {
		case n.Module != "" && !slices.Contains(n.Providers, tool):
			restricted++
		case !next.allows(tool, n):
			filtered++
		default:
			accepted++
			if old, ok := a.Records[id]; !ok || !a.allows(tool, old) {
				added++
			}
		}
	}
	for id, old := range a.Records {
		if n, ok := items[id]; a.allows(tool, old) && (!ok || !next.allows(tool, n)) {
			removed++
		}
	}
	summary := fmt.Sprintf("%s · %d selected", FilterSummary(filter), accepted)
	if slices.Contains(a.Providers, tool) {
		summary += fmt.Sprintf(" · %d added · %d removed", added, removed)
	}
	if filtered > 0 {
		summary += fmt.Sprintf(" · %d filtered out", filtered)
	}
	if restricted > 0 {
		summary += fmt.Sprintf(" · %d outside module access", restricted)
	}
	return summary
}

// FilterCandidates returns the eligible notes available to narrow a recipient.
func FilterCandidates(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tool string,
) (map[string]ModuleMemory, error) {
	p := ProviderPlan{prefs: prefs}
	if err := p.review(ctx, open); err != nil {
		return nil, err
	}
	items := p.candidates()
	for key, n := range items {
		if n.Module != "" && !slices.Contains(n.Providers, tool) {
			delete(items, key)
		}
	}
	return items, nil
}

// PreviewProviderFilters counts the effects of a selection without installing a hook.
func PreviewProviderFilters(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tool string,
	filter service.DeliveryFilter,
) (string, error) {
	a, _, err := readAccess(prefs)
	if err != nil {
		return "", err
	}
	if slices.Contains(a.Providers, tool) && filter.Narrows(a.Filters[tool]) {
		return a.preview(tool, filter, a.Records) + " (approved copies)", nil
	}
	p := ProviderPlan{prefs: prefs}
	if err := p.review(ctx, open); err != nil {
		return "", err
	}
	return a.preview(tool, filter, p.candidates()), nil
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
	flags.StringArrayVar(&filter.Sources, "source", nil, "exclude tool or binding/module")
	flags.StringArrayVar(&filter.Projects, "project", nil, "exclude project or @personal")
	flags.StringArrayVar(&filter.Entries, "entry", nil, "exclude ID or binding/module/ID")
	flags.StringArrayVar(&filter.OnlySources, "only-source", nil, "allow only these tools or binding/module pairs")
	flags.StringArrayVar(&filter.OnlyProjects, "only-project", nil, "allow only these projects or @personal")
	flags.StringArrayVar(&filter.OnlyEntries, "only-entry", nil, "allow only these IDs or binding/module/ID")
	flags.BoolVar(&reset, "clear", false, "clear all restrictions for this provider")
	flags.BoolVar(&apply, "apply", false, "apply the entire selection")
	flags.BoolVar(&jsonOut, "json", false, "print a JSON report")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		changed := false
		for _, values := range []*[]string{
			&filter.Sources, &filter.Projects, &filter.Entries, &filter.OnlySources, &filter.OnlyProjects, &filter.OnlyEntries,
		} {
			if len(*values) > 0 {
				changed = true
				*values = strings.Split(strings.Join(*values, ","), ",")
			}
		}
		if reset && changed || apply && !reset && !changed {
			return exitError(
				report(cmd.ErrOrStderr(), errors.New("use --clear alone or supply the complete replacement selection")),
			)
		}
		if err := runFilters(cmd, open, args[0], filter, changed || reset, apply, jsonOut); err != nil {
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
	changed, apply, jsonOut bool,
) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	current, err := ProviderFilters(prefs, provider)
	if err != nil {
		return err
	}
	state := "Current"
	if !changed {
		filter = current
	} else {
		state = "Preview only"
		if err = filter.Validate(); err != nil {
			return err
		}
	}
	summary := FilterSummary(filter)
	if state != "Current" && !apply {
		summary, err = PreviewProviderFilters(cmd.Context(), prefs, open, provider, filter)
		if err != nil {
			return err
		}
	}
	if apply {
		if err = SetProviderFilters(cmd.Context(), prefs, open, provider, filter); err != nil {
			return err
		}
		state = "Saved"
	}
	connected := slices.Contains(SyncProviders(prefs), provider)
	if !connected {
		summary += " · Not connected. Review with cairn sync --to before delivery."
	}
	if jsonOut {
		return writeJSON(
			cmd.OutOrStdout(),
			map[string]any{
				"provider":  provider,
				"filter":    filter,
				"connected": connected,
				"summary":   summary,
				cmdStatus:   state,
			},
		)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s · %s · %s\n", provider, state, summary)
	return err
}

// FilterSummary describes a recipient selection without including any memory content.
func FilterSummary(f service.DeliveryFilter) string {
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
		return "All synced notes"
	}
	return strings.Join(lines, " · ")
}
