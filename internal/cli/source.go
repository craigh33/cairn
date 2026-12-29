package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// SourceOptions selects one reviewed subset of a catalogue.
type SourceOptions struct {
	Selections                      map[string]models.ModuleSelection
	Repo, Alias, Ref, Path, Project string
	Modules, Providers, Entries     []string
	Skills                          bool
	ReviewRevisions                 bool
	projectSet                      bool
	skillsSet                       bool
	review                          string
	from                            string
}

// SourcePlan binds an approval to a specific revision, destination and selection.
type SourcePlan struct {
	SkillReview  []string                          `json:"skill_review,omitempty"`
	Descriptions map[string]string                 `json:"descriptions,omitempty"`
	Disconnected []string                          `json:"disconnected,omitempty"`
	Alias        string                            `json:"alias"`
	Commit       string                            `json:"commit"`
	PreviousPin  string                            `json:"previous_pin,omitempty"`
	Ref          string                            `json:"ref,omitempty"`
	Available    []string                          `json:"available"`
	Saved        map[string]models.ModuleSelection `json:"-"`
	Recipients   map[string][]string               `json:"recipients,omitempty"`
	Selected     []ModuleInfo                      `json:"selected"`
	Warnings     []string                          `json:"warnings,omitempty"`
	Upgrade      bool                              `json:"upgrade"`
	Code         string                            `json:"approval,omitempty"`
	baseline     string
	store        string
	storage      string
	options      SourceOptions
	plugin       models.Plugin
	folder       string
	folderID     string
	subs         []subscription
	withdrawal   *ModuleChange
}

func sourceAlias(repo string) string {
	return strings.TrimSuffix(filepath.Base(strings.TrimRight(repo, "/")), ".git")
}

// PrepareModuleSkills previews a skill selection against the approved source and recipients.
func PrepareModuleSkills(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	key string,
	enabled bool,
) (SourcePlan, error) {
	if !enabled {
		change, err := (ModuleChange{Action: disableSkills, Key: key}).Review(ctx, prefs, open)
		if err != nil {
			return SourcePlan{}, err
		}
		selected := change.Info
		selected.Skills, selected.SkillCount = false, 0
		return SourcePlan{Code: change.Code, Selected: []ModuleInfo{selected}, withdrawal: &change}, nil
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return SourcePlan{}, err
	}
	lib, err := loadModules(ctx, prefs, db)
	err = errors.Join(err, db.DB.Close())
	if err != nil {
		return SourcePlan{}, err
	}
	sub := lib.find(key)
	if sub == nil || !sub.trusted || !sub.Choice.Enabled {
		return SourcePlan{}, errors.New("review and enable this source before changing its skills")
	}
	source := sub.source()
	plan, err := PrepareSource(ctx, prefs, open, SourceOptions{
		Alias:     sub.Plugin.ID,
		Repo:      source.repo,
		Ref:       source.ref,
		Path:      sub.Plugin.Path,
		Modules:   []string{sub.Choice.ID},
		Providers: sub.Choice.Providers,
		Skills:    true,
	})
	if err == nil && len(plan.SkillReview) == 0 {
		return SourcePlan{}, errors.New("no eligible skills in this module")
	}
	return plan, err
}

// PrepareSource reads the public catalogue and only the chosen private contents.
func PrepareSource(ctx context.Context, prefs config.Settings, open OpenStore, o SourceOptions) (SourcePlan, error) {
	plan := SourcePlan{Alias: cmp.Or(o.Alias, sourceAlias(o.Repo)), options: o}
	if !models.ValidName(plan.Alias) || strings.EqualFold(plan.Alias, "local") {
		return plan, errors.New("use --as with a valid repository alias")
	}
	var db *repository.Notes
	var err error
	if len(o.Modules) > 0 {
		cfg := prefs.Config
		cfg.ReadOnly = true
		db, err = open(ctx, cfg)
		if err != nil {
			return plan, err
		}
		defer db.DB.Close()
	}
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return plan, err
	}
	plan.baseline, plan.store, plan.storage = digestJSON(l.baseline), l.store, l.storage
	l.resumePin(prefs, o)
	p, err := plan.repository(prefs, &l)
	if err != nil {
		return plan, err
	}
	snapshot, err := plan.fetch(ctx, &p)
	if err != nil {
		return plan, err
	}
	if err = plan.selectModules(p, snapshot); err != nil || len(plan.subs) == 0 {
		return plan, err
	}
	if err = plan.reconcile(&l, snapshot); err != nil {
		return plan, err
	}
	plan.reviewRecipients(ctx, prefs, l)
	plan.Upgrade = l.manifest.Version == 1
	l.manifest.Version = 2
	if err = plan.addPlugin(&l.manifest); err != nil {
		return plan, err
	}
	plan.Code = digestJSON([]any{
		plan.plugin, plan.Commit, plan.folder, plan.folderID, prefs.Config.Root, prefs.StorageID(), plan.baseline, o.review,
		plan.storage, plan.store, plan.subs, plan.Warnings, plan.Disconnected, plan.Recipients, plan.SkillReview,
	})[:16]
	return plan, ctx.Err()
}

