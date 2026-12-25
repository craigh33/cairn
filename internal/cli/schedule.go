package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/scheduler"
)

const scheduleTick = "tick"

// SchedulePlan is the reviewed per-user background refresh change.
type SchedulePlan struct {
	plan    scheduler.Plan
	storage string
}

// Summary describes the schedule, including the next attempt if enabled.
func (p SchedulePlan) Summary() string { return p.plan.Summary() }

// PrepareSchedule checks the current storage identity without opening the store.
func PrepareSchedule(action string, every time.Duration) (SchedulePlan, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return SchedulePlan{}, err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return SchedulePlan{}, err
	}
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return SchedulePlan{}, err
	}
	plan, err := scheduler.Prepare(prefs.PrivateDir, storage, action, every, time.Now().UTC())
	return SchedulePlan{plan: plan, storage: storage}, err
}

// ScheduleStatus reads only the local schedule. No task or database is opened.
func ScheduleStatus() (scheduler.Status, error) {
	p, err := PrepareSchedule(cmdStatus, 0)
	return p.plan.Status(), err
}

// Apply reuses normal refresh and local approvals for both scheduled and manual runs.
func (p SchedulePlan) Apply(ctx context.Context, open OpenStore) (scheduler.Status, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return scheduler.Status{}, err
	}
	key, err := prefs.GrantStorageID()
	if err != nil || key != p.storage {
		return scheduler.Status{}, errors.New("storage changed, review schedule again")
	}
	err = p.plan.Apply(ctx, scheduler.Register, func(ctx context.Context) (scheduler.Result, error) {
		r, e := SyncMemories(ctx, prefs, open)
		unavailable := r.ModuleErrors
		if r.VaultUnavailable {
			unavailable++
		}
		if r.GitUnavailable {
			unavailable++
		}
		pending := len(r.Conflicts) - r.VaultConflicts + r.VaultPending + r.VaultMissing
		return scheduler.Result{
			Coalesced:   r.Coalesced,
			Changes:     r.New + r.Updated + r.Retired + r.GitIncoming,
			Skipped:     r.Skipped + r.Withheld,
			Published:   r.Published + r.GitOutgoing,
			Pending:     pending + r.ModuleReview + r.HookReview + r.GitPending,
			HookReview:  r.HookReview,
			Unavailable: unavailable,
		}, e
	}, func() time.Time { return time.Now().UTC() })
	return p.plan.Status(), err
}

func scheduleCommand(open OpenStore) *cobra.Command {
	var preview, jsonOut bool
	const (
		defaultInterval = 15 * time.Minute
		pauseSchedule   = "pause"
		resumeSchedule  = "resume"
	)
	every := defaultInterval
	group := &cobra.Command{Use: "schedule", Short: "Manage optional background refreshes on this machine"}
	group.PersistentFlags().BoolVar(&preview, "dry-run", false, "preview only")
	group.PersistentFlags().BoolVar(&jsonOut, "json", false, "print local schedule status as JSON")
	for _, action := range []string{cmdStatus, "enable", pauseSchedule, resumeSchedule, "run", "disable", scheduleTick} {
		sub := &cobra.Command{Use: action, Args: cobra.NoArgs, Hidden: action == scheduleTick}
		if action == "enable" {
			sub.Flags().DurationVar(&every, "every", defaultInterval, "interval in whole minutes (1m to 24h)")
		}
		sub.RunE = func(cmd *cobra.Command, _ []string) error {
			if err := scheduleAction(cmd, open, action, every, preview, jsonOut); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func scheduleAction(
	cmd *cobra.Command,
	open OpenStore,
	action string,
	every time.Duration,
	preview, jsonOut bool,
) error {
	p, err := PrepareSchedule(action, every)
	if err != nil {
		return err
	}
	state := p.plan.Status()
	if !preview && action != cmdStatus {
		state, err = p.Apply(cmd.Context(), open)
		if err != nil || action == scheduleTick {
			return err
		}
	}
	switch {
	case jsonOut:
		return writeJSON(cmd.OutOrStdout(), state)
	case preview:
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "Preview only\n"+p.Summary())
	default:
		_, err = fmt.Fprintln(cmd.OutOrStdout(), state.Summary())
	}
	return err
}
