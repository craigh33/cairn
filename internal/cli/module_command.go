package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	resumeModule    = "resume"
	keepEntry       = "keep"
	pauseModule     = "pause"
	acceptEntry     = "accept"
	excludeEntry    = "exclude"
	includeEntry    = "include"
	rollbackModule  = "rollback"
	disableModule   = "disable"
	enableModule    = "enable"
	removeModule    = "remove"
	copyModule      = "copy"
	correctModule   = "correct"
	shareModule     = "share"
	reviewRevisions = "review-revisions"
	autoUpdate      = "auto-update"
	disableSkills   = "disable-skills"
)

// ModuleChange describes one reviewed operation on a qualified module or entry.
type ModuleChange struct {
	Action       string     `json:"action"`
	Key          string     `json:"key"`
	Text         string     `json:"-"`
	Code         string     `json:"approval"`
	Info         ModuleInfo `json:"module"`
	Providers    []string   `json:"providers,omitempty"`
	Affected     []string   `json:"affected,omitempty"`
	NextStep     string     `json:"next_step,omitempty"`
	revision     *service.ModuleVersion
	detail       string
	accessDigest string
	recovery     *filesystem.Plan
	receipt      string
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
	} else if !c.localReview(err) {
		return c, err
	}
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return c, err
	}
	return c.preview(ctx, prefs, l)
}

func (c ModuleChange) localReview(err error) bool {
	switch c.Action {
	case disableModule, removeModule, shareModule, disableSkills:
		return errors.Is(err, repository.ErrDatabaseUnavailable)
	default:
		return false
	}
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
	c.recovery, c.receipt, c.accessDigest = nil, "", ""
	c.Affected, c.revision, c.NextStep = nil, nil, ""
	c.Code = digestJSON([]any{c.Action, c.Key, c.Text, l.baseline, l.storage, sub.Grant, sub.Version})[:16]
	if sub.mismatch && !sub.Choice.Enabled && c.Action == enableModule && len(parts) == 2 {
		return c.permissionReview(prefs, *sub, l)
	}
	if !sub.trusted && c.Action != disableModule && c.Action != removeModule {
		return c, errors.New("review this source with cairn source add first")
	}
	c.Info = sub.info()
	if len(parts) == 3 {
		return c.entryReview(*sub, parts[2])
	}
	switch c.Action {
	case disableSkills:
		return c.permissionReview(prefs, *sub, l)
	case shareModule:
		return c.sharingReview(ctx, prefs, *sub, l)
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
		return c.revisionReview(ctx, *sub)
	case enableModule:
		c.detail = "Resume search and delivery to approved agents using the saved selection."
	case disableModule:
		c.detail = "Stop refresh, search, skills and startup delivery. Keep private corrections."
	case pauseModule:
		c.detail = "Pause refresh. Keep approved content available."
	case resumeModule:
		return c.revisionReview(ctx, *sub)
	case reviewRevisions:
		c.detail = "Review each new memory revision on this machine. Keep the accepted text for private search and withhold changed memories from new sessions until reviewed."
	case autoUpdate:
		c.detail = "Accept future compatible memory updates automatically on this machine. Pending changes and conflicts still need review."
	default:
		return c, errors.New("select an entry with alias/module/entry")
	}
	return c, nil
}

// Reviewing a single entry advances the accepted bytes after the source
// commit has advanced. Rolling it back cannot claim that commit for export.
func (s *subscription) rollbackSnapshot() service.ModuleVersion {
	previous := *s.State.Previous
	// Rolling back another entry cannot approve a revision awaiting repair.
	if len(s.State.Current.ReviewAfterRepair) > 0 {
		markers := make(map[string]bool)
		maps.Copy(markers, previous.ReviewAfterRepair)
		for id, pending := range s.State.Current.ReviewAfterRepair {
			if pending {
				markers[id] = true
			}
		}
		previous.ReviewAfterRepair = markers
	}
	if !s.State.Current.LocalSnapshot && previous.Commit == s.State.Current.Commit &&
		!reflect.DeepEqual(previous.Entries, s.State.Current.Entries) {
		previous.LocalSnapshot = true
	}
	return previous
}

