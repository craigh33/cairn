package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/github"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	repoFile       = "repo.json"
	prOpen         = "OPEN"
	fromWorking    = "working"
	fromBase       = "base"
	localRepoLabel = "[local repository]"
)

var errRepoNotSet = errors.New("bind a backup with cairn repo set first")

type boundRepo struct {
	backup.Binding

	PushedAt     int64             `json:"pushedAt,omitempty"`
	PushedBranch string            `json:"pushedBranch,omitempty"`
	Storage      string            `json:"storage"`
	GitHub       string            `json:"github,omitempty"`
	Heads        map[string]string `json:"heads,omitempty"`
}

func (b boundRepo) save(dir string, prior []byte) error {
	// Older versions require remote and must reject review destinations.
	if b.Review {
		b.GitHub, b.Remote = b.Remote, ""
	}
	data, err := json.Marshal(b)
	if err != nil {
		return errors.New("cannot encode repository binding")
	}
	if bytes.Equal(data, prior) {
		return nil
	}
	return filesystem.ReplacePrivate(dir, repoFile, data, prior)
}

// SetRepo binds an explicit Git destination on this machine, without contacting it.
func SetRepo(ctx context.Context, remote, base, branch, folder string) error {
	return setRepo(ctx, backup.Binding{Remote: remote, Base: base, Branch: branch, Folder: folder})
}

// SetGitHubRepo binds a working branch for pull requests without contacting GitHub.
func SetGitHubRepo(ctx context.Context, remote, base, branch, folder string) error {
	if _, err := github.Repository(remote); err != nil {
		return err
	}
	return setRepo(ctx, backup.Binding{Remote: remote, Base: base, Branch: branch, Folder: folder, Review: true})
}

func setRepo(ctx context.Context, binding backup.Binding) error {
	b := boundRepo{Binding: binding}
	b.Base = cmp.Or(b.Base, "main")
	b.Branch = cmp.Or(b.Branch, "cairn")
	b.Folder = cmp.Or(b.Folder, ".cairn")
	if err := b.Validate(); err != nil {
		return err
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	if b.Storage, err = prefs.GrantStorageID(); err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "repo.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	prior, _, err := filesystem.NewPlan(prefs.PrivateDir).Read(repoFile)
	if err != nil {
		return err
	}
	if prev, ok := decodeRepo(prior); ok && b.Storage == prev.Storage && b.Review == prev.Review &&
		b.Remote == prev.Remote && b.Folder == prev.Folder {
		if b.Review {
			b.Heads = prev.Heads
		}
		// Rebinding still clears the direct branch guard after a manual reconciliation.
		if b.Base == prev.Base && b.Branch == prev.Branch {
			b.PushedAt, b.PushedBranch = prev.PushedAt, prev.PushedBranch
		}
	}
	return b.save(prefs.PrivateDir, prior)
}

func decodeRepo(data []byte) (boundRepo, bool) {
	var b boundRepo
	if json.Unmarshal(data, &b) != nil || b.Review != (b.GitHub != "") || b.Review && b.Remote != "" {
		return boundRepo{}, false
	}
	if b.Review {
		b.Remote = b.GitHub
	}
	return b, b.Validate() == nil
}

func readRepo(prefs config.Settings) (boundRepo, []byte, error) {
	var b boundRepo
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return b, nil, err
	}
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(repoFile)
	if err != nil {
		return b, nil, errors.New("cannot read the local backup binding")
	}
	if !found {
		return b, nil, errRepoNotSet
	}
	b, ok := decodeRepo(data)
	if !ok {
		return b, nil, errors.New("invalid local backup binding, review cairn repo set")
	}
	key, err := prefs.GrantStorageID()
	if err != nil || key != b.Storage {
		return b, nil, errors.New("library changed, review the destination with cairn repo set")
	}
	return b, data, nil
}

// LastRepoPush reports the most recent Git backup that created or advanced a branch for this binding.
// A successful push does not imply a pull request was created or merged.
func LastRepoPush(prefs config.Settings) string {
	b, _, err := readRepo(prefs)
	if errors.Is(err, errRepoNotSet) || err == nil && b.PushedAt == 0 && b.PushedBranch == "" {
		return "No Git push recorded here"
	}
	if err != nil || b.PushedAt <= 0 || b.PushedBranch == "" || !models.ValidRef(b.PushedBranch) {
		return "Git backup history unavailable · Check the local binding"
	}
	return fmt.Sprintf("Last push %s · %s · %s/%s", time.Unix(b.PushedAt, 0).UTC().Format("2006-01-02 15:04 UTC"),
		b.PushedBranch, b.Remote, b.Folder)
}

