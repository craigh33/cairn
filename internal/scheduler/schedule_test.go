package scheduler_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/scheduler"
)

func TestSchedule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	const interval = 10 * time.Minute
	var registrations []bool
	timer := func(ctx context.Context, on bool) error { registrations = append(registrations, on); return ctx.Err() }
	calls := 0
	run := func(ctx context.Context) (scheduler.Result, error) {
		calls++
		return scheduler.Result{Changes: 1}, ctx.Err()
	}
	change := func(action string) scheduler.Status {
		t.Helper()
		plan, err := scheduler.Prepare(dir, "storage", action, interval, now)
		if err != nil {
			t.Fatal(err)
		}
		if err = plan.Apply(t.Context(), timer, run, func() time.Time { return now }); err != nil {
			t.Fatal(err)
		}
		read, err := scheduler.Prepare(dir, "storage", "status", 0, now)
		if err != nil {
			t.Fatal(err)
		}
		return read.Status()
	}
	if s := change("enable"); !s.Enabled || !s.Next.Equal(now.Add(interval)) {
		t.Fatal(s)
	}
	change("tick")
	if calls != 0 {
		t.Fatal("early refresh")
	}
	now = now.Add(interval)
	if s := change("tick"); calls != 1 || !s.LastSuccess.Equal(now) {
		t.Fatal(s)
	}
	change("pause")
	now = now.Add(time.Hour)
	if s := change("tick"); calls != 1 || !s.Paused || !s.Next.IsZero() {
		t.Fatal(s)
	}
	if s := change("run"); calls != 2 || !s.Paused {
		t.Fatal(s)
	}
	change("resume")
	now = now.Add(interval)
	change("tick")
	change("disable")
	now = now.Add(time.Hour)
	if s := change("tick"); s.Enabled || calls != 3 || !slices.Equal(registrations, []bool{true, false}) {
		t.Fatal("timer state did not survive restart", s, calls, registrations)
	}
}

func TestScheduleInterval(t *testing.T) {
	t.Parallel()
	for _, every := range []time.Duration{0, 90 * time.Second, 25 * time.Hour} {
		if _, err := scheduler.Prepare(t.TempDir(), "storage", "enable", every, time.Now()); err == nil {
			t.Fatal("accepted invalid interval", every)
		}
	}
}

func TestScheduleStorage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	timer := func(context.Context, bool) error { return nil }
	const every = 10 * time.Minute
	p, err := scheduler.Prepare(dir, "first", "enable", every, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), timer, nil, clock); err != nil {
		t.Fatal(err)
	}
	now = now.Add(every)
	refresh := func(context.Context) (scheduler.Result, error) {
		return scheduler.Result{Pending: 1}, nil
	}
	p, err = scheduler.Prepare(dir, "first", "tick", every, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), nil, refresh, clock); err != nil {
		t.Fatal(err)
	}
	first := p.Status()
	if first.Outcome != "Needs review" || !first.LastSuccess.Equal(now) || !first.Next.Equal(now.Add(every)) {
		t.Fatal(first)
	}
	if _, err = scheduler.Prepare(dir, "second", "run", 0, now); err == nil {
		t.Fatal("accepted a manual run on a different library")
	}
	p, err = scheduler.Prepare(dir, "first", "status", 0, now)
	if err != nil || p.Status() != first {
		t.Fatal("changed the original schedule", err)
	}
	p, err = scheduler.Prepare(dir, "second", "enable", every, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), timer, nil, clock); err != nil {
		t.Fatal(err)
	}
	p, err = scheduler.Prepare(dir, "second", "status", 0, now)
	want := scheduler.Status{Enabled: true, Every: every, Next: now.Add(every)}
	if err != nil || p.Status() != want {
		t.Fatal("shared run history across libraries", p.Status(), err)
	}
}

func TestScheduleLock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, err := scheduler.Prepare(dir, "first", "enable", 10*time.Minute, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	lock, err := filesystem.TryLock(dir, "schedule.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	registered := false
	timer := func(context.Context, bool) error {
		registered = true
		if second, issue := filesystem.TryLock(dir, "schedule.lock"); !errors.Is(issue, filesystem.ErrLocked) {
			if second != nil {
				_ = second.Close()
			}
			t.Fatal("timer change outside the schedule lock", issue)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err = p.Apply(ctx, timer, nil, time.Now); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("status publication did not wait for the reservation", err)
	}
	if registered {
		t.Fatal("changed the timer before acquiring the lock")
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), timer, nil, time.Now); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleOff(t *testing.T) {
	t.Parallel()
	p, err := scheduler.Prepare(t.TempDir(), "storage", "tick", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Apply(t.Context(), nil, nil, time.Now); err != nil {
		t.Fatal(err)
	}
}

func TestScheduleRetry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Now().UTC()
	clock := func() time.Time { return now }
	task := func(context.Context, bool) error { return nil }
	prepare := func(action string) *scheduler.Plan {
		t.Helper()
		p, err := scheduler.Prepare(dir, "storage", action, time.Hour, now)
		if err != nil {
			t.Fatal(err)
		}
		return &p
	}
	if err := prepare("enable").Apply(t.Context(), task, nil, clock); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	fail := func(context.Context) (scheduler.Result, error) {
		return scheduler.Result{}, errors.New("SYNTHETIC_PRIVATE")
	}
	for _, mins := range []int{1, 2, 4, 8, 16, 16} {
		if err := prepare(
			"tick",
		).Apply(t.Context(), task, fail, clock); err == nil ||
			strings.Contains(err.Error(), "SYNTHETIC_PRIVATE") {
			t.Fatal("missing or unsafe retry status")
		}
		s := prepare("status").Status()
		data, err := json.Marshal(s)
		if err != nil || strings.Contains(string(data), "SYNTHETIC_PRIVATE") ||
			s.Next.Sub(now) != time.Duration(mins)*time.Minute {
			t.Fatal("bad retry", s, err)
		}
		now = s.Next
	}
	running := func(context.Context) (scheduler.Result, error) { return scheduler.Result{Coalesced: true}, nil }
	if err := prepare("tick").Apply(t.Context(), task, running, clock); err != nil {
		t.Fatal(err)
	}
	stale := prepare("tick")
	if err := prepare("pause").Apply(t.Context(), task, nil, clock); err != nil {
		t.Fatal(err)
	}
	if err := stale.Apply(t.Context(), task, nil, clock); err == nil {
		t.Fatal("stale retry ignored pause")
	}
	if _, err := scheduler.Prepare(dir, "new-store", "tick", 0, now); err == nil {
		t.Fatal("approval transferred")
	}
}
