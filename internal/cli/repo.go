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
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
)

const repoFile = "repo.json"

type boundRepo struct {
	backup.Binding

	Storage string `json:"storage"`
}

func (b boundRepo) save(dir string, prior []byte) error {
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
	b := boundRepo{Binding: backup.Binding{
		Remote: remote, Base: cmp.Or(base, "main"), Branch: cmp.Or(branch, "cairn"), Folder: cmp.Or(folder, ".cairn"),
	}}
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
	return b.save(prefs.PrivateDir, prior)
}

func readRepo(prefs config.Settings) (boundRepo, []byte, error) {
	var b boundRepo
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return b, nil, err
	}
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(repoFile)
	if err != nil || !found {
		return b, nil, errors.New("bind a backup with cairn repo set first")
	}
	if json.Unmarshal(data, &b) != nil || b.Validate() != nil {
		return b, nil, errors.New("invalid local backup binding, review cairn repo set")
	}
	key, err := prefs.GrantStorageID()
	if err != nil || key != b.Storage {
		return b, nil, errors.New("library changed, review the destination with cairn repo set")
	}
	return b, data, nil
}

// RepoPush is one reviewed backup of a local library to a non-base branch.
type RepoPush struct {
	backup.Push

	Source       string   `json:"source"`
	Route        string   `json:"route"`
	Remote       string   `json:"remote"`
	Base         string   `json:"base"`
	Branch       string   `json:"branch"`
	Folder       string   `json:"folder"`
	Repositories []string `json:"repositories,omitempty"`
	prior        []byte
}

// PrepareRepoPush lists exact changes without writing to the remote or user checkout.
func PrepareRepoPush(ctx context.Context) (RepoPush, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return RepoPush{}, err
	}
	b, prior, err := readRepo(prefs)
	if err != nil {
		return RepoPush{}, err
	}
	files, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil {
		return RepoPush{}, err
	}
	p, err := backup.Preview(ctx, b.Binding, files)
	if err != nil {
		return RepoPush{}, err
	}
	source := "custom library"
	if home, homeErr := os.UserHomeDir(); homeErr == nil && prefs.Config.Root == filepath.Join(home, ".cairn") {
		source = "~/.cairn"
	}
	return RepoPush{
		Push:         p,
		Source:       source,
		Route:        "direct",
		Remote:       b.Remote,
		Base:         b.Base,
		Branch:       b.Branch,
		Folder:       b.Folder,
		Repositories: files.Repositories,
		prior:        prior,
	}, nil
}

// Summary shows the audience, working branch and every change without file contents.
func (p RepoPush) Summary() string {
	var out strings.Builder
	fmt.Fprintf(
		&out,
		"Direct Git backup · %s → %s\nBase %s · Working branch %s · %s/\n",
		p.Source,
		p.Remote,
		p.Base,
		p.Branch,
		p.Folder,
	)
	for _, repo := range p.Repositories {
		fmt.Fprintf(&out, "Repository reference · %s\n", repo)
	}
	if p.Empty() && p.Tips.Head != "" {
		out.WriteString("No changes.")
		return out.String()
	}
	out.WriteString("Anyone with repository access can read these files and their history.\n")
	for _, group := range []struct {
		marker string
		names  []string
	}{{"+", p.Added}, {"~", p.Changed}, {"-", p.Removed}} {
		for _, name := range group.names {
			fmt.Fprintf(&out, "%s %s/%s\n", group.marker, p.Folder, name)
		}
	}
	return out.String()
}

// Apply rechecks local state and Git tips before making a direct, non-forced push.
func (p RepoPush) Apply(ctx context.Context, allowDelete bool) error {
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
	files, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil {
		return err
	}
	b.Published, err = backup.Publish(ctx, b.Binding, files, p.Approval, allowDelete)
	if err != nil {
		return err
	}
	if err = b.save(prefs.PrivateDir, prior); err != nil {
		return errors.New("push completed, check remote and review the local binding again")
	}
	return nil
}

func repoCommand(open OpenStore) *cobra.Command {
	var base, branch, folder, approve, commit string
	var preview, remove, apply, jsonOut bool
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
	bind.RunE = func(cmd *cobra.Command, args []string) error {
		err := SetRepo(cmd.Context(), args[0], base, branch, folder)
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
		Short: "Preview or approve a direct push to the working branch",
		Args:  cobra.NoArgs,
	}
	push.Flags().BoolVar(&preview, "dry-run", false, "preview without publishing")
	push.Flags().BoolVar(&remove, "allow-delete", false, "also approve the listed removals")
	push.Flags().StringVar(&approve, "approve", "", "confirm this exact preview for a direct push")
	push.RunE = func(cmd *cobra.Command, _ []string) error {
		if err := pushRepo(cmd, approve, preview, remove, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	restore := &cobra.Command{
		Use:   "restore DESTINATION",
		Short: "Restore the working branch as an independent configuration",
		Args:  cobra.ExactArgs(1),
	}
	restore.Flags().BoolVar(&apply, "apply", false, "write the restored config into an empty directory")
	restore.Flags().StringVar(&commit, "commit", "", "require the full working branch commit from the preview")
	restore.RunE = func(cmd *cobra.Command, args []string) error {
		if err := restoreRepo(cmd, args[0], commit, apply, jsonOut); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	group.AddCommand(bind, push, restore, gitSyncCommand(open, &jsonOut))
	return group
}

func pushRepo(cmd *cobra.Command, approve string, preview, remove, jsonOut bool) error {
	if preview && approve != "" || remove && approve == "" {
		return errors.New("review first, then approve without --dry-run")
	}
	p, err := PrepareRepoPush(cmd.Context())
	if err != nil {
		return err
	}
	if approve != "" {
		if err = p.CheckApproval(p.Approval, approve, remove); err != nil {
			return err
		}
		if err = p.Apply(cmd.Context(), remove); err != nil {
			return err
		}
	}
	out := cmd.OutOrStdout()
	if jsonOut {
		if filepath.IsAbs(p.Remote) {
			p.Remote = "[local repository]"
		}
		return writeJSON(out, p)
	}
	if _, err = fmt.Fprintln(out, p.Summary()); err != nil {
		return err
	}
	if p.Empty() && p.Tips.Head != "" {
		return nil
	}
	if approve != "" {
		_, err = fmt.Fprintln(out, "Pushed to the working branch.")
		return err
	}
	action := "cairn repo push --approve " + p.Approval
	if len(p.Removed) > 0 {
		action += " --allow-delete"
	}
	_, err = fmt.Fprintln(out, "To publish, run", action)
	return err
}

func restoreRepo(cmd *cobra.Command, destination, expected string, apply, jsonOut bool) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	b, _, err := readRepo(prefs)
	if err != nil {
		return err
	}
	target, err := backup.NewDestination(prefs, destination)
	if err != nil {
		return err
	}
	files, commit, err := backup.Restore(cmd.Context(), b.Binding)
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("commit") && expected != commit {
		return errors.New("backup commit differs from the reviewed commit, preview again before restoring")
	}
	if apply {
		if err = target.Write(cmd.Context(), files); err != nil {
			return err
		}
	}
	if jsonOut {
		return writeJSON(cmd.OutOrStdout(), struct {
			backup.Inventory

			Commit string `json:"commit"`
		}{files, commit})
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Backup %s at %s\n%s", b.Branch, commit, files.Summary())
	if err == nil && !apply {
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "To restore this revision, repeat with --apply --commit", commit)
	}
	return err
}
