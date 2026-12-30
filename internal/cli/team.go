package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Team decisions always require a separate review before applying.
const (
	TeamOffer      = "offer"
	TeamKeep       = "keep"
	TeamAccept     = "accept"
	TeamRemove     = "remove"
	teamPreference = "preference"
	teamDocument   = "team/document"
)

// TeamSuggestion identifies an inert project item. Its body is only shown during review.
type TeamSuggestion struct {
	Key                 string `json:"key"`
	Kind                string `json:"kind"`
	Label               string `json:"label"`
	State               string `json:"state,omitempty"`
	root, stamp, marker string
	prior               []byte
	document            models.Artifact
	selectors           []string
	rule                service.PortablePreference
}

func (s TeamSuggestion) wording() string {
	if s.Kind == teamPreference {
		return s.rule.Text
	}
	return string(s.document.Files[0].Data)
}

// Title distinguishes suggestions in the private project review.
func (s TeamSuggestion) Title() string {
	if s.Kind == teamPreference {
		return s.rule.Text
	}
	return s.Label
}

func (s TeamSuggestion) details() string {
	d := s.document
	activation := "Inactive preference · Choose recipients in Project preferences"
	if s.Kind != teamPreference {
		activation = fmt.Sprintf("Revision %d · Activation %s · Targets %s", d.Revision,
			cmp.Or(d.Activation, "always in scope"), cmp.Or(strings.Join(d.Targets, ", "), "unrestricted"))
	}
	return s.Key + " · " + s.Label + "\n" + activation + "\n\n" + s.wording() + "\n"
}

// TeamSuggestions lists only explicitly selected local folders, or shareable items
// in the current project's library when no folder is supplied.
func TeamSuggestions(ctx context.Context, folders []string) ([]TeamSuggestion, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return nil, err
	}
	grant, err := w.grant(prefs)
	if err != nil {
		return nil, err
	}
	return w.teamSuggestions(ctx, folders, grant, prefs.PrivateDir)
}

func (w Workspace) teamSuggestions(
	ctx context.Context,
	folders []string,
	grant projectGrant,
	private string,
) ([]TeamSuggestion, error) {
	if len(folders) == 0 {
		return w.teamFolder(ctx, w.Root, "")
	}
	var all []TeamSuggestion
	seen := map[string]bool{}
	choices := filesystem.NewPlan(private)
	for _, dir := range folders {
		if dir == "" || checkNotePath(dir) != nil {
			return nil, errors.New("choose a local suggestions folder without links")
		}
		root, err := canonical(dir)
		if err != nil {
			return nil, err
		}
		alias := filepath.Base(root)
		if !models.ValidName(alias) || seen[strings.ToLower(alias)] {
			return nil, errors.New("choose folders with distinct short names")
		}
		seen[strings.ToLower(alias)] = true
		items, err := w.teamFolder(ctx, root, alias+"/")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", alias, err)
		}
		for _, s := range items {
			s.marker = "team/" + digestJSON([]any{grant.binding, root, s.Key}) + ".decision"
			s.prior, _, err = choices.ReadLimit(s.marker, setupFileLimit)
			if err != nil {
				return nil, err
			}
			s.State = "Pending"
			switch string(s.prior) {
			case s.stamp:
				s.State = "Kept local"
			case "accepted/" + s.stamp:
				s.State = "Previously accepted"
			}
			all = append(all, s)
		}
	}
	return all, ctx.Err()
}

