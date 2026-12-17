package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/craigh33/cairn/internal/config"
	native "github.com/craigh33/cairn/internal/models/antigravity"
	"github.com/craigh33/cairn/pkg/service"
)

// Antigravity may start its hook outside the checkout. Resolve the local binding
// first. Never select a repository from paths supplied by a hook.
func antigravityHook(
	ctx context.Context,
	action string,
	input io.Reader,
	out, diagnostics io.Writer,
	open OpenStore,
) error {
	prefs, err := config.ReadSettings("")
	if err != nil || open == nil || prefs.Machine.Repository == "" || prefs.Machine.Project == "" {
		return writeJSON(out, struct{}{})
	}
	w, err := (Workspace{Root: prefs.Config.Root, Repo: prefs.Machine.Repository, Project: prefs.Machine.Project}).AdoptionScope()
	if err != nil || !w.activeCheckout(prefs, action) {
		return writeJSON(out, struct{}{})
	}
	var event native.Event
	if !readHook(input, &event) || !w.acceptsEvent(event) {
		return writeJSON(out, struct{}{})
	}
	if action == sessionStart && event.Name == "SessionStart" {
		return w.startSession(ctx, prefs, antigravityTool, open, out, diagnostics)
	}
	if action == capture && event.Name == "PreInvocation" && event.Invocation != nil && *event.Invocation == 0 {
		if text := service.SuggestedPreference(event.Prompt); text != "" {
			if _, err = w.saveSuggestion(ctx, prefs, antigravityTool, text, open); err != nil {
				return err
			}
		}
	}
	return writeJSON(out, struct{}{})
}

func (w Workspace) activeCheckout(prefs config.Settings, action string) bool {
	marker, err := os.Lstat(filepath.Join(w.Repo, ".git"))
	return err == nil && (marker.IsDir() || marker.Mode().IsRegular()) && w.checkGrant(prefs) == nil &&
		w.hasStartup(prefs, antigravityTool, action == capture)
}

func (w Workspace) acceptsEvent(event native.Event) bool {
	return event.Conversation != "" && event.Root == event.Conversation && len(event.Workspaces) == 1 &&
		sameDirectory(w.Repo, event.Workspaces[0]) && sameDirectory(w.Repo, event.CWD)
}

func sameDirectory(repo, dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	root, err := os.Stat(repo)
	if err != nil {
		return false
	}
	other, err := os.Stat(dir)
	return err == nil && os.SameFile(root, other)
}
