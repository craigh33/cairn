package cli

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	resumeModule   = "resume"
	keepEntry      = "keep"
	pauseModule    = "pause"
	acceptEntry    = "accept"
	excludeEntry   = "exclude"
	rollbackModule = "rollback"
	disableModule  = "disable"
	enableModule   = "enable"
	removeModule   = "remove"
	copyModule     = "copy"
	correctModule  = "correct"
	shareModule    = "share"
)

// ModuleChange describes one reviewed operation on a qualified module or entry.
type ModuleChange struct {
	Action    string     `json:"action"`
	Key       string     `json:"key"`
	Text      string     `json:"-"`
	Code      string     `json:"approval"`
	Info      ModuleInfo `json:"module"`
	Providers []string   `json:"providers,omitempty"`
	detail    string
}

// Summary returns the private, human-readable review.
func (c ModuleChange) Summary() string {
	return fmt.Sprintf(
		"%s %s\n%s\n%s\nConfirm with --approve %s",
		c.Action,
		c.Key,
		c.Info.Summary(),
		cleanSwitchText(c.detail),
		c.Code,
	)
}

// Review checks the current revision and permissions without opening a writer.
func (c ModuleChange) Review(ctx context.Context, prefs config.Settings, open OpenStore) (ModuleChange, error) {
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if (c.Action != disableModule && c.Action != removeModule) || !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return c, err
	}
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return c, err
	}
	return c.preview(ctx, prefs, l)
}

func (c ModuleChange) preview(ctx context.Context, prefs config.Settings, l moduleLibrary) (ModuleChange, error) {
	parts := strings.Split(c.Key, "/")
	if len(parts) < 2 || len(parts) > 3 {
		return c, errors.New("use alias/module or alias/module/entry")
	}
	sub := l.find(parts[0] + "/" + parts[1])
	if sub == nil {
		return c, errors.New("unknown module")
	}
	if !sub.trusted && c.Action != disableModule && c.Action != removeModule {
		return c, errors.New("review this source with cairn source add first")
	}
	c.Info = sub.info()
	c.Code = digestJSON([]any{c.Action, c.Key, c.Text, l.baseline, l.storage, sub.Grant, sub.Version})[:16]
	if len(parts) == 3 {
		return c.entryReview(*sub, parts[2])
	}
	switch c.Action {
	case shareModule:
		return c.sharingReview(ctx, prefs, *sub)
	case removeModule:
		if l.store == "" {
			c.detail = "Forget the connection while offline. Any private corrections will become inaccessible. Disable instead to preserve your work."
			break
		}
		c.detail = fmt.Sprintf(
			"Forget the connection and withdraw access. %d local corrections will become inaccessible. Use module copy first to keep them.",
			len(sub.State.Overrides),
		)
	case rollbackModule:
		if sub.State.Previous == nil {
			return c, errors.New("no earlier snapshot")
		}
		for id := range sub.State.Overrides {
			current := sub.State.Current.Entries[id]
			previous := sub.State.Previous.Entries[id]
			if !service.SamePortablePolicy(current.Entry, previous.Entry) {
				return c, fmt.Errorf(
					"earlier snapshot has no matching scope and origin for correction %s/%s",
					sub.key(),
					id,
				)
			}
		}
		c.detail = "Return to " + sub.State.Previous.Commit + " and pause refresh."
	case enableModule:
		c.detail = "Resume search and delivery to approved agents using the saved selection."
	case disableModule:
		c.detail = "Stop refresh, search, skills and startup delivery. Keep private corrections."
	case pauseModule, resumeModule:
		c.detail = "Change refresh only. Existing choices and permissions still apply."
	default:
		return c, errors.New("select an entry with alias/module/entry")
	}
	return c, nil
}

