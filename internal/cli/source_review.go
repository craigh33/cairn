package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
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
	Blocked    string                 `json:"blocked,omitempty"`
	from       string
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
	return reviewSelection(s, digestJSON([]any{l.storage, l.baseline, key})[:16])
}

func reviewSelection(s *subscription, code string) (SourceReview, error) {
	r := SourceReview{
		Key: s.key(), Repository: s.Plugin.Repo, Ref: s.Plugin.Ref, Path: s.Plugin.Path, Selection: s.Choice,
		Code: code,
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
	status := "Agent access requires local approval."
	if r.Blocked != "" {
		status = r.Blocked
	}
	return fmt.Sprintf(
		"%s\nHost  %s\nRepository  %s\nRef  %s\nPath  %s\nProject  %s\nEntries  %s\nIntended agents  %s\nSkills  %s\nDestination  Current library · %s\n%s",
		r.Key,
		r.Host,
		r.Repository,
		cmp.Or(r.Ref, "default"),
		cmp.Or(r.Path, "root"),
		cmp.Or(r.Selection.Project, "all"),
		cmp.Or(strings.Join(r.Selection.Entries, ", "), "all"),
		cmp.Or(strings.Join(r.Selection.Providers, ", "), "private"),
		map[bool]string{true: "on", false: "off"}[r.Selection.Skills],
		r.Key,
		status,
	)
}

// Options authorises reading the reviewed source. Connecting it still requires a revision review.
func (r SourceReview) Options(folder string) SourceOptions {
	alias, id, _ := strings.Cut(r.Key, "/")
	return SourceOptions{Alias: alias, Modules: []string{id}, Repo: folder, review: r.Code, from: r.from}
}

func (p *SourcePlan) reviewedRepository(prefs config.Settings, l *moduleLibrary) (models.Plugin, error) {
	o := &p.options
	if len(o.Modules) != 1 {
		return models.Plugin{}, errors.New("review one saved module at a time")
	}
	key := p.Alias + "/" + o.Modules[0]
	r, err := l.sourceReview(key)
	if o.from != "" {
		r, err = l.fromCheckout(prefs, o.from, key)
	}
	if err != nil || o.review == "" || o.review != r.Code || r.Blocked != "" {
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
	o.projectSet = false
	p.Saved = map[string]models.ModuleSelection{r.Selection.ID: r.Selection}
	return models.Plugin{ID: p.Alias, Repo: r.Repository, Ref: r.Ref, Path: r.Path}, nil
}

func sourceReviewCommand(open OpenStore) *cobra.Command {
	var fetch, folder, approval, from string
	var jsonOut, reviewUpdates bool
	cmd := &cobra.Command{
		Use: "review [ALIAS/MODULE]", Short: "Inspect saved sources or a checkout before contacting a host",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && (from == "" || fetch != "" || folder != "" || approval != "") {
				return exitError(
					report(
						cmd.ErrOrStderr(),
						errors.New("choose one alias/module or list sources with --from DIRECTORY"),
					),
				)
			}
			var r SourceReview
			var err error
			if from != "" {
				reviews, readErr := InspectSources(cmd.Context(), from)
				if readErr != nil {
					return exitError(report(cmd.ErrOrStderr(), readErr))
				}
				if len(args) == 0 {
					return showSourceReviews(cmd, reviews, jsonOut)
				}
				index := slices.IndexFunc(reviews, func(item SourceReview) bool { return item.Key == args[0] })
				if index < 0 || reviews[index].Blocked != "" {
					return exitError(report(cmd.ErrOrStderr(), errors.New("choose an available pinned source")))
				}
				r = reviews[index]
			} else {
				r, err = InspectSource(cmd.Context(), args[0])
			}
			if err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return r.runReview(cmd, open, fetch, folder, approval, reviewUpdates, jsonOut)
		},
	}
	cmd.Flags().StringVar(&fetch, "fetch", "", "permit fetching this exact saved declaration")
	cmd.Flags().StringVar(&from, "from", "", "review pinned declarations from a checkout or configuration directory")
	cmd.Flags().StringVar(&folder, "folder", "", "absolute path for a saved local source")
	cmd.Flags().StringVar(&approval, "approve", "", "approve the reviewed revision and selection")
	cmd.Flags().BoolVar(&reviewUpdates, reviewRevisions, false, "review each future memory revision on this machine")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "print a redacted review")
	return cmd
}

func (r SourceReview) runReview(
	cmd *cobra.Command,
	open OpenStore,
	fetch, folder, approval string,
	reviewUpdates, jsonOut bool,
) error {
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
	if r.from != "" {
		next += " --from DIRECTORY"
	}
	if reviewUpdates {
		next += " --review-revisions"
	}
	if r.Local {
		next += " --folder PATH"
	}
	cmd.Println("To review the revision, run", next)
	return nil
}
