package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

// SourceReview describes one portable subscription before contacting its host.
type SourceReview struct {
	Key        string                 `json:"key"`
	Host       string                 `json:"host"`
	Repository string                 `json:"repository"`
	Ref        string                 `json:"ref,omitempty"`
	Path       string                 `json:"path,omitempty"`
	Selection  models.ModuleSelection `json:"selection"`
	Local      bool                   `json:"local"`
	Code       string                 `json:"fetch_code"`
}

// InspectSource reads a saved declaration without opening a database or fetching a catalogue.
func InspectSource(ctx context.Context, key string) (SourceReview, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return SourceReview{}, err
	}
	l, err := loadModules(ctx, prefs, nil)
	if err != nil {
		return SourceReview{}, err
	}
	return l.sourceReview(key)
}

func (l *moduleLibrary) sourceReview(key string) (SourceReview, error) {
	s := l.find(key)
	if s == nil || !s.Choice.Enabled {
		return SourceReview{}, errors.New("choose an enabled subscription from cairn module list")
	}
	r := SourceReview{
		Key: key, Repository: s.Plugin.Repo, Ref: s.Plugin.Ref, Path: s.Plugin.Path, Selection: s.Choice,
		Code: digestJSON([]any{l.storage, l.baseline, key})[:16],
	}
	switch {
	case strings.HasPrefix(r.Repository, "local:"):
		r.Host, r.Local = "Local folder", true
	case strings.HasPrefix(r.Repository, "git@"):
		r.Host, _, _ = strings.Cut(strings.TrimPrefix(r.Repository, "git@"), ":")
	case strings.Contains(r.Repository, "://"):
		u, err := url.Parse(r.Repository)
		if err != nil {
			return SourceReview{}, errors.New("invalid saved repository")
		}
		r.Host = u.Host
	default:
		r.Host = "github.com"
	}
	return r, nil
}

// Summary shows the saved restrictions and intended recipients before a fetch.
func (r SourceReview) Summary() string {
	return fmt.Sprintf(
		"%s\nHost  %s\nRepository  %s\nRef  %s\nPath  %s\nProject  %s\nEntries  %s\nIntended agents  %s\nSkills  %s\nAgent access requires local approval.",
		r.Key,
		r.Host,
		r.Repository,
		cmp.Or(r.Ref, "default"),
		cmp.Or(r.Path, "root"),
		cmp.Or(r.Selection.Project, "all"),
		cmp.Or(strings.Join(r.Selection.Entries, ", "), "all"),
		cmp.Or(strings.Join(r.Selection.Providers, ", "), "private"),
		map[bool]string{true: "on", false: "off"}[r.Selection.Skills],
	)
}

// Options authorises reading the reviewed source. Connecting it still requires a revision review.
func (r SourceReview) Options(folder string) SourceOptions {
	alias, id, _ := strings.Cut(r.Key, "/")
	return SourceOptions{Alias: alias, Modules: []string{id}, Repo: folder, review: r.Code}
}

func (p *SourcePlan) reviewedRepository(l *moduleLibrary) (models.Plugin, error) {
	o := &p.options
	if len(o.Modules) != 1 {
		return models.Plugin{}, errors.New("review one saved module at a time")
	}
	r, err := l.sourceReview(p.Alias + "/" + o.Modules[0])
	if err != nil || o.review != r.Code {
		return models.Plugin{}, errors.New("saved source changed, review it again before fetching")
	}
	if r.Local {
		if !filepath.IsAbs(o.Repo) {
			return models.Plugin{}, errors.New("choose an absolute local source folder with --folder")
		}
		p.folder = filepath.Clean(o.Repo)
	} else if o.Repo != "" {
		return models.Plugin{}, errors.New("only local sources accept --folder")
	}
	o.Providers, o.Skills = r.Selection.Providers, r.Selection.Skills
	o.Entries, o.Project, o.Selections = nil, "", nil
	p.Saved = map[string]models.ModuleSelection{r.Selection.ID: r.Selection}
	return models.Plugin{ID: p.Alias, Repo: r.Repository, Ref: r.Ref, Path: r.Path}, nil
}

func sourceReviewCommand(open OpenStore) *cobra.Command {
	var fetch, folder, approval string
	var jsonOut, reviewUpdates bool
	cmd := &cobra.Command{
		Use: "review ALIAS/MODULE", Short: "Inspect a saved source before fetching and approving it here",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := InspectSource(cmd.Context(), args[0])
			if err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			if fetch != "" {
				if fetch != r.Code {
					return exitError(
						report(cmd.ErrOrStderr(), errors.New("saved source changed, review it again before fetching")),
					)
				}
				opts := r.Options(folder)
				opts.ReviewRevisions = reviewUpdates
				return opts.run(cmd, open, approval, jsonOut)
			}
			if approval != "" || folder != "" {
				return exitError(
					report(cmd.ErrOrStderr(), errors.New("review the saved source first, then supply --fetch CODE")),
				)
			}
			if jsonOut {
				return writeJSON(cmd.OutOrStdout(), r)
			}
			cmd.Println(r.Summary())
			next := "cairn source review " + r.Key + " --fetch " + r.Code
			if reviewUpdates {
				next += " --review-revisions"
			}
			if r.Local {
				next += " --folder PATH"
			}
			cmd.Println("To review the revision, run", next)
			return nil
		},
	}
	cmd.Flags().StringVar(&fetch, "fetch", "", "permit fetching this exact saved declaration")
	cmd.Flags().StringVar(&folder, "folder", "", "absolute path for a saved local source")
	cmd.Flags().StringVar(&approval, "approve", "", "approve the reviewed revision and selection")
	cmd.Flags().BoolVar(&reviewUpdates, reviewRevisions, false, "review each future memory revision on this machine")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "print a redacted review")
	return cmd
}
