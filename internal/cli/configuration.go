package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const markdownFormat = "markdown"

// ChangeConfiguration reviews a portable guidance edit or a destination change.
// Passing nil content leaves the source document unchanged. No native files are written.
func (w Workspace) ChangeConfiguration(
	ctx context.Context,
	item models.Artifact,
	tools []string,
	content []byte,
) (Review, error) {
	if item.Kind == models.Note || item.Scope.Project != w.Project {
		return Review{}, errors.New("select configuration in its original scope")
	}
	for i, tool := range tools {
		if !slices.Contains(config.Providers(), tool) || slices.Contains(tools[:i], tool) {
			return Review{}, errors.New("choose distinct supported destinations")
		}
	}
	plan := filesystem.NewPlan(w.Root)
	manifest, raw, err := dotfiles.Load(plan)
	if err != nil {
		return Review{}, err
	}
	index := slices.IndexFunc(manifest.Entries, func(e models.Entry) bool { return e.ID == item.ID })
	if index < 0 || !reflect.DeepEqual(item.Entry, manifest.Entries[index]) {
		return Review{}, errors.New("reopen the changed library")
	}
	check := func() error {
		all, readErr := w.Inventory(context.WithoutCancel(ctx))
		if readErr != nil ||
			!slices.ContainsFunc(all, func(current models.Artifact) bool { return reflect.DeepEqual(current, item) }) {
			return errors.New("portable source changed, review again")
		}
		return nil
	}
	if err = check(); err != nil {
		return Review{}, err
	}
	entry := &manifest.Entries[index]
	if content != nil {
		if err = stageGuidance(plan, item, content); err != nil {
			return Review{}, err
		}
	}
	setDestinations(entry, tools)
	if err = manifest.Validate(); err != nil {
		return Review{}, err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Review{}, err
	}
	if err = plan.Add(models.File{Path: "cairn.json", Data: append(data, '\n')}, raw); err != nil {
		return Review{}, err
	}
	return Review{plan: plan, Destination: w.Root, check: check}, nil
}

func stageGuidance(plan *filesystem.Plan, item models.Artifact, data []byte) error {
	file := models.File{Path: item.Path, Data: data}
	if item.Kind != models.Guidance || len(item.Files) != 1 || item.Source.Format != markdownFormat ||
		!utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || len(bytes.TrimSpace(data)) == 0 ||
		service.Sensitive(file) || service.Sensitive(item.Files[0]) {
		return errors.New("only plain guidance without sensitive content can be edited here")
	}
	if bytes.Equal(data, item.Files[0].Data) {
		return errors.New("guidance unchanged")
	}
	return plan.Add(file, item.Files[0].Data)
}

func setDestinations(entry *models.Entry, tools []string) {
	if len(tools) == 0 {
		delete(entry.Extensions, managedKey)
	} else {
		if entry.Extensions == nil {
			entry.Extensions = map[string]string{}
		}
		entry.Extensions[managedKey] = strings.Join(tools, ",")
	}
	entry.Revision++
	entry.Updated = time.Now().UTC()
}
