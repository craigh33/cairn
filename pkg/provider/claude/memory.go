package claude

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// Topics inspects one explicitly selected memory directory and logical project.
// Index diagnostics are separate so even an empty directory can report missing topics.
func (p Provider) Topics(ctx context.Context, project string) ([]models.Artifact, []string, error) {
	if !models.ValidName(project) {
		return nil, nil, errors.New("memory directory requires a logical project")
	}
	info, err := os.Lstat(p.root)
	if err != nil || !info.IsDir() {
		return nil, nil, errors.New("select an explicit memory directory")
	}
	plan := filesystem.NewPlan(p.root)
	index, exists, err := plan.Read("MEMORY.md")
	if err != nil {
		return nil, nil, err
	}
	refs := mapper.ParseIndex(index)
	var warnings []string
	if !exists {
		warnings = append(warnings, "No MEMORY.md index.")
	}
	if refs.Prose {
		warnings = append(warnings, "Review standalone index text separately.")
	}
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return nil, nil, errors.New("cannot list memory topics")
	}
	var items []models.Artifact
	for _, d := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		name := d.Name()
		if d.IsDir() || name == "MEMORY.md" || !strings.HasSuffix(name, ".md") {
			continue
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil, nil, errors.New("refusing linked memory topic")
		}
		data, ok, err := plan.Read(name)
		if err != nil || !ok {
			return nil, nil, errors.New("unreadable topic")
		}
		items = append(items, mapper.Topic(name, models.Scope{Project: project}, data, refs.Links[name]))
		delete(refs.Links, name)
	}
	if len(refs.Links) > 0 {
		warnings = append(warnings, "Missing topics referenced by MEMORY.md.")
	}
	return items, warnings, nil
}
