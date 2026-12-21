package cli

import (
	"cmp"
	"context"
	"encoding/json"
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
}

// SourcePlan binds an approval to a specific revision, destination and selection.
type SourcePlan struct {
	SkillReview  []string          `json:"skill_review,omitempty"`
	Descriptions map[string]string `json:"descriptions,omitempty"`
	Disconnected []string          `json:"disconnected,omitempty"`
	Alias        string            `json:"alias"`
	Commit       string            `json:"commit"`
	Ref          string            `json:"ref,omitempty"`
	Available    []string          `json:"available"`
	Selected     []ModuleInfo      `json:"selected"`
	Warnings     []string          `json:"warnings,omitempty"`
	Upgrade      bool              `json:"upgrade"`
	Code         string            `json:"approval,omitempty"`
	baseline     string
	options      SourceOptions
	plugin       models.Plugin
	folder       string
	subs         []subscription
}

func sourceAlias(repo string) string {
	return strings.TrimSuffix(filepath.Base(strings.TrimRight(repo, "/")), ".git")
}

// PrepareSource reads the public catalogue and only the chosen private contents.
func PrepareSource(ctx context.Context, prefs config.Settings, o SourceOptions) (SourcePlan, error) {
	plan := SourcePlan{Alias: cmp.Or(o.Alias, sourceAlias(o.Repo)), options: o}
	if !models.ValidName(plan.Alias) || strings.EqualFold(plan.Alias, "local") {
		return plan, errors.New("use --as with a valid repository alias")
	}
	manifest, raw, err := dotfiles.Load(filesystem.NewPlan(prefs.Config.Root))
	if err != nil {
		return plan, err
	}
	plan.baseline = digestJSON(raw)
	p := models.Plugin{ID: plan.Alias, Repo: o.Repo, Path: o.Path, Ref: o.Ref}
	if filepath.IsAbs(o.Repo) || strings.HasPrefix(o.Repo, ".") || !strings.ContainsAny(o.Repo, "/:") {
		plan.folder, err = filepath.Abs(o.Repo)
		if err != nil {
			return plan, errors.New("invalid local folder")
		}
		p.Repo = "local:" + plan.Alias
	}
	snapshot, err := modules.Fetch(ctx, o.Repo, o.Ref, o.Path, o.Modules)
	if err != nil {
		return plan, err
	}
	plan.Commit, plan.Ref = snapshot.Commit, snapshot.Ref
	if plan.Ref != "" {
		p.Ref = plan.Ref
	}
	if strings.HasPrefix(p.Ref, "refs/tags/") {
		p.Ref = plan.Commit
	}
	if err = plan.selectModules(p, snapshot); err != nil {
		return plan, err
	}
	if len(plan.subs) == 0 {
		return plan, nil
	}
	plan.reviewRecipients(ctx, prefs)
	plan.Upgrade = manifest.Version == 1
	manifest.Version = 2
	if err = addPlugin(&manifest, plan.plugin); err != nil {
		return plan, err
	}
	parts := []any{
		plan.plugin,
		plan.Commit,
		plan.folder,
		prefs.Config.Root,
		prefs.StorageID(),
		raw,
		plan.Warnings,
		plan.Disconnected,
		plan.SkillReview,
	}
	for _, sub := range plan.subs {
		parts = append(parts, sub.State)
	}
	plan.Code = digestJSON(parts)[:16]
	return plan, ctx.Err()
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
		c := models.ModuleSelection{
			ID:        m.ID,
			Enabled:   true,
			Providers: opts.Providers,
			Skills:    opts.Skills,
			Entries:   opts.Entries,
			Project:   opts.Project,
		}
		if choice, ok := opts.Selections[m.ID]; ok {
			c.Providers, c.Skills = choice.Providers, choice.Skills
		}
		version := service.SelectModule(p.Commit, m.Entries, c)
		if len(version.Entries) == 0 {
			return fmt.Errorf("no eligible selected entries in %s", m.ID)
		}
		if len(m.Warnings) > 0 {
			p.Warnings = append(p.Warnings, m.Warnings...)
		}
		plugin.Modules = append(plugin.Modules, c)
		sub := subscription{
			Choice:  c,
			Plugin:  plugin,
			trusted: true,
			State:   service.ModuleState{Current: version},
			Grant:   moduleGrant{Folder: p.folder},
		}
		p.subs = append(p.subs, sub)
		p.Selected = append(p.Selected, sub.info())
	}
	if len(p.Selected) != len(opts.Modules) {
		return errors.New("select distinct module IDs from this catalogue")
	}
	p.plugin = plugin
	return nil
}