func (c ModuleChange) sharingReview(
	ctx context.Context,
	prefs config.Settings,
	sub subscription,
) (ModuleChange, error) {
	if !sub.Choice.Enabled {
		return c, errors.New("enable this module before changing sharing")
	}
	sub.Choice.Providers = c.Providers
	sub.Plugin.Modules = []models.ModuleSelection{sub.Choice}
	manifest := models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: []models.Plugin{sub.Plugin}}
	if err := manifest.Validate(); err != nil {
		return c, err
	}
	plan := SourcePlan{subs: []subscription{sub}, Selected: []ModuleInfo{sub.info()}}
	plan.reviewRecipients(ctx, prefs)
	var b strings.Builder
	fmt.Fprintf(&b, "Proposed · %s", sub.info().Summary())
	sub.describe(&b, plan.Recipients)
	if len(plan.Disconnected) > 0 {
		fmt.Fprintf(&b, "\nAwaiting local sync approval · %s", strings.Join(plan.Disconnected, ", "))
	}
	if c.Info.Skills {
		b.WriteString(
			"\nSkill installation is on. Changing agents also changes skill access. Cairn removes managed copies that lose approval.",
		)
		for _, line := range plan.SkillReview {
			b.WriteString("\n" + line)
		}
	}
	b.WriteString("\nApproved agents may send content to hosted models.")
	c.detail = b.String()
	c.Code = digestJSON([]any{c.Code, sub.Choice, c.detail})[:16]
	return c, ctx.Err()
}

func (c ModuleChange) entryReview(sub subscription, id string) (ModuleChange, error) {
	n, ok := sub.State.Memory(id)
	change, pending := sub.State.Pending[id]
	switch c.Action {
	case keepEntry, acceptEntry:
		if !pending {
			return c, errors.New("no pending change for this entry")
		}
		base := sub.State.Current.Entries[id]
		labels := [2]string{"New entry", "Removed upstream"}
		for i, entry := range []models.Entry{base.Entry, change.Entry} {
			if entry.Kind == "" {
				continue
			}
			labels[i] = fmt.Sprintf(
				"%s r%d · %s/%s · %q · targets %q · activation %q",
				entry.Kind, entry.Revision, entry.Source.Tool, entry.Source.Format,
				path.Join(entry.Scope.Prefix(), entry.Scope.Directory), entry.Targets, entry.Activation,
			)
		}
		c.detail = fmt.Sprintf("Base · %s\n%s\nMine\n%s\nIncoming · %s\n%s",
			labels[0], base.Content, n.Content, labels[1], change.Content)
		for _, file := range change.Files {
			c.detail += fmt.Sprintf("\n%s · executable %t", file.Path, file.Executable)
		}
	case correctModule, copyModule, excludeEntry:
		if !ok {
			return c, errors.New("expected an existing memory")
		}
		c.detail = n.Content
		if c.Action == correctModule {
			c.detail += "\nPrivate edit\n" + c.Text + "\nThe source stays unchanged. Approved agents may receive this correction."
		}
		if c.Action == copyModule {
			c.detail += "\nCreate an independent local note eligible for sharing."
		}
	default:
		return c, errors.New("expected an entry operation")
	}
	return c, nil
}

// Apply checks the reviewed state again while holding the module writer lock.
func (c ModuleChange) Apply(ctx context.Context, open OpenStore) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg := prefs.Config
	cfg.ReadOnly = c.Action == disableModule || c.Action == removeModule
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if (c.Action != disableModule && c.Action != removeModule) || !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return err
	}
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return err
	}
	next, err := c.preview(ctx, prefs, l)
	if err != nil || c.Code == "" || c.Code != next.Code {
		return errors.New("module changed, review again")
	}
	sub := l.find(next.Info.Key)
	switch c.Action {
	case disableModule, enableModule, removeModule, shareModule:
		if c.Action == shareModule {
			sub.Choice.Providers = c.Providers
		}
		err = l.configure(ctx, prefs, sub, c.Action)
	case copyModule:
		note, _ := sub.State.Memory(strings.TrimPrefix(c.Key, sub.key()+"/"))
		note = detachedMemory(c.Key, note)
		note.Revision = 1
		err = db.Save(ctx, []service.Change{{Memory: note}})
	default:
		if err = c.update(sub); err == nil {
			err = l.save(ctx, prefs, db, []subscription{*sub})
		}
	}
	if err != nil {
		return err
	}
	if cfg.ReadOnly {
		db = nil
	}
	return afterModuleChange(ctx, prefs, db)
}