func (p *SourcePlan) fetch(ctx context.Context, plugin *models.Plugin) (modules.Snapshot, error) {
	if isPin(plugin.Ref) && p.folder != "" {
		id, err := filesystem.DirectoryID(p.folder)
		if err != nil {
			return modules.Snapshot{}, err
		}
		p.folderID = id
	}
	snapshot, err := modules.Fetch(ctx, cmp.Or(p.folder, plugin.Repo), plugin.Ref, plugin.Path, p.options.Modules)
	if err != nil {
		return modules.Snapshot{}, err
	}
	p.Commit, p.Ref = snapshot.Commit, snapshot.Ref
	if isPin(plugin.Ref) && !strings.EqualFold(plugin.Ref, p.Commit) {
		return modules.Snapshot{}, errors.New("fetched commit differs from the requested pin")
	}
	if p.options.review == "" {
		plugin.Ref = cmp.Or(p.Ref, plugin.Ref)
		if strings.HasPrefix(plugin.Ref, "refs/tags/") {
			plugin.Ref = p.Commit
		}
	}
	return snapshot, nil
}

func (p *SourcePlan) repository(prefs config.Settings, l *moduleLibrary) (models.Plugin, error) {
	o := p.options
	if o.review != "" || o.from != "" {
		return p.reviewedRepository(prefs, l)
	}
	plugin := models.Plugin{ID: p.Alias, Repo: o.Repo, Path: o.Path, Ref: o.Ref}
	if filepath.IsAbs(o.Repo) || strings.HasPrefix(o.Repo, ".") || !strings.ContainsAny(o.Repo, "/:") {
		var err error
		p.folder, err = filepath.Abs(o.Repo)
		if err != nil {
			return plugin, errors.New("invalid local folder")
		}
		plugin.Repo = "local:" + p.Alias
	}
	p.Saved = make(map[string]models.ModuleSelection)
	for _, prior := range l.manifest.Plugins {
		if prior.ID != plugin.ID {
			continue
		}
		if prior.Repo != plugin.Repo {
			return plugin, errors.New("alias refers to another source, review its removal first")
		}
		plugin.Ref, plugin.Path = cmp.Or(o.Ref, prior.Ref), cmp.Or(o.Path, prior.Path)
		for _, choice := range prior.Modules {
			p.Saved[choice.ID] = choice
		}
		if isPin(prior.Ref) && isPin(o.Ref) && prior.Ref != o.Ref && len(o.Modules) > 0 {
			if err := p.updatePin(l, prior, plugin); err != nil {
				return plugin, err
			}
		}
		break
	}
	return plugin, nil
}

func (p *SourcePlan) selectModules(plugin models.Plugin, view modules.Snapshot) error {
	opts := p.options
	if len(opts.Modules) == 0 {
		p.Descriptions = make(map[string]string, len(view.Modules))
	}
	for _, m := range view.Modules {
		p.Available = append(p.Available, m.ID)
		if len(opts.Modules) == 0 {
			label := fmt.Sprintf(
				"%s · %d notes · %d skills · %s",
				m.Name,
				m.Notes,
				m.Skills,
				strings.Join(m.Projects, ", "),
			)
			if len(m.Warnings) > 0 {
				label = m.Name + " · review manifest"
			}
			p.Descriptions[m.ID] = label
			continue
		}
		if !slices.Contains(opts.Modules, m.ID) {
			continue
		}
		c := p.selection(m.ID)
		version := service.SelectModule(p.Commit, m.Entries, c)
		version.Rejected = m.Rejected
		eligible := len(version.Entries)
		if p.PreviousPin != "" && !c.Skills {
			// Verify selected IDs without restoring withdrawn skills to the subscription.
			check := c
			check.Skills = true
			eligible = len(service.SelectModule(p.Commit, m.Entries, check).Entries)
		}
		incompletePin := isPin(plugin.Ref) &&
			(len(m.Warnings) > 0 || len(c.Entries) > 0 && eligible != len(c.Entries))
		switch {
		case p.Saved[m.ID].Skills && !c.Skills && (eligible == 0 || incompletePin):
			return fmt.Errorf(
				"cannot keep this selection without skills, use cairn module disable-skills %s/%s",
				p.Alias,
				m.ID,
			)
		case incompletePin:
			return errors.New("pinned source is incomplete or restricted, review its declaration")
		case eligible == 0:
			return fmt.Errorf("no eligible selected entries in %s (skill bundles require approval)", m.ID)
		}
		p.Warnings = append(p.Warnings, m.Warnings...)
		plugin.Modules = append(plugin.Modules, c)
		sub := subscription{
			Choice:  c,
			Plugin:  plugin,
			trusted: true,
			State:   service.ModuleState{Current: version, ReviewRevisions: opts.ReviewRevisions},
			Grant:   moduleGrant{Folder: p.folder},
		}
		p.subs = append(p.subs, sub)
	}
	if len(p.subs) != len(opts.Modules) {
		return errors.New("select distinct module IDs from this catalogue")
	}
	p.plugin = plugin
	return nil
}