// RepoPush is one reviewed backup of a local library to a non-base branch.
type RepoPush struct {
	backup.Push

	Source       string         `json:"source"`
	Route        string         `json:"route"`
	Remote       string         `json:"remote"`
	Base         string         `json:"base"`
	Branch       string         `json:"branch"`
	Folder       string         `json:"folder"`
	Repositories []string       `json:"repositories,omitempty"`
	Disclosure   string         `json:"disclosure,omitempty"`
	PullRequest  *github.Review `json:"pull_request,omitempty"`
	prior        []byte
	binding      backup.Binding
	repository   string
	gitApproval  string
}

// PrepareRepoPush lists exact changes without writing to the remote or user checkout.
func PrepareRepoPush(ctx context.Context) (RepoPush, error) {
	return prepareRepoPush(ctx, "", "")
}

func prepareRepoPush(ctx context.Context, base, branch string) (RepoPush, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return RepoPush{}, err
	}
	b, prior, err := readRepo(prefs)
	if err != nil {
		return RepoPush{}, err
	}
	p := RepoPush{Route: "direct", Source: "custom library", prior: prior, binding: b.Binding}
	if b.Review {
		if err = p.inspect(ctx, b, base, branch); err != nil {
			return RepoPush{}, err
		}
	} else if base != "" || branch != "" {
		return RepoPush{}, errors.New("one-off branches require cairn repo set --github")
	}
	files, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil {
		return RepoPush{}, err
	}
	p.Push, err = backup.Preview(ctx, p.binding, files)
	if err != nil {
		return RepoPush{}, err
	}
	if review := p.PullRequest; review != nil {
		if p.Tips.Base != review.BaseSHA || p.Tips.Head != review.HeadSHA {
			return RepoPush{}, errors.New("branch tips differ between Git and GitHub, preview again")
		}
		if p.binding.Published == "" && p.Tips.Head != "" && p.Tips.Head != p.Tips.Base && !p.Empty() {
			return RepoPush{}, errors.New("working branch contains unpublished edits, choose a new --branch")
		}
		p.gitApproval = p.Approval
		p.Approval = digestJSON([]any{p.gitApproval, review})
	}
	if home, homeErr := os.UserHomeDir(); homeErr == nil && prefs.Config.Root == filepath.Join(home, ".cairn") {
		p.Source = "~/.cairn"
	}
	p.Remote, p.Folder, p.Repositories = b.Remote, b.Folder, files.Repositories
	p.Disclosure = files.Disclosure
	p.Base, p.Branch = p.binding.Base, p.binding.Branch
	return p, nil
}

func (p *RepoPush) inspect(ctx context.Context, saved boundRepo, base, branch string) error {
	b := &p.binding
	b.Base, b.Branch = cmp.Or(base, b.Base), cmp.Or(branch, b.Branch)
	if strings.EqualFold(b.Branch, saved.Base) {
		return errors.New("the configured base cannot be a working branch")
	}
	if err := b.Validate(); err != nil {
		return err
	}
	repo, err := github.Repository(b.Remote)
	if err != nil {
		return err
	}
	pr, err := github.Inspect(ctx, repo, b.Base, b.Branch)
	if err != nil {
		return err
	}
	b.Published = saved.Heads[b.Branch]
	switch pr.State {
	case "CLOSED":
		return errors.New("pull request closed without merging, choose another --branch")
	case prOpen:
		if pr.PRHead != pr.HeadSHA {
			return errors.New("pull request head changed or disappeared, check GitHub before retrying")
		}
	case "MERGED":
		if pr.HeadSHA == "" && b.Published == pr.PRHead {
			b.Published = ""
		}
	}
	if b.Published != "" && pr.HeadSHA != b.Published {
		return errors.New("working branch changed or was deleted, reconcile it or choose another --branch")
	}
	p.Route, p.repository, p.PullRequest = "github", repo, &pr
	return nil
}

// NeedsApproval includes opening a pull request after a previous successful push.
func (p *RepoPush) NeedsApproval() bool {
	if p.PullRequest == nil {
		return !p.Empty() || p.Tips.Head == ""
	}
	return !p.Empty() || p.Diff != nil && !p.Diff.Empty() && p.PullRequest.State != prOpen
}

// NeedsDelete checks both the next commit and the complete pull request.
func (p *RepoPush) NeedsDelete() bool {
	return len(p.Removed) > 0 || p.Diff != nil && len(p.Diff.Removed) > 0
}

