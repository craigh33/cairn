// Package scheduler persists one user's opt-in refresh and retry schedule.
package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
)

const (
	filename   = "schedule.json"
	maximum    = 24 * time.Hour
	retryLimit = 5
	enable     = "enable"
	disable    = "disable"
	run        = "run"
	tick       = "tick"
)

// Status contains only timestamps, counters and fixed status labels.
type Status struct {
	Enabled     bool          `json:"enabled"`
	NeedsRepair bool          `json:"needs_repair,omitempty"`
	Paused      bool          `json:"paused"`
	Every       time.Duration `json:"interval_ns"`
	Next        time.Time     `json:"next"`
	Last        time.Time     `json:"last"`
	LastSuccess time.Time     `json:"last_success"`
	Outcome     string        `json:"outcome,omitempty"`
	Failures    int           `json:"failures"`
	Result      Result        `json:"result"`
}

// Result is a redacted refresh summary. Coalesced runs are already in progress elsewhere.
type Result struct {
	Coalesced   bool `json:"coalesced,omitempty"`
	Changes     int  `json:"changes"`
	Skipped     int  `json:"skipped"`
	Pending     int  `json:"pending_review"`
	Published   int  `json:"published"`
	Unavailable int  `json:"unavailable"`
	HookReview  int  `json:"hooks_to_review,omitempty"`
}

// Summary describes the next wake-up and separates the last run from its last success.
func (s Status) Summary() string {
	if s.Result.Coalesced {
		return s.Outcome
	}
	state := "Off"
	if s.Enabled {
		state = "Every " + s.Every.String()
		if s.Paused {
			state += " (paused)"
		}
	}
	out := "Background sync · " + state
	if s.NeedsRepair {
		out += "\nLaunchAgent stopped. Check the login session and run cairn schedule enable --every " + s.Every.String()
	}
	if !s.Last.IsZero() {
		out += "\nLast run · " + s.Last.Local().Format(time.RFC3339) + " · " + s.Outcome
		out += fmt.Sprintf("\n%d changed · %d copied · %d skipped · %d to review · %d unavailable",
			s.Result.Changes, s.Result.Published, s.Result.Skipped, s.Result.Pending, s.Result.Unavailable)
		if s.Result.HookReview > 0 {
			out += fmt.Sprintf("\nReview startup hooks in Agents · %d missing or changed", s.Result.HookReview)
		}
	}
	if !s.LastSuccess.IsZero() {
		out += "\nLast success · " + s.LastSuccess.Local().Format(time.RFC3339)
	}
	if !s.Next.IsZero() {
		out += "\nNext attempt · " + s.Next.Local().Format(time.RFC3339)
	}
	return out
}

type state struct {
	Status

	Storage string `json:"storage"`
}

// Plan binds a change to the exact machine settings reviewed.
type Plan struct {
	dir, action string
	before      []byte
	next        state
}

// Summary previews the action without registering a timer or opening the database.
func (p *Plan) Summary() string {
	if p.action == run {
		if p.next.Enabled && !p.next.Paused {
			return "Refresh now using current approvals. The next attempt is timed from this run."
		}
		return "Refresh once using current approvals. Background sync stays paused or off."
	}
	return p.next.Summary()
}

// Status returns the reviewed local state.
func (p *Plan) Status() Status { return p.next.Status }