func (p *SourcePlan) selection(id string) models.ModuleSelection {
	c := p.Saved[id]
	if p.PreviousPin != "" {
		return c
	}
	opts := p.options
	c.ID, c.Enabled = id, true
	if opts.Providers != nil {
		c.Providers = opts.Providers
	}
	if opts.skillsSet || opts.Skills {
		c.Skills = opts.Skills
	}
	if opts.Entries != nil {
		c.Entries = opts.Entries
	}
	if opts.projectSet || opts.Project != "" {
		c.Project = opts.Project
	}
	if choice, ok := opts.Selections[id]; ok {
		c.Providers, c.Skills = choice.Providers, choice.Skills
	}
	return c
}

func (p *SourcePlan) addPlugin(m *models.Manifest) error {
	plugin := p.plugin
	for i, old := range m.Plugins {
		if old.ID != plugin.ID {
			continue
		}
		if old.Repo != plugin.Repo || old.Path != plugin.Path ||
			old.Ref != plugin.Ref && (p.PreviousPin == "" || old.Ref != p.PreviousPin) {
			return errors.New("alias refers to another source, review its removal first")
		}
		old.Ref = plugin.Ref
		for _, selection := range plugin.Modules {
			idx := slices.IndexFunc(old.Modules, func(c models.ModuleSelection) bool { return c.ID == selection.ID })
			if idx < 0 {
				old.Modules = append(old.Modules, selection)
			} else {
				old.Modules[idx] = selection
			}
		}
		m.Plugins[i] = old
		return m.Validate()
	}
	m.Plugins = append(m.Plugins, plugin)
	return m.Validate()
}

// Summary describes the proposed connection without printing memory text or local paths.
func (p *SourcePlan) Summary() string {
	if p.withdrawal != nil {
		return p.withdrawal.Summary()
	}
	var b strings.Builder
	if p.PreviousPin != "" {
		fmt.Fprintf(
			&b,
			"Update pin · %s → %s\nKeep local selections, exclusions and corrections.\n",
			p.PreviousPin,
			p.Commit,
		)
	}
	fmt.Fprintf(&b, "%s · %s %s\nAvailable  %s", p.Alias, p.Ref, p.Commit, strings.Join(p.Available, ", "))
	if len(p.Selected) == 0 {
		for _, id := range p.Available {
			fmt.Fprintf(&b, "\n%s   %s", id, p.Descriptions[id])
		}
		return b.String() + "\nUse --module ID to preview a selection."
	}
	for _, m := range p.Selected {
		fmt.Fprintf(&b, "\n%s · %s", m.Summary(), map[bool]string{true: "skills on", false: "skills off"}[m.Skills])
	}
	if p.folder == "" {
		fmt.Fprintf(&b, "\nSource  %s  %s", p.plugin.Repo, p.plugin.Path)
	}
	for _, sub := range p.subs {
		sub.describe(&b, p.Recipients)
	}
	if len(p.Disconnected) > 0 {
		fmt.Fprintf(&b, "\nAwaiting local sync approval · %s", strings.Join(p.Disconnected, ", "))
	}
	for _, line := range p.SkillReview {
		fmt.Fprintf(&b, "\n%s", line)
	}
	if p.Upgrade {
		b.WriteString("\nUpgrade cairn.json to v2 with a backup. Older clients cannot read v2.")
	}
	if len(p.Warnings) > 0 {
		fmt.Fprintf(&b, "\n%d items need review", len(p.Warnings))
	}
	fmt.Fprintf(
		&b,
		"\nApproved providers may send content to hosted models.\nConfirm this review with --approve %s",
		p.Code,
	)
	return b.String()
}