func (c ModuleChange) update(s *subscription) error {
	id := strings.TrimPrefix(c.Key, s.key()+"/")
	switch c.Action {
	case pauseModule, resumeModule:
		s.State.Paused = c.Action == pauseModule
	case rollbackModule:
		s.State.Current = *s.State.Previous
		s.State.Previous = nil
		s.State.Pending = nil
		s.State.Paused = true
	case correctModule:
		return s.State.Correct(id, c.Text)
	case acceptEntry, keepEntry:
		return s.State.Resolve(id, c.Action == acceptEntry)
	case excludeEntry:
		if s.State.Excluded == nil {
			s.State.Excluded = map[string]bool{}
		}
		s.State.Excluded[id] = true
		delete(s.State.Pending, id)
	}
	return nil
}

func (l *moduleLibrary) configure(ctx context.Context, prefs config.Settings, s *subscription, action string) error {
	release, err := BeginModuleChange(ctx, prefs, s.key())
	if err != nil {
		return err
	}
	defer release()
	idx := slices.IndexFunc(l.manifest.Plugins, func(p models.Plugin) bool { return p.ID == s.Plugin.ID })
	p := &l.manifest.Plugins[idx]
	j := slices.IndexFunc(p.Modules, func(m models.ModuleSelection) bool { return m.ID == s.Choice.ID })
	if action == removeModule {
		p.Modules = slices.Delete(p.Modules, j, j+1)
		if len(p.Modules) == 0 {
			l.manifest.Plugins = slices.Delete(l.manifest.Plugins, idx, idx+1)
		}
		s.Grant = moduleGrant{}
	} else {
		if action != shareModule {
			s.Choice.Enabled = action == enableModule
		}
		p.Modules[j] = s.Choice
		if s.trusted {
			s.Grant.Policy = s.policy()
		}
	}
	local := filesystem.NewPlan(prefs.PrivateDir)
	if err = stageModuleGrant(local, l.grantFile(s.key()), s.Grant); err != nil {
		return err
	}
	if err = l.writeManifest(prefs); err != nil {
		return err
	}
	return applyPlan(local)
}

func moduleCommand(open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "module", Short: "Manage private module subscriptions"}
	var jsonOut bool
	group.PersistentFlags().BoolVar(&jsonOut, "json", false, "print a redacted review")
	list := &cobra.Command{
		Use:   cmdList,
		Args:  cobra.NoArgs,
		Short: "Show the writable local library and subscribed modules",
	}
	list.RunE = func(cmd *cobra.Command, _ []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		items, err := Modules(cmd.Context(), prefs, open)
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		out := cmd.OutOrStdout()
		if jsonOut {
			if err = writeJSON(out, items); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		for _, i := range items {
			if _, err = fmt.Fprintln(out, i.Summary(), i.Commit, strings.Join(i.Pending, ", ")); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
		}
		return nil
	}
	group.AddCommand(list)
	for _, action := range []string{enableModule, disableModule, removeModule, pauseModule, resumeModule, rollbackModule, acceptEntry, keepEntry, excludeEntry, correctModule, copyModule} {
		group.AddCommand(moduleAction(open, action, &jsonOut))
	}
	return group
}
func moduleAction(open OpenStore, action string, jsonOut *bool) *cobra.Command {
	var approval string
	change := ModuleChange{Action: action}
	cmd := &cobra.Command{
		Use:   action + " KEY",
		Args:  cobra.ExactArgs(1),
		Short: action + " a module or qualified entry",
	}
	cmd.Flags().StringVar(&approval, "approve", "", "code from this review")
	if action == correctModule {
		cmd.Flags().StringVar(&change.Text, "text", "", "private correction")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		change.Key = args[0]
		plan, err := change.Review(cmd.Context(), prefs, open)
		if err == nil && approval != "" {
			plan.Code = approval
			err = plan.Apply(cmd.Context(), open)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		switch {
		case *jsonOut:
			err = writeJSON(cmd.OutOrStdout(), plan)
		case approval == "":
			_, err = fmt.Fprintln(cmd.OutOrStdout(), plan.Summary())
		default:
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Updated", plan.Key)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}
