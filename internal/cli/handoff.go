package cli

import (
	"bytes"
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

// ReadLegacyHandoff reads a path-based summary for local review in an approved checkout.
func (p ProjectSetup) ReadLegacyHandoff(ctx context.Context, open OpenStore) (string, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return "", err
	}
	if !p.Access || p.Project != w.Project || open == nil {
		return "", errors.New("review access for this project first")
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return "", err
	}
	defer db.DB.Close()
	older, err := db.Handoff(ctx, w.accessFile())
	if err != nil {
		return "", err
	}
	current, err := InspectProject(ctx)
	if err != nil || !current.Access || !bytes.Equal(current.grant.access, p.grant.access) {
		return "", errors.New("project or access changed, review again")
	}
	return reviewText(older.Text), nil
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