// Apply verifies the catalogue and local config again before installing a subscription.
func (p *SourcePlan) Apply(ctx context.Context, open OpenStore) error {
	if p.withdrawal != nil {
		change := *p.withdrawal
		change.Code = p.Code
		return change.Apply(ctx, open)
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	fresh, err := PrepareSource(ctx, prefs, open, p.options)
	if err != nil {
		return err
	}
	if p.Code == "" || fresh.Code != p.Code {
		return errors.New("source or library changed, preview again")
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return err
	}
	if err = fresh.connect(ctx, prefs, db, &lib); err != nil {
		return err
	}
	return afterModuleChange(ctx, prefs, db)
}

func (p *SourcePlan) verifySource(prefs config.Settings, l *moduleLibrary) error {
	if digestJSON(l.baseline) != p.baseline || l.storage != p.storage || p.store != "" && l.store != p.store {
		return errors.New("library changed, preview again")
	}
	if p.options.from != "" {
		r, err := l.fromCheckout(prefs, p.options.from, p.subs[0].key())
		if err != nil || r.Code == "" || r.Code != p.options.review {
			return errors.New("source declaration changed, review again")
		}
	}
	if p.folderID != "" {
		id, err := filesystem.DirectoryID(p.folder)
		if err != nil || id != p.folderID {
			return errors.New("local source folder changed, review again")
		}
	}
	return nil
}

func (p *SourcePlan) connect(ctx context.Context, prefs config.Settings, db *repository.Notes, l *moduleLibrary) error {
	if err := p.verifySource(prefs, l); err != nil {
		return err
	}
	if len(l.baseline) == 0 {
		if err := initialise(ctx, prefs.Config.Root, db); err != nil {
			return err
		}
		var err error
		l.manifest, l.baseline, err = dotfiles.Load(filesystem.NewPlan(prefs.Config.Root))
		if err != nil {
			return err
		}
	}
	l.resumePin(prefs, p.options)
	if err := l.verifyBindings(ctx, prefs, db, p.subs, p.PreviousPin); err != nil {
		return err
	}
	if p.options.review != "" && p.options.from == "" {
		return l.save(ctx, prefs, db, p.subs)
	}
	l.manifest.Version = 2
	if err := p.addPlugin(&l.manifest); err != nil {
		return err
	}
	if p.PreviousPin != "" {
		l.pin = &pinReceipt{
			From: p.PreviousPin, To: p.plugin.Ref,
			manifest: filesystem.NewPlan(prefs.Config.Root), Proofs: make(map[string][2]string),
		}
		if err := l.pin.manifest.BindRoot(); err != nil {
			return err
		}
		defer l.pin.manifest.Release()
	}
	if err := l.writeManifest(prefs); err != nil {
		return err
	}
	return l.save(ctx, prefs, db, p.subs)
}

func sourceCommand(open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "source", Short: "Preview or connect a module repository"}
	var opt SourceOptions
	var approval string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "add REPOSITORY",
		Args:  cobra.ExactArgs(1),
		Short: "Select modules at a reviewed revision",
	}
	f := cmd.Flags()
	f.StringVar(&opt.Alias, "as", "", "local alias")
	f.StringVar(&opt.Ref, "ref", "", "branch, tag or commit")
	f.StringVar(&opt.Path, "path", "", "catalogue subdirectory")
	f.StringVar(
		&opt.Project,
		"project",
		"",
		"narrow to this project, or pass an empty value to clear the saved project",
	)
	f.StringSliceVar(&opt.Modules, "module", nil, "module IDs")
	f.StringSliceVar(
		&opt.Entries,
		"entry",
		nil,
		"include only these entry IDs, or pass an empty value to clear the saved selection",
	)
	f.StringSliceVar(
		&opt.Providers,
		"to",
		nil,
		"set recipients or pass '' for private access (keeps saved recipients, starts private)",
	)
	f.BoolVar(
		&opt.Skills,
		"skills",
		false,
		"include compatible skills (keeps saved choice, starts off). Use module disable-skills to withdraw",
	)
	f.BoolVar(&opt.ReviewRevisions, reviewRevisions, false, "review each future memory revision on this machine")
	f.StringVar(&approval, "approve", "", "code from this exact preview")
	f.BoolVar(&jsonOut, "json", false, "print a redacted review")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		opt.Repo = args[0]
		opt.projectSet = cmd.Flags().Changed("project")
		opt.skillsSet = cmd.Flags().Changed("skills")
		return opt.run(cmd, open, approval, jsonOut)
	}
	group.AddCommand(cmd, sourceReviewCommand(open))
	group.AddCommand(sourceAuthorCommands(open)...)
	return group
}