// Summary shows the audience, working branch and every change without file contents.
func (p *RepoPush) Summary() string {
	var out strings.Builder
	title := "Direct Git backup"
	if p.PullRequest != nil {
		title = "GitHub review"
	}
	fmt.Fprintf(
		&out,
		"%s · %s → %s\nBase %s · Working branch %s · %s/\n",
		title,
		p.Source,
		p.Remote,
		p.Base,
		p.Branch,
		p.Folder,
	)
	if p.Disclosure != "" {
		fmt.Fprintln(&out, p.Disclosure)
	}
	for _, repo := range p.Repositories {
		fmt.Fprintf(&out, "Repository reference · %s\n", repo)
	}
	if pr := p.PullRequest; pr != nil {
		fmt.Fprintf(&out, "Head %s\n", cmp.Or(pr.HeadSHA, "(new branch)"))
		if pr.URL != "" {
			fmt.Fprintf(&out, "%s %s %s\n", pr.URL, pr.State, pr.Decision)
		}
	}
	if p.Empty() && !p.NeedsApproval() {
		out.WriteString("No changes.")
		return out.String()
	}
	out.WriteString("Anyone with repository access can read these files and their history.\n")
	if p.Diff != nil {
		out.WriteString("Only paths are shown. Inspect local file contents before approving.\n")
		if !p.Empty() && !reflect.DeepEqual(p.BackupChanges, *p.Diff) {
			out.WriteString("Working branch changes\n")
			p.paths(&out, p.BackupChanges)
		}
		if p.Diff.Empty() {
			out.WriteString("No difference from base. No new pull request.")
		} else {
			out.WriteString("Pull request paths against " + p.Base + "\n")
			p.paths(&out, *p.Diff)
		}
	} else {
		p.paths(&out, p.BackupChanges)
	}
	return out.String()
}

func (p *RepoPush) paths(out *strings.Builder, changes service.BackupChanges) {
	for _, group := range []struct {
		marker string
		names  []string
	}{{"+", changes.Added}, {"~", changes.Changed}, {"-", changes.Removed}} {
		for _, name := range group.names {
			fmt.Fprintf(out, "%s %s/%s\n", group.marker, p.Folder, name)
		}
	}
}

// Apply rechecks local state, Git tips and review status before publishing.
func (p *RepoPush) Apply(ctx context.Context, allowDelete bool) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "repo.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	b, prior, err := readRepo(prefs)
	if err != nil || !bytes.Equal(p.prior, prior) {
		return errors.New("backup binding changed, preview again")
	}
	approval := p.Approval
	var verify func() error
	if b.Review {
		approval = p.gitApproval
		verify = func() error {
			current, checkErr := github.Inspect(ctx, p.repository, p.binding.Base, p.binding.Branch)
			if checkErr != nil {
				return checkErr
			}
			if p.PullRequest == nil || current != *p.PullRequest || digestJSON([]any{approval, current}) != p.Approval {
				return errors.New("pull request changed, preview again")
			}
			return nil
		}
	}
	files, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil {
		return err
	}
	head, err := backup.Publish(ctx, p.binding, files, approval, allowDelete, verify)
	if err != nil {
		return err
	}
	p.recordPush(&b, head)
	if err = b.save(prefs.PrivateDir, prior); err != nil {
		return errors.New("push completed, check remote and review the local binding again")
	}
	if b.Review {
		return p.finishReview(ctx, head)
	}
	return nil
}

func (p *RepoPush) recordPush(b *boundRepo, head string) {
	if b.Review {
		if b.Heads == nil {
			b.Heads = make(map[string]string)
		}
		b.Heads[p.binding.Branch] = head
	} else {
		b.Published = head
	}
	if head != p.Tips.Head {
		b.PushedAt = time.Now().Unix()
		b.PushedBranch = p.binding.Branch
	}
}

func (p *RepoPush) finishReview(ctx context.Context, head string) error {
	b, before := p.binding, p.PullRequest
	var pr github.Review
	var err error
	if before.State == prOpen || p.Diff.Empty() {
		pr, err = github.Inspect(ctx, p.repository, b.Base, b.Branch)
		if err == nil &&
			(pr.RepositoryID != before.RepositoryID || pr.HeadSHA != head || pr.BaseSHA != before.BaseSHA ||
				before.State == prOpen && (pr.URL != before.URL || pr.State != prOpen || pr.PRHead != head)) {
			err = errors.New("branch or pull request changed")
		}
	} else {
		pr, err = github.Open(ctx, p.repository, b.Base, b.Branch, head, *before)
	}
	if err != nil {
		return fmt.Errorf("working branch published, check GitHub and preview again: %w", err)
	}
	p.PullRequest = &pr
	return nil
}