func addPlugin(m *models.Manifest, p models.Plugin) error {
	for i, old := range m.Plugins {
		if old.ID != p.ID {
			continue
		}
		if old.Repo != p.Repo || old.Path != p.Path || old.Ref != p.Ref {
			return errors.New("alias refers to another source, review its removal first")
		}
		for _, selection := range p.Modules {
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
	m.Plugins = append(m.Plugins, p)
	return m.Validate()
}

// Summary describes the proposed connection without printing memory text or local paths.
func (p *SourcePlan) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s %s\nAvailable  %s", p.Alias, p.Ref, p.Commit, strings.Join(p.Available, ", "))
	if len(p.Selected) == 0 {
		for _, id := range p.Available {
			fmt.Fprintf(&b, "\n%s   %s", id, p.Descriptions[id])
		}
		return b.String() + "\nUse --module ID to preview a selection."
	}
	for _, m := range p.Selected {
		fmt.Fprintf(&b, "\n%s", m.Summary())
	}
	if p.folder == "" {
		fmt.Fprintf(&b, "\nSource  %s  %s", p.plugin.Repo, p.plugin.Path)
	}
	for _, sub := range p.subs {
		sub.describe(&b)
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
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	fresh, err := PrepareSource(ctx, prefs, p.options)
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

func (p *SourcePlan) connect(ctx context.Context, prefs config.Settings, db *repository.Notes, l *moduleLibrary) error {
	if digestJSON(l.baseline) != p.baseline {
		return errors.New("library changed, preview again")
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
	if err := l.loadIdentity(ctx, prefs, db); err != nil {
		return err
	}
	stored, err := db.Modules(ctx, l.storage)
	if err != nil {
		return err
	}
	if err = p.reconcile(l, stored); err != nil {
		return err
	}
	l.manifest.Version = 2
	if err := addPlugin(&l.manifest, p.plugin); err != nil {
		return err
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
	f.StringVar(&opt.Project, "project", "", "narrow to this project")
	f.StringSliceVar(&opt.Modules, "module", nil, "module IDs")
	f.StringSliceVar(&opt.Entries, "entry", nil, "include only these entry IDs")
	f.StringSliceVar(&opt.Providers, "to", nil, "intended providers")
	f.BoolVar(&opt.Skills, "skills", false, "include reviewed compatible skills")
	f.StringVar(&approval, "approve", "", "code from this exact preview")
	f.BoolVar(&jsonOut, "json", false, "print a redacted review")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		opt.Repo = args[0]
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		plan, err := PrepareSource(cmd.Context(), prefs, opt)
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
	group.AddCommand(cmd)
	group.AddCommand(sourceAuthorCommands(open)...)
	return group
}

func (p *SourcePlan) reconcile(l *moduleLibrary, stored []repository.ModuleRecord) error {
	for _, s := range l.items {
		if s.Plugin.ID == p.Alias && s.trusted && s.Grant.Folder != p.folder {
			return errors.New("local source moved, choose a new alias")
		}
	}
	versions := make(map[string]int64, len(stored))
	for _, row := range stored {
		versions[row.Binding+"/"+row.Module] = row.Version
	}
	for i, sub := range p.subs {
		old := l.find(sub.key())
		if old == nil {
			p.subs[i].Version = versions[sub.key()]
			continue
		}
		sub.Version = old.Version
		if old.trusted {
			if err := sub.reselect(old); err != nil {
				return err
			}
		}
		p.subs[i] = sub
	}
	return nil
}

func (s *subscription) reselect(old *subscription) error {
	if old.policy() == s.policy() {
		previous := old.State
		previous.Refresh(s.State.Current, false)
		s.State = previous
		return nil
	}
	for id := range old.State.Overrides {
		entry, found := s.State.Current.Entries[id]
		if found && !service.SamePortablePolicy(old.State.Current.Entries[id].Entry, entry.Entry) {
			return errors.New("a corrected memory changed scope, review your correction before reconnecting")
		}
	}
	s.State.Overrides = old.State.Overrides
	s.State.Excluded = old.State.Excluded
	s.State.Paused = old.State.Paused
	return nil
}

func (s *subscription) describe(b *strings.Builder) {
	for _, id := range slices.Sorted(maps.Keys(s.State.Current.Entries)) {
		entry := s.State.Current.Entries[id]
		if entry.Kind == models.Note {
			fmt.Fprintf(
				b,
				"\nMemory  %s/%s · %s · %s · r%d",
				s.key(),
				id,
				entry.Source.Tool,
				cmp.Or(entry.Scope.Project, "personal"),
				entry.Revision,
			)
		}
	}
}

// Use the same renderer and reader checks as installation, without writing files.
func (p *SourcePlan) reviewRecipients(ctx context.Context, prefs config.Settings) {
	connected := SyncProviders(prefs)
	for _, sub := range p.subs {
		for _, name := range sub.Choice.Providers {
			if !slices.Contains(connected, name) && !slices.Contains(p.Disconnected, name) {
				p.Disconnected = append(p.Disconnected, name)
			}
		}
	}
	if !slices.ContainsFunc(p.Selected, func(m ModuleInfo) bool { return m.Skills }) {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		p.SkillReview = append(p.SkillReview, "Skills unavailable · Cannot check the user directory")
		return
	}
	s := moduleSkills{home: home, wanted: map[string]skillInstall{}}
	s.access, _, _ = readAccess(prefs)
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(moduleReceipts)
	if err != nil || found && json.Unmarshal(data, &s.receipts) != nil {
		p.SkillReview = append(p.SkillReview, "Skills unavailable · Check local skill ownership")
		return
	}
	for _, sub := range p.subs {
		s.collect(ctx, sub)
	}
	for _, sub := range p.subs {
		for _, id := range slices.Sorted(maps.Keys(sub.State.Current.Entries)) {
			entry := sub.State.Current.Entries[id]
			if entry.Kind == models.Bundle {
				p.SkillReview = append(p.SkillReview, s.previewSkill(sub, entry)...)
			}
		}
	}
}

func (s *moduleSkills) previewSkill(sub subscription, entry service.ModuleEntry) []string {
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
		next := s.wanted[dir].receipt
		if next.Module != sub.key() || next.Entry != entry.ID {
			continue
		}
		prior := s.receipts[dir]
		if filesystem.NewPlan(s.home).Exists(dir) && (prior.Module != next.Module || prior.Entry != next.Entry) {
			lines = append(lines, "Skip ~/"+dir+" · Name already in use")
			continue
		}
		readers := skillReaders(next.Tool)
		lines = append(lines, "~/"+dir+" · "+strings.Join(readers, ", "))
		served = append(served, readers...)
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