func (o SourceOptions) run(cmd *cobra.Command, open OpenStore, approval string, jsonOut bool) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return exitError(report(cmd.ErrOrStderr(), err))
	}
	plan, err := PrepareSource(cmd.Context(), prefs, open, o)
	if err == nil && approval != "" {
		if plan.Code != approval {
			err = errors.New("source or selection changed, preview again")
		} else {
			err = plan.Apply(cmd.Context(), open)
		}
	}
	if err != nil {
		return exitError(report(cmd.ErrOrStderr(), err))
	}
	if jsonOut {
		return writeJSON(cmd.OutOrStdout(), plan)
	}
	if approval != "" {
		cmd.Println("Connected", plan.Alias)
	} else {
		cmd.Println(plan.Summary())
	}
	return nil
}

func (p *SourcePlan) reconcile(l *moduleLibrary, snapshot modules.Snapshot) error {
	for _, s := range l.items {
		if s.Plugin.ID == p.Alias && s.bound && s.Grant.Folder != p.folder {
			return errors.New("local source moved, choose a new alias")
		}
	}
	for i := range p.subs {
		sub := &p.subs[i]
		old := l.find(sub.key())
		if old != nil && old.Version != 0 {
			if err := p.reconcileSelection(old, sub, snapshot); err != nil {
				return err
			}
		}
		p.Selected = append(p.Selected, sub.info())
	}
	return nil
}

func (p *SourcePlan) reconcileSelection(old, sub *subscription, snapshot modules.Snapshot) error {
	if !old.acceptsBinding(*sub, p.PreviousPin) {
		return errors.New("cannot verify prior module, restore its binding or choose a new alias")
	}
	sub.Version = old.Version
	if old.resuming {
		sub.State = old.State
		return nil
	}
	rewind := snapshot.Ref != "" && !snapshot.IsAncestor(old.State.Current.Commit)
	next := sub.State.Current
	sub.State = old.State
	sub.State.ReviewRevisions = old.State.ReviewRevisions || p.options.ReviewRevisions
	if p.PreviousPin != "" {
		if err := validatePinUpdate(snapshot, old, next); err != nil {
			return err
		}
		sub.State.HistoryRef = cmp.Or(old.State.HistoryRef, p.PreviousPin)
	}
	if old.Grant.Policy == sub.policy() || p.PreviousPin != "" {
		sub.State.Refresh(next, rewind)
	} else if err := sub.State.Reselect(next, sub.Choice, rewind); err != nil {
		return err
	}
	return nil
}

func (s *subscription) describe(b *strings.Builder, recipients map[string][]string) {
	if s.Choice.Project != "" {
		fmt.Fprintf(b, "\n%s · project %s", s.key(), s.Choice.Project)
	}
	if len(s.Choice.Entries) > 0 {
		fmt.Fprintf(b, "\n%s · entries %s", s.key(), strings.Join(s.Choice.Entries, ", "))
	}
	for _, id := range slices.Sorted(maps.Keys(s.State.Current.Entries)) {
		entry := s.State.Current.Entries[id]
		if entry.Kind != models.Note {
			continue
		}
		fmt.Fprintf(
			b,
			"\nMemory  %s/%s · %s · %s · r%d",
			s.key(),
			id,
			entry.Source.Tool,
			cmp.Or(entry.Scope.Project, "personal"),
			entry.Revision,
		)
		if !s.Choice.Enabled {
			b.WriteString(" · disabled")
		} else if s.State.Excluded[id] {
			b.WriteString(" · excluded")
		} else if _, pending := s.State.Pending[id]; pending {
			b.WriteString(" · needs review")
		} else {
			if s.State.Overrides[id] != "" {
				b.WriteString(" · local correction")
			}
			fmt.Fprintf(b, " · %s", cmp.Or(strings.Join(recipients[s.key()+"/"+id], ", "), "private"))
		}
	}
}