// Prepare validates an action without modifying files or registering a task.
func Prepare(dir, storage, action string, every time.Duration, now time.Time) (Plan, error) {
	p := Plan{dir: dir, action: action}
	raw, found, err := filesystem.NewPlan(dir).Read(filename)
	if err != nil {
		return Plan{}, err
	}
	p.before = raw
	if found && (json.Unmarshal(raw, &p.next) != nil || !p.next.valid()) {
		return Plan{}, errors.New("invalid private schedule, review schedule.json")
	}
	s := &p.next
	if s.Storage != storage {
		if s.Enabled && action != enable && action != disable {
			return Plan{}, errors.New("scheduled storage changed, review the schedule before enabling again")
		}
		*s = state{Storage: storage}
	}
	switch action {
	case enable:
		if !validInterval(every) {
			return Plan{}, errors.New("choose a whole number of minutes between 1m and 24h")
		}
		s.Enabled, s.Paused, s.Every, s.Next, s.Failures = true, false, every, now.Add(every), 0
		s.NeedsRepair = false
	case "pause", "resume":
		if !s.Enabled {
			return Plan{}, errors.New("enable background sync first")
		}
		s.Paused = action == "pause"
		s.Next = time.Time{}
		if !s.Paused {
			s.Next = now.Add(s.Every)
		}
	case disable:
		s.Enabled, s.Paused, s.Next, s.Failures = false, false, time.Time{}, 0
		s.NeedsRepair = false
	case run, tick, "status":
	default:
		return Plan{}, errors.New("unknown schedule action")
	}
	return p, nil
}

func validInterval(d time.Duration) bool {
	return d >= time.Minute && d <= maximum && d%time.Minute == 0
}

func (s *state) valid() bool {
	return (!s.Enabled || (s.Storage != "" && validInterval(s.Every))) && s.Failures >= 0
}

// Apply updates Status with the outcome. Scheduled ticks reload the current
// approvals through refresh. Pausing or disabling invalidates a pending retry.
func (p *Plan) Apply(
	ctx context.Context,
	register func(context.Context, bool) error,
	refresh func(context.Context) (Result, error),
	now func() time.Time,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, _, err := filesystem.NewPlan(p.dir).Read(filename)
	if err != nil || !bytes.Equal(raw, p.before) {
		return errors.New("schedule changed, review again")
	}
	switch p.action {
	case "status":
		return nil
	case tick:
		if !p.next.Enabled || p.next.Paused || now().Before(p.next.Next) {
			return nil
		}
		fallthrough
	case run:
		result, runErr := refresh(ctx)
		if result.Coalesced {
			p.next.Result = result
			p.next.Outcome = "Refresh already running"
			return runErr
		}
		p.next.record(result, runErr, now())
		if err = p.save(ctx, nil); err != nil {
			return err
		}
		if runErr != nil {
			return errors.New("refresh failed, run cairn sync to review the problem")
		}
		return nil
	}
	return p.save(ctx, register)
}

func (s *state) record(r Result, err error, now time.Time) {
	s.Last, s.Result = now, r
	delay := s.Every
	if err != nil || r.Unavailable > 0 {
		s.Failures = min(s.Failures+1, retryLimit)
		delay = min(delay, time.Minute<<(s.Failures-1))
		s.Outcome = "Needs retry"
	} else {
		s.LastSuccess, s.Failures, s.Outcome = now, 0, "Complete"
		if r.Pending > 0 {
			s.Outcome = "Needs review"
		}
	}
	if s.Enabled && !s.Paused {
		s.Next = now.Add(delay)
	}
}

func (p *Plan) save(ctx context.Context, register func(context.Context, bool) error) error {
	lock, err := filesystem.Lock(ctx, p.dir, "schedule.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	var activation error
	if p.action == enable {
		raw, _, readErr := filesystem.NewPlan(p.dir).Read(filename)
		if readErr != nil || !bytes.Equal(raw, p.before) {
			return errors.New("schedule changed, review again")
		}
		activation = register(ctx, true)
		if errors.Is(activation, errAgentInactive) {
			p.next.Enabled, p.next.NeedsRepair, p.next.Next = false, true, time.Time{}
			activation = fmt.Errorf(
				"%w, check the login session and retry cairn schedule enable --every %s",
				activation,
				p.next.Every,
			)
		} else if activation != nil {
			return activation
		}
	}
	data, err := json.Marshal(p.next)
	if err != nil {
		return errors.New("cannot encode schedule")
	}
	if err = filesystem.ReplacePrivate(p.dir, filename, data, p.before); err != nil {
		return errors.Join(activation, err)
	}
	if p.action == disable {
		return register(ctx, false)
	}
	return activation
}
