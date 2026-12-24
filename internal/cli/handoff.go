package cli

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	handoff      = "handoff"
	wrapUp       = "wrap-up"
	clearHandoff = "clear-handoff"
	sessionStart = "session-start"
)

type handoffResult struct {
	Project  string `json:"project"`
	Status   string `json:"status"`
	Revision int64  `json:"revision"`
	Text     string `json:"text,omitempty"`
}

func (w Workspace) projectHandoff(
	ctx context.Context,
	prefs config.Settings,
	store service.HandoffStore,
	action string,
	args []string,
	out io.Writer,
) error {
	grant, err := w.grant(prefs)
	if err != nil {
		return err
	}
	key := string(grant.access)
	if action == handoff {
		h, err := store.Handoff(ctx, key)
		if err != nil {
			return err
		}
		status := "available"
		if h.Text == "" {
			status = "empty"
		}
		return writeJSON(out, handoffResult{w.Project, status, h.Revision, h.Text})
	}
	expected, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || expected < 0 {
		return errors.New("use the revision from cairn agent handoff")
	}
	var summary *string
	status := "cleared"
	if action == wrapUp {
		summary = &args[1]
		status = statusSaved
	}
	h, err := service.ReplaceHandoff(ctx, store, key, expected, summary)
	if err != nil {
		return err
	}
	if expected == h.Revision {
		status = "unchanged"
	}
	return writeJSON(out, handoffResult{w.Project, status, h.Revision, ""})
}
