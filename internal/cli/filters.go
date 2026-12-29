package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/service"
)

// FilterSelection binds a filter edit to the recipient and settings the user saw.
type FilterSelection struct {
	service.DeliveryFilter

	provider, generation string
	connected            bool
}

// ProviderFilters returns the machine-local selection for one recipient.
func ProviderFilters(prefs config.Settings, provider string) (FilterSelection, error) {
	if !slices.Contains(config.Providers(), provider) {
		return FilterSelection{}, errors.New("choose a supported provider")
	}
	a, _, err := readAccess(prefs)
	return FilterSelection{
		DeliveryFilter: a.Filters[provider], provider: provider,
		generation: a.Generation, connected: slices.Contains(a.Providers, provider),
	}, err
}

// Apply replaces the reviewed selection. Only widening requires an online store.
func (s FilterSelection) Apply(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	filter service.DeliveryFilter,
) error {
	if err := filter.Validate(); err != nil {
		return err
	}
	a, prior, err := readAccess(prefs)
	if err != nil {
		return err
	}
	provider := s.provider
	connected := slices.Contains(a.Providers, provider)
	if provider == "" || s.connected != connected || s.generation != a.Generation ||
		!reflect.DeepEqual(s.DeliveryFilter, a.Filters[provider]) {
		return errors.New("memory settings changed, review filters again")
	}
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
	if a.Storage != "" {
		return a.save(prefs, prior)
	}
	if len(prior) != 0 {
		return errors.New("restore the saved library and database or reconnect before changing filters")
	}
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
	reasons := map[string]int{}
	for id, n := range items {
		switch {
		case n.Module != "" && !slices.Contains(n.Providers, tool):
			restricted++
		case !next.allows(tool, n):
			filtered++
			reasons[filter.Exclusion(cmp.Or(n.Module, n.Note.Source.Tool), n.Note.Scope.Project, id)]++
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
	var summary strings.Builder
	fmt.Fprintf(&summary, "%s · %d selected", FilterSummary(filter), accepted)
	if slices.Contains(a.Providers, tool) {
		fmt.Fprintf(&summary, " · %d added · %d removed", added, removed)
	}
	if filtered > 0 {
		fmt.Fprintf(&summary, " · %d filtered out", filtered)
		for _, reason := range slices.Sorted(maps.Keys(reasons)) {
			fmt.Fprintf(&summary, " · %s %d", reason, reasons[reason])
		}
	}
	if restricted > 0 {
		fmt.Fprintf(&summary, " · %d outside module access", restricted)
	}
	return summary.String()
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
		if !errors.Is(err, repository.ErrDatabaseUnavailable) {
			return nil, err
		}
		a, _, readErr := readAccess(prefs)
		if readErr != nil || !slices.Contains(a.Providers, tool) {
			return nil, errors.Join(err, readErr)
		}
		for key, n := range a.Records {
			if n.key() != key || !a.approved(tool, n) {
				delete(a.Records, key)
			}
		}
		return a.Records, nil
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
	p := ProviderPlan{prefs: prefs}
	narrowing := slices.Contains(a.Providers, tool) && filter.Narrows(a.Filters[tool])
	skills := ""
	if slices.Contains(a.Providers, tool) && !reflect.DeepEqual(filter.Skills, a.Filters[tool].Skills) {
		skills, err = a.previewSkills(ctx, prefs, open, tool, filter, narrowing)
		if err != nil {
			return "", err
		}
	}
	if open == nil {
		err = repository.ErrDatabaseUnavailable
	} else {
		err = p.review(ctx, open)
	}
	if err != nil {
		if narrowing && errors.Is(err, repository.ErrDatabaseUnavailable) {
			return a.preview(tool, filter, a.Records) + " (offline · approved copies only)" + skills, nil
		}
		return "", err
	}
	return p.filterSummary(&a, tool, filter, narrowing) + skills, nil
}

// Filter changes never import new topics. Narrowing only prunes existing approvals.
func (p *ProviderPlan) filterSummary(
	a *providerAccess,
	tool string,
	filter service.DeliveryFilter,
	narrowing bool,
) string {
	current := *p
	current.portable.incoming = nil
	items := current.candidates()
	pending := map[string]bool{}
	for _, n := range p.portable.incoming {
		if portableCandidate(n) && filter.Allows(n.Source.Tool, n.Scope.Project, n.ID) {
			pending[n.ID] = true
		}
	}
	next := providerAccess{Providers: []string{tool}, Filters: map[string]service.DeliveryFilter{tool: filter}}
	for id, n := range items {
		if narrowing && next.allows(tool, n) && !a.approved(tool, n) {
			pending[id] = true
			delete(items, id)
		}
	}
	summary := a.preview(tool, filter, items)
	if len(pending) > 0 {
		summary += fmt.Sprintf(" · %d pending next refresh", len(pending))
	}
	if p.portable.Skipped > 0 {
		summary += fmt.Sprintf(" · %d skipped (conflict, private or unsafe copy)", p.portable.Skipped)
	}
	return summary
}

func (a *providerAccess) previewSkills(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tool string,
	filter service.DeliveryFilter,
	narrowing bool,
) (string, error) {
	var db *repository.Notes
	if !narrowing {
		if open == nil {
			return "", repository.ErrDatabaseUnavailable
		}
		cfg := prefs.Config
		cfg.ReadOnly = true
		var err error
		db, err = open(ctx, cfg)
		if err != nil {
			return "", err
		}
		defer db.DB.Close()
	}
	s := moduleSkills{access: *a, preview: true}
	s.access.Filters = map[string]service.DeliveryFilter{}
	maps.Copy(s.access.Filters, a.Filters)
	s.access.Filters[tool] = filter
	if _, err := s.plan(ctx, prefs, db); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(s.home)
	if err != nil {
		return "", errors.New("cannot open provider home")
	}
	defer root.Close()
	var add, remove int
	var readers []string
	blocked := map[string]int{}
	for dir, wanted := range s.wanted {
		c := s.inspect(ctx, root, dir)
		prior := s.receipts[dir]
		if c.remove && len(c.previous) > 0 {
			remove++
			readers = append(readers, skillReaders(prior.Tool)...)
		}
		if c.blocked != "" {
			blocked[c.blocked]++
			owner := prior.Tool
			if len(wanted) > 0 {
				owner = wanted[0].receipt.Tool
			}
			readers = append(readers, skillReaders(owner)...)
		} else if c.install != nil {
			add++
			readers = append(readers, skillReaders(wanted[0].receipt.Tool)...)
		}
	}
	var summary strings.Builder
	fmt.Fprintf(&summary, "\nModule skills · Install or update %d · Remove %d", add, remove)
	for _, reason := range slices.Sorted(maps.Keys(blocked)) {
		fmt.Fprintf(&summary, " · Blocked %d (%s)", blocked[reason], reason)
	}
	if len(readers) > 0 {
		slices.Sort(readers)
		summary.WriteString(" · Readers " + strings.Join(slices.Compact(readers), ", "))
	}
	return summary.String(), ctx.Err()
}

type filterOptions struct {
	service.DeliveryFilter

	reset, resetSkills, pause, resume bool
}

func filtersCommand(open OpenStore) *cobra.Command {
	var filter filterOptions
	var apply, jsonOut bool
	cmd := &cobra.Command{
		Use:       "filters PROVIDER",
		Short:     "Review memory delivery and approved module skills for one provider",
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
	flags.BoolVar(
		&filter.reset,
		"clear",
		false,
		"allow all eligible memories without changing skills or resuming delivery",
	)
	flags.BoolVar(&filter.pause, "pause", false, "pause memory delivery while keeping imports and selections")
	flags.BoolVar(&filter.resume, "resume", false, "review and resume memory delivery")
	flags.StringArrayVar(&filter.Skills.Entries, "skill", nil, "exclude module skill binding/module/ID")
	flags.StringArrayVar(
		&filter.Skills.OnlyEntries,
		"only-skill",
		nil,
		"replace skill filters with these approved binding/module/IDs",
	)
	flags.BoolVar(&filter.resetSkills, "clear-skills", false, "allow all separately approved module skills")
	flags.BoolVar(&apply, "apply", false, "save the reviewed choices")
	flags.BoolVar(&jsonOut, "json", false, "print a JSON report")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := runFilters(cmd, open, args[0], filter, apply, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func (o filterOptions) selection(current service.DeliveryFilter) (service.DeliveryFilter, bool, error) {
	memory := len(o.Sources)+len(o.Projects)+len(o.Entries) > 0 ||
		len(o.OnlySources)+len(o.OnlyProjects)+len(o.OnlyEntries) > 0
	skills := len(o.Skills.Entries)+len(o.Skills.OnlyEntries) > 0
	for _, values := range []*[]string{
		&o.Sources, &o.Projects, &o.Entries, &o.OnlySources, &o.OnlyProjects, &o.OnlyEntries,
		&o.Skills.Entries, &o.Skills.OnlyEntries,
	} {
		if len(*values) > 0 {
			*values = strings.Split(strings.Join(*values, ","), ",")
		}
	}
	if o.pause && o.resume || o.reset && memory || o.resetSkills && skills {
		return current, false, errors.New("choose one delivery state and either clear or replace each selection")
	}
	if o.reset || memory {
		current.Sources, current.Projects, current.Entries = o.Sources, o.Projects, o.Entries
		current.OnlySources, current.OnlyProjects, current.OnlyEntries = o.OnlySources, o.OnlyProjects, o.OnlyEntries
	}
	if o.pause || o.resume {
		current.Paused = o.pause
	}
	if o.resetSkills || len(o.Skills.OnlyEntries) > 0 {
		current.Skills = service.SkillFilter{OnlyEntries: o.Skills.OnlyEntries}
	}
	for _, id := range o.Skills.Entries {
		if !slices.Contains(current.Skills.Entries, id) {
			current.Skills.Entries = append(current.Skills.Entries, id)
		}
	}
	return current, memory || skills || o.reset || o.resetSkills || o.pause || o.resume, current.Validate()
}

func runFilters(
	cmd *cobra.Command,
	open OpenStore,
	provider string,
	options filterOptions,
	apply, jsonOut bool,
) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	current, err := ProviderFilters(prefs, provider)
	if err != nil {
		return err
	}
	filter, changed, err := options.selection(current.DeliveryFilter)
	if err != nil {
		return err
	}
	if apply && !changed {
		return errors.New("choose a selection to apply")
	}
	state := "Current"
	if changed {
		state = "Preview only"
	}
	summary := FilterSummary(filter)
	if state != "Current" && !apply {
		summary, err = PreviewProviderFilters(cmd.Context(), prefs, open, provider, filter)
		if err != nil {
			return err
		}
	}
	if apply {
		if err = current.Apply(cmd.Context(), prefs, open, filter); err != nil {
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
		lines = append(lines, "All synced notes")
	}
	if f.Paused {
		lines = append([]string{"Memory delivery paused"}, lines...)
	}
	if f.Skills.Disabled {
		lines = append(lines, "Module skills disabled")
	}
	for _, item := range []struct {
		label  string
		values []string
	}{
		{"Exclude skill modules", f.Skills.Sources}, {"Only skill modules", f.Skills.OnlySources},
		{"Exclude skills", f.Skills.Entries}, {"Only skills", f.Skills.OnlyEntries},
	} {
		if len(item.values) > 0 {
			lines = append(lines, item.label+" "+strings.Join(item.values, ", "))
		}
	}
	return strings.Join(lines, " · ")
}
