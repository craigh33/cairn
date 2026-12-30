package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
)

const (
	gitEnable     = "enable"
	gitReview     = "review"
	gitRun        = "run"
	gitPause      = "pause"
	gitDisconnect = "disconnect"
)

func gitSyncCommand(open OpenStore, jsonOut *bool) *cobra.Command {
	group := &cobra.Command{Use: "sync", Short: "Exchange portable changes with an approved Git branch"}
	for _, action := range []string{gitEnable, gitReview, gitRun, cmdStatus, gitPause, gitDisconnect} {
		var destination backup.Binding
		var approval, diff string
		var local, remote []string
		sub := &cobra.Command{Use: action, Args: cobra.NoArgs}
		switch action {
		case gitEnable:
			sub.Use += " REMOTE"
			sub.Args = cobra.ExactArgs(1)
			sub.Flags().StringVar(&destination.Base, "base", "main", "base branch, never updated")
			sub.Flags().StringVar(&destination.Branch, "branch", "cairn", "sync branch")
			sub.Flags().StringVar(&destination.Folder, "path", ".cairn", "relative .cairn folder")
		case gitReview:
			sub.Short = "Review changes and resume a paused connection"
			sub.Flags().StringVar(&diff, "diff", "", "show one portable text diff without applying changes")
			sub.Flags().StringArrayVar(&local, "local", nil, "keep the local version of this conflict key")
			sub.Flags().StringArrayVar(&remote, "remote", nil, "keep the remote version of this conflict key")
		}
		if action == gitEnable || action == gitReview {
			sub.Flags().StringVar(&approval, "approve", "", "apply this exact review and enable future exchanges")
		}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			if action == gitEnable {
				destination.Remote = args[0]
			}
			var err error
			if action == gitEnable || action == gitReview {
				err = reviewGitSync(cmd, open, destination, local, remote, approval, diff, *jsonOut)
			} else {
				err = manageGitSync(cmd, open, *jsonOut)
			}
			if err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func reviewGitSync(
	cmd *cobra.Command,
	open OpenStore,
	b backup.Binding,
	local, remote []string,
	approval, diff string,
	jsonOut bool,
) error {
	if diff != "" && (jsonOut || approval != "" || len(local)+len(remote) > 0) {
		return errors.New("use --diff alone for a local text review")
	}
	choices := map[string]string{}
	for _, key := range local {
		choices[key] = "local"
	}
	for _, key := range remote {
		if choices[key] == "local" {
			return errors.New("choose one side of each Git sync conflict")
		}
		choices[key] = "remote"
	}
	p, err := PrepareGitSync(cmd.Context(), open, b, choices)
	if err != nil {
		return err
	}
	if diff != "" {
		text, issue := p.Diff(diff)
		if issue != nil {
			return issue
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), text)
		return err
	}
	if approval != "" {
		if approval != p.Code {
			return errors.New("git sync review changed, preview again")
		}
		if err = p.Apply(cmd.Context(), open); err != nil {
			return err
		}
	}
	out := cmd.OutOrStdout()
	if jsonOut {
		return writeJSON(out, p)
	}
	if _, err = fmt.Fprintln(out, p.Summary()); err != nil {
		return err
	}
	if approval == "" {
		_, err = fmt.Fprintln(out, "To enable, repeat this command with --approve", p.Code)
	} else {
		_, err = fmt.Fprintln(
			out,
			"Git sync enabled. Pause or disconnect with cairn repo sync pause or cairn repo sync disconnect.",
		)
	}
	return err
}

func manageGitSync(cmd *cobra.Command, open OpenStore, jsonOut bool) error {
	var prefs config.Settings
	var err error
	if cmd.Name() == gitRun {
		prefs, err = config.ReadSettings("")
	} else {
		prefs, err = config.LocalProfile()
	}
	if err != nil {
		return err
	}
	switch cmd.Name() {
	case gitPause:
		err = PauseGitSync(cmd.Context(), prefs)
	case gitDisconnect:
		err = DisconnectGitSync(cmd.Context(), prefs)
	case gitRun:
		_, err = RunGitSync(cmd.Context(), prefs, open)
	}
	if err != nil {
		return err
	}
	s, err := GitSyncStatus(prefs)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if jsonOut {
		return writeJSON(out, s)
	}
	msg := "Git sync disconnected"
	if s.Enabled {
		msg = "Git sync enabled · " + s.Binding.Branch + " · " + s.Binding.Folder
		if s.Paused {
			msg = "Git sync paused · cairn repo sync review to resume"
		}
		if s.Retry {
			msg += " · retry pending"
		}
		if len(s.Pending) > 0 {
			msg += " · cairn repo sync review · " + strings.Join(s.Pending, ", ")
		}
		if len(s.PathConflicts) > 0 {
			msg += " · path conflict · " + strings.Join(s.PathConflicts, ", ")
		}
	}
	_, err = fmt.Fprintln(out, msg)
	return err
}
