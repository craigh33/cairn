package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// InspectSources reads direct declarations from the selected checkout, without contacting any host.
func InspectSources(ctx context.Context, directory string) ([]SourceReview, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return nil, err
	}
	l, err := loadModules(ctx, prefs, nil)
	if err != nil {
		return nil, err
	}
	return l.pinnedSources(prefs, directory)
}

func (l *moduleLibrary) pinnedSources(prefs config.Settings, directory string) ([]SourceReview, error) {
	root, err := filepath.Abs(directory)
	if err != nil || directory == "" || checkNotePath(root) != nil {
		return nil, errors.New("select a checkout or config directory without links")
	}
	nested := filepath.Join(root, ".cairn")
	if _, err = os.Lstat(filepath.Join(nested, moduleManifest)); !os.IsNotExist(err) {
		if _, direct := os.Lstat(
			filepath.Join(root, moduleManifest),
		); !os.IsNotExist(direct) ||
			checkNotePath(nested) != nil {
			return nil, errors.New("select one unambiguous configuration directory without links")
		}
		root = nested
	}
	id, err := filesystem.DirectoryID(root)
	if err != nil {
		return nil, err
	}
	m, raw, err := dotfiles.Load(filesystem.NewPlan(root))
	if err != nil {
		return nil, err
	}
	if len(m.Plugins) == 0 {
		return nil, errors.New("no source declarations in this configuration")
	}
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return nil, err
	}
	baseline := digestJSON([]any{root, id, raw, prefs.Config.Root, storage, l.storage, l.baseline})
	var reviews []SourceReview
	for _, plugin := range m.Plugins {
		for _, choice := range plugin.Modules {
			s := subscription{Plugin: plugin, Choice: choice}
			r, reviewErr := reviewSelection(&s, digestJSON([]string{baseline, s.key()})[:16])
			if reviewErr != nil {
				return nil, reviewErr
			}
			r.from = directory
			r.Blocked = l.blockedPin(plugin, choice)
			if r.Blocked != "" {
				r.Code = ""
			}
			reviews = append(reviews, r)
		}
	}
	return reviews, nil
}

func (l *moduleLibrary) blockedPin(plugin models.Plugin, choice models.ModuleSelection) string {
	switch {
	case !choice.Enabled:
		return "Disabled in the checkout"
	case !isPin(plugin.Ref):
		return "A full commit is required"
	}
	for _, old := range l.manifest.Plugins {
		if !strings.EqualFold(old.ID, plugin.ID) {
			continue
		}
		if old.ID != plugin.ID || old.Repo != plugin.Repo || old.Ref != plugin.Ref || old.Path != plugin.Path {
			return "Alias already used by a different source or version"
		}
		if slices.ContainsFunc(
			old.Modules,
			func(m models.ModuleSelection) bool { return strings.EqualFold(m.ID, choice.ID) },
		) {
			return "Already configured here. Keep local choices."
		}
	}
	return ""
}

func (l *moduleLibrary) fromCheckout(prefs config.Settings, directory, key string) (SourceReview, error) {
	reviews, err := l.pinnedSources(prefs, directory)
	if err != nil {
		return SourceReview{}, err
	}
	for _, review := range reviews {
		if review.Key == key {
			return review, nil
		}
	}
	return SourceReview{}, errors.New("pinned source is no longer available")
}

func showSourceReviews(cmd *cobra.Command, reviews []SourceReview, asJSON bool) error {
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), reviews)
	}
	cmd.Println("Review sources · No hosts contacted")
	for _, r := range reviews {
		cmd.Println()
		cmd.Println(r.Summary())
		if r.Code != "" {
			next := fmt.Sprintf("cairn source review %s --from DIRECTORY --fetch %s", r.Key, r.Code)
			if r.Local {
				next += " --folder PATH"
			}
			cmd.Println(next)
		}
	}
	return nil
}