// RepoBranches returns the configured working and base names without contacting Git.
func RepoBranches() (string, string, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return "", "", err
	}
	b, _, err := readRepo(prefs)
	if err != nil {
		return "", "", err
	}
	return b.Branch, b.Base, nil
}

// RepoRestore reviews one portable snapshot and an independent destination.
type RepoRestore struct {
	backup.Inventory

	From        string `json:"from"`
	Remote      string `json:"remote"`
	Branch      string `json:"branch"`
	Folder      string `json:"folder"`
	Commit      string `json:"commit"`
	Approval    string `json:"approval"`
	Destination string `json:"-"`
	target      backup.Destination
	prior       []byte
}

// PrepareRepoRestore previews either the working branch or the base without switching the active library.
func PrepareRepoRestore(ctx context.Context, destination, from string) (RepoRestore, error) {
	p := RepoRestore{From: from, Destination: destination}
	err := p.read(ctx)
	return p, err
}

func (p *RepoRestore) read(ctx context.Context) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	b, prior, err := readRepo(prefs)
	if err != nil {
		return err
	}
	if p.prior != nil && !bytes.Equal(prior, p.prior) {
		return errors.New("backup binding changed, preview again")
	}
	switch p.From {
	case fromWorking:
		p.Branch = b.Branch
	case fromBase:
		p.Branch = b.Base
	default:
		return errors.New("choose --from working or --from base")
	}
	p.target, err = backup.NewDestination(prefs, p.Destination)
	if err != nil {
		return err
	}
	p.Inventory, p.Commit, err = backup.Restore(ctx, b.Binding, p.Branch)
	if err != nil {
		return err
	}
	p.Remote, p.Folder, p.prior = b.Remote, b.Folder, prior
	p.Destination = p.target.Path
	p.Approval = digestJSON([]any{prior, p.From, p.Branch, p.Commit, p.Destination, p.Digest()})
	return nil
}

// Summary shows the destination first so it stays visible on small screens.
func (p *RepoRestore) Summary() string {
	return fmt.Sprintf("Restore into %s\nNew or empty directory only · Current library unchanged\n"+
		"Backup %s · %s/\nBranch %s (%s) at %s\n%s",
		p.Destination, p.Remote, p.Folder, p.Branch, p.From, p.Commit, p.Inventory.Summary())
}

// Apply rechecks the selected source, commit and files against this review.
func (p *RepoRestore) Apply(ctx context.Context) error {
	current := *p
	if err := current.read(ctx); err != nil {
		return err
	}
	if current.Approval != p.Approval {
		return errors.New("backup changed, preview again before restoring")
	}
	return p.write(ctx, current.Inventory)
}

func (p *RepoRestore) write(ctx context.Context, files backup.Inventory) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "repo.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, prior, readErr := readRepo(prefs); readErr != nil || !bytes.Equal(prior, p.prior) {
		return errors.New("backup binding changed, preview again")
	}
	return p.target.Write(ctx, files)
}