func (c ModuleChange) revisionReview(ctx context.Context, sub subscription) (ModuleChange, error) {
	before := sub.State.Current
	pending := sub.State.Pending
	switch c.Action {
	case rollbackModule:
		previous := sub.rollbackSnapshot()
		label := previous.Commit
		if previous.LocalSnapshot {
			label = "the previous local snapshot"
		}
		c.detail = "Return to " + label + " and pause refresh. Pending changes stay in review."
		if pin := sub.inactivePin(previous); pin != "" {
			c.detail += "\nThe configured pin stays at " + pin + ". Resume to review it again."
		}
	case resumeModule:
		if c.Info.ConfiguredPin == "" {
			c.detail = "Resume refresh. Existing choices and permissions still apply."
			return c, nil
		}
		p := SourcePlan{
			Alias: sub.Plugin.ID, PreviousPin: before.Commit, folder: sub.Grant.Folder,
			Saved:   map[string]models.ModuleSelection{sub.Choice.ID: sub.Choice},
			options: SourceOptions{Modules: []string{sub.Choice.ID}},
		}
		snapshot, err := p.fetch(ctx, &sub.Plugin)
		if err != nil {
			return c, err
		}
		if err = p.selectModules(sub.Plugin, snapshot); err != nil {
			return c, err
		}
		c.revision = &p.subs[0].State.Current
		if err = validatePinUpdate(snapshot, &sub, *c.revision); err != nil {
			return c, err
		}
		c.Code = digestJSON([]any{c.Code, p.folderID, c.revision})[:16]
		c.detail = "Resume the configured pin " + p.Commit + ". Existing permissions and review choices still apply."
	}
	if err := c.update(&sub); err != nil {
		return c, err
	}
	ids := slices.AppendSeq(slices.Collect(maps.Keys(before.Entries)), maps.Keys(sub.State.Current.Entries))
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if !reflect.DeepEqual(before.Entries[id], sub.State.Current.Entries[id]) ||
			!reflect.DeepEqual(pending[id], sub.State.Pending[id]) {
			c.Affected = append(c.Affected, sub.key()+"/"+id)
		}
	}
	if len(c.Affected) > 0 {
		c.detail += "\nAffected entries · " + strings.Join(c.Affected, ", ")
	}
	return c, nil
}

func (c ModuleChange) permissionReview(prefs config.Settings, sub subscription, l moduleLibrary) (ModuleChange, error) {
	if c.Action == enableModule {
		sub.Choice.Enabled = true
		grant := sub.Grant
		grant.Policy, grant.Digest, grant.Notes = sub.policy(), digestJSON(sub.State), sub.approvedNotes()
		c.recovery = filesystem.NewPlan(prefs.PrivateDir)
		name, err := l.stageRefresh(prefs, c.recovery, sub, grant)
		if err != nil {
			return c, err
		}
		sub.Grant, sub.trusted = grant, true
		c.Info, c.receipt = sub.info(), name
		c.Code = digestJSON([]any{c.Code, grant})[:16]
		c.detail = "Recover the saved revision and resume delivery to approved agents using the saved selection."
		return c, nil
	}
	if !sub.Choice.Enabled || c.Action == disableSkills && !sub.Choice.Skills {
		return c, errors.New("this selection is already disabled")
	}
	a, raw, err := readAccess(prefs)
	if err != nil {
		return c, err
	}
	hash, err := hex.DecodeString(sub.Grant.Digest)
	verified := a.Store == sub.Grant.Store && uuid.Validate(a.Epoch) == nil || len(a.Providers) == 0 && a.Store == ""
	if err != nil || len(hash) != sha256.Size || sub.Grant.Binding != sub.binding() ||
		uuid.Validate(sub.Grant.Store) != nil ||
		(len(raw) > 0 && (a.Storage != l.storage || !verified)) {
		return c, errors.New("cannot verify module approval for this library")
	}
	if l.store == "" {
		c.Info.Memories = len(sub.Grant.Notes)
	}
	c = c.describeWithdrawal(sub.Choice.Skills)
	c.accessDigest = digestJSON(raw)
	c.Code = digestJSON([]any{c.Code, c.Providers, c.accessDigest})[:16]
	return c, nil
}

func (c ModuleChange) describeWithdrawal(skills bool) ModuleChange {
	c.detail = "Stop including skills. Keep approved memories and recipients."
	if c.Action == shareModule {
		c.detail = "Stop sharing this module with all agents. Keep private memories."
		if len(c.Providers) > 0 {
			c.detail = "Keep sharing only with " + strings.Join(c.Providers, ", ") + "."
			c.detail += " Existing memory approvals and filters still apply."
		}
	}
	if skills {
		c.detail += "\nRemove managed skills that lose access, including shared installations. Edited files need manual cleanup."
		if c.Action == shareModule && slices.ContainsFunc(c.Providers, c.canInstallSkill) {
			c.NextStep = "Run cairn sync to install any replacement skills for " + strings.Join(c.Providers, ", ") + "."
			c.detail += "\n" + c.NextStep
		}
	}
	c.detail += "\nChanges apply to new sessions."
	return c
}