// Use the same renderer and reader checks as installation, without writing files.
func (p *SourcePlan) reviewRecipients(ctx context.Context, prefs config.Settings, lib moduleLibrary) {
	access, _, _ := readAccess(prefs)
	p.Recipients = make(map[string][]string)
	active := slices.DeleteFunc(slices.Clone(p.subs), func(s subscription) bool { return !s.Choice.Enabled })
	for _, sub := range active {
		for _, name := range sub.Choice.Providers {
			if !slices.Contains(access.Providers, name) && !slices.Contains(p.Disconnected, name) {
				p.Disconnected = append(p.Disconnected, name)
			}
		}
		for _, note := range sub.approvedNotes() {
			item := ModuleMemory{Module: sub.key(), Note: note, Providers: sub.Choice.Providers}
			p.Recipients[item.key()] = slices.DeleteFunc(slices.Clone(item.Providers), func(tool string) bool {
				return !access.allows(tool, item)
			})
		}
	}
	if !slices.ContainsFunc(active, func(s subscription) bool {
		return s.Choice.Skills || p.Saved[s.Choice.ID].Skills
	}) {
		return
	}
	s := moduleSkills{access: access, preview: true}
	if _, err := s.load(prefs); err != nil {
		p.SkillReview = append(p.SkillReview, "Skills unavailable · Check local skill ownership")
		return
	}
	root, err := os.OpenRoot(s.home)
	if err != nil {
		p.SkillReview = append(p.SkillReview, "Skills unavailable · Cannot check the user directory")
		return
	}
	defer root.Close()
	lib.items = slices.DeleteFunc(slices.Clone(lib.items), func(old subscription) bool {
		return slices.ContainsFunc(p.subs, func(next subscription) bool { return next.key() == old.key() })
	})
	s.desired(ctx, lib, false)
	for _, sub := range active {
		s.collect(ctx, sub)
	}
	for _, sub := range active {
		p.SkillReview = append(p.SkillReview, s.previewSkills(ctx, root, sub)...)
	}
}

func (s *moduleSkills) previewSkills(ctx context.Context, root *os.Root, sub subscription) []string {
	var lines []string
	for dir, prior := range s.receipts {
		if prior.Module != sub.key() {
			continue
		}
		c := s.inspect(ctx, root, dir)
		if c.remove && (len(c.previous) > 0 || c.blocked == skillEdited) {
			lines = append(lines, sub.key()+" · Remove managed skills that lose access. Check edited files manually.")
			break
		}
	}
	for _, id := range slices.Sorted(maps.Keys(sub.State.Current.Entries)) {
		entry := sub.State.Current.Entries[id]
		lines = append(lines, s.previewSkill(ctx, root, sub, entry)...)
	}
	return lines
}

func (s *moduleSkills) previewSkill(
	ctx context.Context,
	root *os.Root,
	sub subscription,
	entry service.ModuleEntry,
) []string {
	if entry.Kind != models.Bundle {
		return nil
	}
	var scripts, executable int
	var files []models.File
	for _, f := range entry.Files {
		files = append(files, models.File{Path: f.Path, Data: f.Data})
		if f.Executable {
			executable++
		}
		if strings.HasPrefix(f.Path, "scripts/") {
			scripts++
		}
	}
	links, err := agentskills.InspectReferences(files)
	lines := []string{fmt.Sprintf("Skill %s/%s · Files %d · Scripts %d · Executable %d · External links %d",
		sub.key(), entry.ID, len(files), scripts, executable, links)}
	if err != nil {
		return append(lines, "Skip · Invalid skill references")
	}
	var served []string
	for _, dir := range slices.Sorted(maps.Keys(s.wanted)) {
		wanted := s.wanted[dir]
		if !slices.ContainsFunc(wanted, func(next skillInstall) bool {
			return next.receipt.Module == sub.key() && next.receipt.Entry == entry.ID
		}) {
			continue
		}
		readers := skillReaders(wanted[0].receipt.Tool)
		served = append(served, readers...)
		if c := s.inspect(ctx, root, dir); c.blocked != "" {
			lines = append(lines, "Skip ~/"+dir+" · "+c.blocked+" · "+strings.Join(readers, ", "))
			continue
		}
		lines = append(lines, "~/"+dir+" · "+strings.Join(readers, ", "))
	}
	for _, tool := range sub.Choice.Providers {
		if !slices.Contains(served, tool) {
			lines = append(
				lines,
				fmt.Sprintf(
					"Skip %s · Check approval, compatibility and access for %s",
					tool,
					strings.Join(skillReaders(tool), ", "),
				),
			)
		}
	}
	return lines
}