func repoCommand(open OpenStore) *cobra.Command {
	var base, branch, folder, approve, commit string
	var preview, remove, apply, jsonOut, review bool
	var pushBase, pushBranch string
	var from, restoreApproval string
	group := &cobra.Command{Use: "repo", Short: "Back up portable files on a separate Git branch"}
	group.PersistentFlags().BoolVar(&jsonOut, "json", false, "print a redacted review")
	bind := &cobra.Command{
		Use:   "set REMOTE",
		Short: "Save a machine-local backup destination",
		Args:  cobra.ExactArgs(1),
	}
	bind.Flags().StringVar(&base, "base", "main", "base branch, never updated")
	bind.Flags().StringVar(&branch, "branch", "cairn", "working branch")
	bind.Flags().StringVar(&folder, "path", ".cairn", "relative .cairn folder")
	bind.Flags().BoolVar(&review, "github", false, "open or update a GitHub pull request after approval")
	bind.RunE = func(cmd *cobra.Command, args []string) error {
		configure := SetRepo
		if review {
			configure = SetGitHubRepo
		}
		err := configure(cmd.Context(), args[0], base, branch, folder)
		if err == nil {
			if jsonOut {
				err = writeJSON(cmd.OutOrStdout(), map[string]bool{"configured": true})
			} else {
				_, err = fmt.Fprintln(
					cmd.OutOrStdout(),
					"Destination saved locally. Preview with cairn repo push --dry-run.",
				)
			}
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	push := &cobra.Command{
		Use:   "push",
		Short: "Preview or approve a branch backup or GitHub pull request",
		Args:  cobra.NoArgs,
	}
	push.Flags().BoolVar(&preview, "dry-run", false, "preview without publishing")
	push.Flags().BoolVar(&remove, "allow-delete", false, "also approve the listed removals")
	push.Flags().StringVar(&approve, "approve", "", "confirm this exact preview")
	push.Flags().StringVar(&pushBase, "base", "", "override the GitHub base for this push")
	push.Flags().StringVar(&pushBranch, "branch", "", "override the GitHub working branch for this push")
	push.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := pushRepo(cmd, approve, pushBase, pushBranch, preview, remove, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	restore := &cobra.Command{
		Use:   "restore DESTINATION",
		Short: "Restore the working or base branch as an independent configuration",
		Args:  cobra.ExactArgs(1),
	}
	restore.Flags().BoolVar(&apply, "apply", false, "write the restored config into an empty directory")
	restore.Flags().StringVar(&from, "from", fromWorking, "backup source, working or base")
	restore.Flags().StringVar(&commit, "commit", "", "require the full branch commit from the preview")
	restore.Flags().
		StringVar(&restoreApproval, "approve", "", "confirm this exact restore, required for the base branch")
	restore.RunE = func(cmd *cobra.Command, args []string) error {
		if err := restoreRepo(cmd, args[0], from, commit, restoreApproval, apply, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	group.AddCommand(bind, push, restore, gitSyncCommand(open, &jsonOut))
	return group
}

func pushRepo(cmd *cobra.Command, approve, base, branch string, preview, remove, jsonOut bool) error {
	if preview && approve != "" || remove && approve == "" {
		return errors.New("review first, then approve without --dry-run")
	}
	p, err := prepareRepoPush(cmd.Context(), base, branch)
	if err != nil {
		return err
	}
	publish := p.NeedsApproval()
	if approve != "" {
		err = p.CheckApproval(p.Approval, approve, remove)
		if err == nil && publish {
			err = p.Apply(cmd.Context(), remove)
		}
	}
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if jsonOut && filepath.IsAbs(p.Remote) {
		p.Remote = localRepoLabel
	}
	if jsonOut {
		return writeJSON(out, p)
	}
	_, err = fmt.Fprintln(out, p.Summary())
	if err != nil || !publish {
		return err
	}
	switch {
	case approve != "" && p.PullRequest == nil:
		_, err = fmt.Fprintln(out, "Pushed to the working branch.")
		return err
	case approve != "":
		return nil
	}
	action := "cairn repo push --approve " + p.Approval
	if base != "" {
		action += " --base '" + strings.ReplaceAll(base, "'", "'\\''") + "'"
	}
	if branch != "" {
		action += " --branch '" + strings.ReplaceAll(branch, "'", "'\\''") + "'"
	}
	if p.NeedsDelete() {
		action += " --allow-delete"
	}
	_, err = fmt.Fprintln(out, "To publish, run", action)
	return err
}

func restoreRepo(cmd *cobra.Command, destination, from, expected, approved string, apply, jsonOut bool) error {
	if cmd.Flags().Changed("approve") && (!apply || approved == "") {
		return errors.New("use --apply --approve with the code from the restore preview")
	}
	if apply && from == fromBase && approved == "" {
		return errors.New("preview with --from base, then repeat with --apply --approve CODE")
	}
	p, err := PrepareRepoRestore(cmd.Context(), destination, from)
	if errors.Is(err, backup.ErrWorkingBranchMissing) {
		return fmt.Errorf("%w with --from base", err)
	}
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("commit") && expected != p.Commit {
		return errors.New("backup commit differs from the reviewed commit, preview again before restoring")
	}
	if approved != "" && approved != p.Approval {
		return errors.New("backup or destination changed, preview again before restoring")
	}
	if apply {
		if err = p.write(cmd.Context(), p.Inventory); err != nil {
			return err
		}
	}
	if jsonOut {
		if filepath.IsAbs(p.Remote) {
			p.Remote = localRepoLabel
		}
		return writeJSON(cmd.OutOrStdout(), p)
	}
	_, err = fmt.Fprint(cmd.OutOrStdout(), p.Summary())
	if err != nil || apply {
		return err
	}
	flags := "--apply --commit " + p.Commit
	if from == fromBase {
		flags = "--from base --apply --approve " + p.Approval
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "To restore this revision, repeat with", flags)
	return err
}