func (w Workspace) teamFolder(ctx context.Context, root, prefix string) ([]TeamSuggestion, error) {
	id, err := filesystem.DirectoryID(root)
	if err != nil {
		return nil, err
	}
	p := filesystem.NewPlan(root)
	m, raw, err := dotfiles.Load(p)
	if err != nil {
		return nil, err
	}
	var keys map[string]any
	if prefix != "" && (m.Version != 1 || json.Unmarshal(raw, &keys) != nil || len(keys) != 2 ||
		keys["version"] == nil || keys["entries"] == nil) {
		return nil, errors.New("choose a v1 suggestions folder with only project entries")
	}
	copies, _, err := dotfiles.ReadPreferences(p, w.Project)
	if err != nil {
		return nil, err
	}
	var list []TeamSuggestion
	for _, r := range copies.Rules {
		label := "Preference · " + r.Source
		if r.CorrectedBy != "" {
			label += " · corrected by " + r.CorrectedBy
		}
		list = append(list, TeamSuggestion{Key: prefix + r.Key(w.Project), Kind: teamPreference, Label: label,
			rule: r, root: root, stamp: digestJSON([]any{id, root, r})})
	}
	for _, e := range m.Entries {
		if prefix == "" {
			delete(e.Extensions, managedKey)
		}
		s, readErr := w.readTeamDocument(ctx, root, e)
		if readErr != nil {
			if prefix == "" {
				continue
			}
			return nil, readErr
		}
		s.Key = prefix + e.ID
		s.stamp = digestJSON([]any{id, root, s.document.Entry, s.document.Files[0].Data})
		list = append(list, s)
	}
	return list, ctx.Err()
}

func (w Workspace) readTeamDocument(ctx context.Context, root string, e models.Entry) (TeamSuggestion, error) {
	var s TeamSuggestion
	if e.Scope.Project != w.Project || (e.Kind != models.Guidance && e.Kind != models.Conditional) {
		return s, errors.New("only instructions and rules for this project are supported")
	}
	item, err := dotfiles.ReadEntry(ctx, root, e)
	if err != nil {
		return s, err
	}
	if err = checkManagedRecord(item, e.Source.Tool); err != nil {
		return s, err
	}
	name := e.Extensions["native.path"]
	data := item.Files[0].Data
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.Contains("/"+e.Scope.Directory, "/.") || strings.ContainsAny(name, "\r\n\t") {
		return s, errors.New("choose guidance outside hidden project directories")
	}
	if len(e.Extensions) != 1 || len(e.Tags) != 0 || e.Expiry != nil || executableAt(root, e.Path) ||
		e.Path != path.Join(e.Scope.Prefix(), "instructions", e.ID+".md") || bytes.Contains(data, []byte("@")) ||
		service.Sensitive(models.File{Path: name, Data: data}) || reviewText(normalized) != normalized {
		return s, errors.New("choose plain project Markdown without private details, references or extra configuration")
	}
	switch {
	case e.Source.Tool == claudeTool && path.Dir(name) == path.Join(e.Scope.Directory, ".claude/rules") &&
		strings.HasSuffix(name, ".md") && models.ValidName(path.Base(name)):
		if s.selectors, err = teamRuleSelectors(item); err != nil {
			return s, err
		}
	case e.Source.Tool == claudeTool && name == path.Join(e.Scope.Directory, "CLAUDE.md"), e.Source.Tool == codexTool:
		if e.Kind != models.Guidance || len(e.Targets) != 0 || e.Activation != "" ||
			bytes.HasPrefix(bytes.TrimSpace(data), []byte("---")) {
			return s, errors.New("primary instructions must be unrestricted Markdown without frontmatter")
		}
	default:
		return s, errors.New("choose primary Claude or Codex instructions or a Claude path rule")
	}
	s.document, s.root, s.Kind = item, root, string(e.Kind)
	s.Label = e.Source.Tool + " · " + name
	return s, nil
}