// Every reader of the installation directory must retain access.
func (c ModuleChange) canInstallSkill(tool string) bool {
	for _, reader := range skillReaders(tool) {
		if !slices.Contains(c.Providers, reader) {
			return false
		}
	}
	return skillRoot(tool) != ""
}

func (c ModuleChange) sharingReview(
	ctx context.Context,
	prefs config.Settings,
	sub subscription,
	l moduleLibrary,
) (ModuleChange, error) {
	if !sub.Choice.Enabled {
		return c, errors.New("enable this module before changing sharing")
	}
	proposed := sub.Choice
	proposed.Providers = c.Providers
	sub.Plugin.Modules = []models.ModuleSelection{proposed}
	manifest := models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: []models.Plugin{sub.Plugin}}
	if err := manifest.Validate(); err != nil {
		return c, err
	}
	if len(c.Providers) < len(sub.Choice.Providers) && reduction(sub.Choice.Providers, c.Providers) {
		return c.permissionReview(prefs, sub, l)
	}
	if l.store == "" {
		return c, errors.New("reconnect to add or replace module recipients")
	}
	sub.Choice = proposed
	plan := SourcePlan{subs: []subscription{sub}, Selected: []ModuleInfo{sub.info()}}
	plan.reviewRecipients(ctx, prefs, l)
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
	if c.Action == includeEntry {
		if !sub.Choice.Enabled || !sub.State.Excluded[id] {
			return c, errors.New("choose an excluded entry in an enabled module")
		}
		c.detail = ""
		saved := sub.State.Current.Entries[id]
		_, deferred := sub.State.ExcludedChanges[id]
		switch {
		case deferred, saved.Kind == models.Bundle:
			c.detail = "Return this entry to review. Delivery and installation stay off while a change is pending.\n"
		case saved.Kind != models.Note:
			c.detail = "Clear this exclusion. No selected entry is available. Check the source and your selection."
		}
		if saved.Kind == models.Note {
			c.detail += fmt.Sprintf(
				"Restore saved memory r%d · %s\n%s\nApproved agents may receive this memory. Existing filters still apply.",
				saved.Revision,
				saved.Scope.Prefix(),
				cmp.Or(sub.State.Overrides[id], saved.Content),
			)
		}
		return c, nil
	}
	n, ok := sub.State.Memory(id)
	if c.Action != keepEntry && c.Action != acceptEntry {
		if !ok {
			return c, errors.New("expected an existing memory")
		}
		c.detail = n.Content
		switch c.Action {
		case excludeEntry:
			c.detail += "\nHide this memory from search and new sessions. Restore with cairn module include " + c.Key
		case correctModule:
			c.detail += "\nPrivate edit\n" + c.Text + "\nThe source stays unchanged. Approved agents may receive this correction."
		case copyModule:
			c.detail += "\nCreate an independent local note eligible for sharing."
		default:
			return c, errors.New("expected an entry operation")
		}
		return c, nil
	}
	change, pending := sub.State.Pending[id]
	base := sub.State.Current.Entries[id]
	switch {
	case !pending:
		return c, errors.New("no pending change for this entry")
	case c.Action == keepEntry && base.Kind == models.Bundle:
		return c, errors.New("disable the skill or review the incoming change")
	}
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
	cfg.ReadOnly = c.Action == disableModule || c.Action == removeModule || c.Action == disableSkills ||
		c.accessDigest != ""
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if !c.localReview(err) {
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
	case disableModule, enableModule, removeModule, shareModule, disableSkills:
		err = l.configure(ctx, prefs, sub, next)
	case copyModule:
		note, _ := sub.State.Memory(strings.TrimPrefix(c.Key, sub.key()+"/"))
		note = detachedMemory(c.Key, note)
		note.Revision = 1
		err = db.Save(ctx, []service.Change{{Memory: note}})
	default:
		if err = next.update(sub); err == nil {
			err = l.save(ctx, prefs, db, []subscription{*sub})
		}
	}
	if err != nil {
		return err
	}
	if cfg.ReadOnly || next.accessDigest != "" {
		db = nil
	}
	return afterModuleChange(ctx, prefs, db)
}

