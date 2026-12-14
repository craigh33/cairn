package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/discovery"
	"github.com/craigh33/cairn/pkg/models"
)

// Detect checks only metadata in the requested scope. It never opens a store.
func (w Workspace) Detect(ctx context.Context, enabled []string) ([]discovery.Provider, error) {
	if (w.Repo == "") != (w.Project == "") {
		return nil, errors.New("use --repo and --project together")
	}
	if err := (models.Scope{Project: w.Project}).Validate(); err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, errors.New("cannot resolve home directory")
	}
	if w.Repo != "" {
		if err = profile().CheckPath(w.Repo); err != nil {
			return nil, err
		}
	}
	locations := discovery.Locations{
		Home:       home,
		Repo:       w.Repo,
		ClaudeHome: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:  os.Getenv("CODEX_HOME"),
	}
	return locations.Detect(ctx, enabled)
}

func detectCommand(out, diagnostics io.Writer) *cobra.Command {
	var root string
	var w Workspace
	var personal, jsonOut bool
	cmd := &cobra.Command{
		Use:   "detect",
		Short: "Check local provider markers without scanning content",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			prefs, err := config.ReadSettings(root)
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			scope := w
			if !personal && w.Repo == "" && w.Project == "" {
				scope.Project, scope.Repo = prefs.Machine.Project, prefs.Machine.Repository
			}
			results, err := scope.Detect(cmd.Context(), prefs.Enabled())
			if err == nil {
				err = printProviders(out, results, jsonOut)
			}
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		},
	}
	flags := cmd.Flags()
	flags.BoolVar(&jsonOut, "json", false, "output JSON")
	flags.StringVar(&root, "root", "", "library with enabled provider preferences")
	flags.BoolVar(&personal, "personal", false, "check personal markers instead of the saved project")
	flags.StringVar(&w.Project, "project", "", "logical project name")
	flags.StringVar(&w.Repo, "repo", "", "selected repository")
	cmd.MarkFlagsRequiredTogether("repo", "project")
	cmd.MarkFlagsMutuallyExclusive("personal", "project")
	return cmd
}

func printProviders(out io.Writer, providers []discovery.Provider, jsonOut bool) error {
	if jsonOut {
		return writeJSON(out, providers)
	}
	for _, p := range providers {
		summary := []string{p.Memory}
		if p.Instructions {
			summary = append(summary, "instructions")
		}
		if p.Rules {
			summary = append(summary, "rules")
		}
		if p.Skills {
			summary = append(summary, "skills")
		}
		if p.NeedsProject {
			summary = append(summary, "requires project")
		}
		if _, err := fmt.Fprintf(
			out,
			"%-12s %-13s %s  %s  (%s)\n",
			p.Tool,
			p.Status,
			p.Scope,
			p.Reason,
			strings.Join(summary, ", "),
		); err != nil {
			return errors.New("cannot write detection results")
		}
	}
	return nil
}