func teamRuleSelectors(item models.Artifact) ([]string, error) {
	data := item.Files[0].Data
	current, err := claude.Rule(item.Extensions["native.path"], item.Scope, data)
	if err != nil || current.Kind != models.Conditional || current.Kind != item.Kind ||
		current.Activation != item.Activation || !slices.Equal(current.Targets, item.Targets) {
		return nil, errors.New("paths, activation and targets must match the native Claude rule")
	}
	raw, err := agentskills.Frontmatter(data)
	var fields map[string]any
	var paths []string
	if err != nil || yaml.Unmarshal(raw, &fields) != nil || len(fields) != 1 || fields["paths"] == nil ||
		json.Unmarshal([]byte(item.Activation), &paths) != nil {
		return nil, errors.New("only paths are supported in Claude rule frontmatter")
	}
	for _, selector := range paths {
		if !models.ValidPath(selector) || selector != strings.TrimSpace(selector) ||
			strings.ContainsAny(selector, ":\\\n\r") {
			return nil, errors.New("choose unambiguous project-relative rule selectors")
		}
	}
	// Only the comparison uses set semantics. Install the original rule verbatim.
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

// TeamRequest selects exact keys to offer, one incoming suggestion or a local file to withdraw.
type TeamRequest struct {
	Action, To, Output string
	Folders, Keys      []string
}

// TeamPlan binds an explicit decision to the project, sources and current destination.
type TeamPlan struct {
	Code    string `json:"approval,omitempty"`
	Blocked bool   `json:"blocked"`
	details string
	request TeamRequest
	commit  func(context.Context) error
}

// Details contains private wording and local differences. Never include it in list output.
func (p TeamPlan) Details() string { return reviewText(p.details) }

func (r TeamRequest) selection(
	ctx context.Context,
	w Workspace,
	grant projectGrant,
	private string,
) ([]TeamSuggestion, string, error) {
	if len(r.Keys) == 0 || (r.Action == TeamOffer) != (len(r.Folders) == 0) ||
		(r.Action != TeamOffer && (len(r.Keys) != 1 || r.Output != "")) {
		return nil, "", errors.New("offer local keys or choose one suggestion with --from FOLDER")
	}
	all, err := w.teamSuggestions(ctx, r.Folders, grant, private)
	if err != nil {
		return nil, "", err
	}
	var selected []TeamSuggestion
	for i, key := range r.Keys {
		index := slices.IndexFunc(all, func(s TeamSuggestion) bool { return s.Key == key })
		if index < 0 || slices.Contains(r.Keys[:i], key) {
			return nil, "", errors.New("choose distinct keys from cairn team list")
		}
		selected = append(selected, all[index])
	}
	if r.Action == TeamOffer {
		return selected, "", nil
	}
	var peers strings.Builder
	s := selected[0]
	for _, other := range all {
		sameScope := s.Kind == other.Kind && s.document.Scope == other.document.Scope &&
			slices.Equal(s.selectors, other.selectors)
		if s.Key == other.Key || (!sameScope && other.document.ID != s.document.ID) {
			continue
		}
		diff := udiff.Unified(other.Key, s.Key, other.wording(), s.wording())
		fmt.Fprintf(&peers, "\nOther source · %s · %s\n%s", other.Key, other.Label, cmp.Or(diff, "Same wording\n"))
	}
	return selected, peers.String(), nil
}

// Review never activates a recipient or writes a preference.
func (r TeamRequest) Review(ctx context.Context, open OpenStore) (TeamPlan, error) {
	p := TeamPlan{request: r}
	prefs, w, err := reviewProject()
	if err != nil {
		return p, err
	}
	grant, err := w.grant(prefs)
	if err != nil {
		return p, err
	}
	p.details = "Project · " + w.Project + "\n"
	p.Code = digestJSON([]any{grant.access, prefs.Portable.Providers, r})
	if r.Action == TeamRemove {
		return p.withdraw(w, grant)
	}
	selected, peers, err := r.selection(ctx, w, grant, prefs.PrivateDir)
	if err != nil {
		return p, err
	}
	for _, s := range selected {
		p.details += s.details() + "\n"
		p.Code = digestJSON([]any{p.Code, s.stamp, s.prior})
	}
	p.details += peers
	p.Code = digestJSON([]any{p.Code, peers})
	s := selected[0]
	switch {
	case r.Action == TeamOffer && r.To == "":
		return p.offer(prefs, w.Project, selected)
	case r.Action == TeamKeep && r.To == "":
		p.details += "\nKeep local for this revision. No provider files or approvals change."
		plan := filesystem.NewPlan(prefs.PrivateDir)
		if err = plan.Add(models.File{Path: s.marker, Data: []byte(s.stamp)}, s.prior); err != nil {
			return p, err
		}
		p.commit = func(context.Context) error { return applyPlan(plan) }
	case r.Action == TeamAccept && s.Kind == teamPreference && r.To == "":
		return p.restorePreference(ctx, open, s, prefs)
	case r.Action == TeamAccept && s.Kind != teamPreference && (r.To == claudeTool || r.To == codexTool):
		return p.install(ctx, w, grant, s)
	default:
		return p, errors.New("choose --to claude or --to codex only when accepting a document")
	}
	return p, ctx.Err()
}

func (p TeamPlan) offer(prefs config.Settings, project string, items []TeamSuggestion) (TeamPlan, error) {
	d, err := backup.NewDestination(prefs, p.request.Output)
	if err != nil {
		return p, err
	}
	if !models.ValidName(filepath.Base(d.Path)) {
		return p, errors.New("choose a short folder name starting with a letter or digit")
	}
	for dir := range strings.SplitSeq(strings.ToLower(filepath.ToSlash(d.Path)), "/") {
		if slices.Contains([]string{".claude", ".codex", ".agents", ".kiro", ".cursor", ".gemini"}, dir) {
			return p, errors.New("choose a folder outside provider directories")
		}
	}
	m := models.Manifest{Version: 1, Entries: []models.Entry{}}
	copies := dotfiles.PreferenceCopies{Version: 1, Project: project}
	plan := filesystem.NewPlan(d.Path)
	for _, s := range items {
		if s.Kind == teamPreference {
			copies.Rules = append(copies.Rules, s.rule)
			continue
		}
		m.Entries = append(m.Entries, s.document.Entry)
		if err = plan.Add(models.File{Path: s.document.Path, Data: s.document.Files[0].Data}, nil); err != nil {
			return p, err
		}
	}
	if len(copies.Rules) > 0 {
		if err = copies.Stage(plan, nil); err != nil {
			return p, err
		}
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return p, err
	}
	if err = plan.Add(models.File{Path: moduleManifest, Data: append(raw, '\n')}, nil); err != nil {
		return p, err
	}
	inventory := backup.Inventory{Files: plan.Preview()}
	p.details += "\nOffer inactive copies in " + d.Path + "\nAnyone with folder access can read these items."
	p.Code = digestJSON([]any{p.Code, d.Path, inventory.Digest()})
	p.commit = func(ctx context.Context) error { return d.Write(ctx, inventory) }
	return p, nil
}

func (p TeamPlan) restorePreference(
	ctx context.Context,
	open OpenStore,
	s TeamSuggestion,
	prefs config.Settings,
) (TeamPlan, error) {
	local, err := ProjectPreferences(ctx, open)
	if err != nil {
		return p, err
	}
	collection, err := local.portableFrom(ctx, s.root)
	if err != nil {
		return p, err
	}
	private, err := os.Stat(prefs.PrivateDir)
	if err != nil {
		return p, err
	}
	progress := filesystem.NewPlan(prefs.PrivateDir)
	pending := s.marker + ".pending"
	prior, _, err := progress.ReadLimit(pending, setupFileLimit)
	if err != nil {
		return p, err
	}
	for _, rule := range local.Items {
		p.details += "\n" + udiff.Unified("Local · "+rule.Source, s.Key, rule.Text, s.wording())
	}
	// Only the private ID assigned to this restore can complete an interrupted decision.
	resume := slices.ContainsFunc(local.Items, func(rule service.Preference) bool {
		return rule.Portable && rule.Copy() == s.rule && string(prior) == digestJSON([]any{s.stamp, s.prior, rule.ID})
	})
	p.Code = digestJSON([]any{p.Code, prior, local.Preferences, collection.raw})
	var transfer PreferenceTransfer
	stamp := prior
	if resume {
		p.details += "\nSuggestion already saved. Finish recording acceptance without changing project preferences."
	} else {
		transfer, err = collection.Select(s.rule.Key(local.Project), false)
		if err != nil {
			p.Blocked, p.Code = true, ""
			p.details += "\n" + err.Error()
			return p, ctx.Err()
		}
		p.details += "\nSave an inactive private suggestion. Approve recipients separately in Project preferences."
		p.Code = digestJSON([]any{p.Code, transfer.approval()})
		stamp = []byte(digestJSON([]any{s.stamp, s.prior, transfer.LocalID()}))
		if err = progress.Add(models.File{Path: pending, Data: stamp}, prior); err != nil {
			return p, err
		}
	}
	marker := filesystem.NewPlan(prefs.PrivateDir)
	if err = marker.Add(models.File{Path: s.marker, Data: []byte("accepted/" + s.stamp)}, s.prior); err != nil {
		return p, err
	}
	p.commit = func(ctx context.Context) error {
		if saveErr := applyPlan(progress); saveErr != nil {
			return saveErr
		}
		if !resume {
			if saveErr := transfer.Apply(ctx, open); saveErr != nil {
				return saveErr
			}
		}
		if applyPlan(marker) != nil {
			return errors.New("preference saved, review again to finish recording acceptance")
		}
		return progress.RemoveChecked(pending, string(digest(stamp)), private)
	}
	return p, nil
}

func (p TeamPlan) install(ctx context.Context, w Workspace, grant projectGrant, s TeamSuggestion) (TeamPlan, error) {
	files, err := w.startUpdates()
	if err != nil {
		return p, err
	}
	tool := p.request.To
	w.Tool = tool
	p.details += "\nRecipient · " + tool
	if tool == codexTool {
		p.details += "\nAGENTS.md is shared. Other tools that read it can see this guidance."
	}
	rendered, err := w.ManagedFiles(ctx, s.document)
	if err != nil || len(rendered) != 1 {
		p.Blocked, p.Code = true, ""
		p.details += fmt.Sprintf("\nCannot preserve the requested file or selector · %v", err)
		return p, ctx.Err()
	}
	name := rendered[0].Path
	old, exists, err := files.plan.Read(name)
	if err != nil {
		return p, err
	}
	receipt := w.managedReceipt(w.Repo, teamDocument, tool, name, grant.checkout)
	prior, known, err := files.receipts.Read(receipt)
	if err != nil {
		return p, err
	}
	p.details += "\nDestination · " + name + "\n" + udiff.Unified("Local · "+name, s.Key, string(old), s.wording())
	if known && (!exists || !bytes.Equal(prior, digest(old))) {
		p.Blocked, p.Code = true, ""
		if exists {
			p.details += "\nLocal override. Keep your edits or move the file aside."
		}
		p.details += "\nThis path has a previous team approval. With the file moved aside, review and approve " +
			"cairn team remove FILE --to " + tool + " using the destination above as FILE. Then review the suggestion again."
		return p, nil
	}
	if exists && !known {
		p.Blocked, p.Code = true, ""
		p.details += "\nLocal override. Keep your file or move it aside before accepting."
		return p, nil
	}
	if err = files.queueWithReceipt(ctx, s.document, tool, teamDocument); err != nil {
		return p, err
	}
	if len(files.Notices) > 0 || len(files.Matches) != 1 {
		p.Blocked, p.Code = true, ""
		p.details += "\n" + strings.Join(files.Notices, "\n")
		return p, nil
	}
	if err = files.receipts.Add(models.File{Path: s.marker, Data: []byte("accepted/" + s.stamp)}, s.prior); err != nil {
		return p, err
	}
	p.Code = digestJSON([]any{p.Code, rendered[0].Path, rendered[0].Data, old, prior})
	p.commit = func(context.Context) error {
		if bindErr := files.plan.BindRoot(); bindErr != nil {
			return bindErr
		}
		defer files.plan.Release()
		return files.plan.ApplyWithReceipts(filepath.Join(files.prefs.PrivateDir, "backups"), files.receipts)
	}
	return p, nil
}

func (p TeamPlan) withdraw(w Workspace, grant projectGrant) (TeamPlan, error) {
	r := p.request
	if len(r.Keys) != 1 || len(r.Folders) > 0 || r.Output != "" || (r.To != claudeTool && r.To != codexTool) {
		return p, errors.New("choose a relative project file and --to claude or --to codex")
	}
	files, err := w.startUpdates()
	if err != nil {
		return p, err
	}
	name := r.Keys[0]
	_, repo, err := w.guidanceRoot(name)
	if err != nil {
		return p, err
	}
	private, err := os.Stat(files.prefs.PrivateDir)
	if err != nil {
		return p, errors.New("cannot verify private directory")
	}
	receipt := w.managedReceipt(w.Repo, teamDocument, r.To, name, grant.checkout)
	prior, known, err := files.receipts.Read(receipt)
	if err != nil || !known {
		return p, errors.New("no team receipt for this file and recipient")
	}
	old, found, err := files.plan.Read(name)
	if err != nil {
		return p, err
	}
	p.details += "Remove · " + r.To + " · " + name
	if found && (!bytes.Equal(digest(old), prior) || executableAt(w.Repo, name)) {
		p.Blocked, p.Code = true, ""
		p.details += "\nFile edited locally. Keep your edits or restore the approved copy before removal."
		return p, nil
	}
	p.Code = digestJSON([]any{p.Code, prior, old})
	p.commit = func(context.Context) error {
		if found {
			if removeErr := files.plan.RemoveChecked(name, string(prior), repo); removeErr != nil {
				return removeErr
			}
		}
		return files.receipts.RemoveChecked(receipt, string(digest(prior)), private)
	}
	return p, nil
}

// Apply reopens all selected sources and refuses changes after review.
func (p TeamPlan) Apply(ctx context.Context, open OpenStore) error {
	prefs, _, err := reviewProject()
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "team.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	next, err := p.request.Review(ctx, open)
	if err != nil {
		return err
	}
	if p.Blocked || p.Code == "" || p.Code != next.Code || next.commit == nil {
		return errors.New("team review changed or blocked, preview again")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return next.commit(ctx)
}

func teamCommand(open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "team", Short: "Offer and review inactive project suggestions from local folders"}
	var jsonOut bool
	group.PersistentFlags().BoolVar(&jsonOut, "json", false, "show metadata only")
	for _, action := range []string{cmdList, TeamOffer, TeamAccept, TeamKeep, TeamRemove} {
		r := TeamRequest{Action: action}
		var approval string
		cmd := &cobra.Command{Use: action + " KEY", Short: action + " project suggestions", Args: cobra.ExactArgs(1)}
		if action != TeamRemove && action != TeamOffer {
			cmd.Flags().StringArrayVar(&r.Folders, "from", nil, "local suggestion folder, repeat to compare sources")
		}
		if action == TeamAccept || action == TeamRemove {
			cmd.Flags().StringVar(&r.To, "to", "", "recipient of a project document")
		}
		switch action {
		case cmdList:
			cmd.Use, cmd.Args = cmdList, cobra.NoArgs
		case TeamOffer:
			cmd.Use, cmd.Args = "offer KEY...", cobra.MinimumNArgs(1)
			cmd.Flags().StringVar(&r.Output, "output", "", "new suggestions folder")
		case TeamRemove:
			cmd.Use = "remove FILE"
		}
		if action != cmdList {
			cmd.Flags().StringVar(&approval, "approve", "", "code from this review")
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			r.Keys = args
			if err := r.run(cmd, open, approval, jsonOut); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		group.AddCommand(cmd)
	}
	return group
}

func (r TeamRequest) run(cmd *cobra.Command, open OpenStore, approval string, jsonOut bool) error {
	out := cmd.OutOrStdout()
	if r.Action == cmdList {
		items, err := TeamSuggestions(cmd.Context(), r.Folders)
		if err != nil {
			return err
		}
		if jsonOut {
			return writeJSON(out, items)
		}
		for _, s := range items {
			if _, err = fmt.Fprintln(out, s.Key, reviewText(s.Label), s.State); err != nil {
				return err
			}
		}
		return nil
	}
	p, err := r.Review(cmd.Context(), open)
	if err != nil {
		return err
	}
	if approval != "" {
		p.Code = approval
		if err = p.Apply(cmd.Context(), open); err != nil {
			return err
		}
	}
	if jsonOut {
		return writeJSON(out, p)
	}
	switch {
	case approval != "":
		_, err = fmt.Fprintln(out, "Updated team selection")
	case p.Blocked:
		_, err = fmt.Fprintln(out, p.Details())
	default:
		_, err = fmt.Fprintln(out, p.Details()+"\nRepeat with --approve "+p.Code)
	}
	return err
}