func (c ModuleChange) update(s *subscription) error {
	id := strings.TrimPrefix(c.Key, s.key()+"/")
	switch c.Action {
	case pauseModule, resumeModule:
		s.State.Paused = c.Action == pauseModule
		if c.Action == resumeModule && c.revision != nil {
			s.State.Refresh(*c.revision, false)
		}
	case reviewRevisions, autoUpdate:
		s.State.ReviewRevisions = c.Action == reviewRevisions
	case rollbackModule:
		if s.State.PendingCommit == "" && (len(s.State.Pending) > 0 || len(s.State.ExcludedChanges) > 0) {
			s.State.PendingCommit = s.State.Current.Commit
		}
		s.State.Current = s.rollbackSnapshot()
		s.State.Previous = nil
		if s.State.Removed {
			s.State.Paused = false
			s.State.Refresh(service.ModuleVersion{Commit: s.State.Current.Commit}, false)
			s.State.Removed = true
		}
		s.State.Paused = true
	case correctModule:
		return s.State.Correct(id, c.Text)
	case acceptEntry, keepEntry:
		return s.State.Resolve(id, c.Action == acceptEntry)
	case excludeEntry:
		return s.State.Exclude(id)
	case includeEntry:
		return s.State.Include(id)
	}
	return nil
}

func (l *moduleLibrary) configure(ctx context.Context, prefs config.Settings, s *subscription, c ModuleChange) error {
	var release func()
	var err error
	if c.accessDigest != "" {
		release, err = c.withdraw(ctx, prefs, s)
	} else {
		release, err = BeginModuleChange(ctx, prefs, s.key())
	}
	if err != nil {
		return err
	}
	defer release()
	idx := slices.IndexFunc(l.manifest.Plugins, func(p models.Plugin) bool { return p.ID == s.Plugin.ID })
	p := &l.manifest.Plugins[idx]
	j := slices.IndexFunc(p.Modules, func(m models.ModuleSelection) bool { return m.ID == s.Choice.ID })
	if c.Action == removeModule {
		p.Modules = slices.Delete(p.Modules, j, j+1)
		if len(p.Modules) == 0 {
			l.manifest.Plugins = slices.Delete(l.manifest.Plugins, idx, idx+1)
		}
		s.Grant = moduleGrant{}
	} else {
		switch c.Action {
		case shareModule:
			s.Choice.Providers = c.Providers
		case disableSkills:
			s.Choice.Skills = false
		default:
			s.Choice.Enabled = c.Action == enableModule
		}
		p.Modules[j] = s.Choice
		if s.trusted || s.mismatch && c.Action == disableModule {
			s.Grant.Policy = s.policy()
		}
	}
	local := c.recovery
	if local == nil {
		local = filesystem.NewPlan(prefs.PrivateDir)
		if err = stageModuleGrant(local, l.grantFile(s.key()), s.Grant); err != nil {
			return err
		}
	}
	if err = l.writeManifest(prefs); err != nil {
		return err
	}
	if c.recovery != nil {
		return publishGrants(prefs, local, c.receipt)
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
		var text strings.Builder
		for _, i := range items {
			fmt.Fprintln(&text, i.Summary(), i.Commit, strings.Join(i.Pending, ", "))
			for _, id := range i.Excluded {
				fmt.Fprintf(&text, "  Excluded · %s/%s\n", i.Key, id)
			}
		}
		if _, err = io.WriteString(out, text.String()); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	group.AddCommand(list)
	for _, action := range []string{enableModule, disableModule, removeModule, shareModule, disableSkills, pauseModule, resumeModule, rollbackModule, acceptEntry, keepEntry, excludeEntry, includeEntry, correctModule, copyModule, reviewRevisions, autoUpdate} {
		group.AddCommand(moduleAction(open, action, &jsonOut))
	}
	return group
}
func moduleAction(open OpenStore, action string, jsonOut *bool) *cobra.Command {
	var approval, to string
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
	if action == shareModule {
		cmd.Flags().StringVar(&to, "to", "", "comma-separated module recipients, or none for private search")
		cmd.Short = "Review or replace the recipients of an approved module"
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		change.Key = args[0]
		if action == shareModule && to == "" {
			return exitError(report(cmd.ErrOrStderr(), errors.New("choose --to PROVIDERS or --to none")))
		}
		if to != "" && to != "none" {
			change.Providers = strings.Split(to, ",")
		}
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
		case plan.NextStep != "":
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Updated", plan.Key, "·", plan.NextStep)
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
