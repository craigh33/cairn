package cli

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

// checkoutScope only suggests an exact checkout match. A custom directory
// can be shared by unrelated projects, even if it contains a similar name.
func checkoutScope(prefs config.Settings, w Workspace) (string, string) {
	if !prefs.Portable.ImportsClaudeTopics() {
		return "", ""
	}
	relative := checkoutTopics(w.Repo)
	project := topicProject("", relative)
	if project == w.Project {
		return "", ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	configDir := cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"))
	w.Tool = claudeTool
	dir, err := w.TopicRoot()
	if err != nil || dir != filepath.Join(configDir, relative) {
		return "", ""
	}
	return project, dir
}

func syncedProject(ctx context.Context, prefs config.Settings, w Workspace, open OpenStore) string {
	project, dir := checkoutScope(prefs, w)
	if project == "" || open == nil {
		return ""
	}
	// An unavailable private store must not block switching skills alone.
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return ""
	}
	defer db.DB.Close()
	if hasSyncedTopic(ctx, prefs, db, models.Scope{Project: project}, dir) {
		return project
	}
	return ""
}

func hasSyncedTopic(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	scope models.Scope,
	dir string,
) bool {
	notes, err := db.List(ctx, scope)
	if err != nil {
		return false
	}
	for _, n := range activeMemories(ctx, prefs, notes) {
		if n.Source.Tool != claudeTool || n.Source.Format != "auto-memory" || !eligibleMemory(n, scope) {
			continue
		}
		history, err := db.SourceHistories(ctx, claudeTool, n.ID)
		if err != nil {
			return false
		}
		if slices.ContainsFunc(history, func(h repository.History) bool {
			return h.Root == dir && h.Agreement.Deleted == 0
		}) {
			return true
		}
	}
	return false
}
