package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// SwitchScopes identifies the explicitly selectable label for synced Claude topics.
type SwitchScopes struct {
	Setup    ProjectSetup
	Projects []string
	Synced   string
}

// SwitchProjects keeps the current binding first, followed by a verified
// alternative for this checkout and any remaining portable scopes.
func SwitchProjects(ctx context.Context, open OpenStore) (SwitchScopes, error) {
	var choices SwitchScopes
	prefs, err := config.ReadSettings("")
	if err != nil {
		return choices, err
	}
	w, err := currentProject(prefs, "")
	if err != nil {
		return choices, err
	}
	if err = profile().CheckPath(w.Root); err != nil {
		return choices, err
	}
	plan := filesystem.NewPlan(w.Root)
	manifest, _, err := dotfiles.Load(plan)
	if err != nil {
		return choices, err
	}
	names := []string{w.Project}
	choices.Synced = syncedProject(ctx, prefs, w, open)
	if choices.Synced != "" {
		names = append(names, choices.Synced)
	}
	firstPortable := len(names)
	for _, p := range manifest.Projects {
		if !slices.Contains(names, p.Project) {
			names = append(names, p.Project)
		}
	}
	for _, e := range manifest.Entries {
		if e.Scope.Project != "" && (e.Kind == models.Note || e.Kind == models.Bundle) &&
			!slices.Contains(names, e.Scope.Project) {
			names = append(names, e.Scope.Project)
		}
	}
	for _, project := range dotfiles.PreferenceProjects(ctx, plan) {
		if !slices.Contains(names, project) {
			names = append(names, project)
		}
	}
	slices.Sort(names[firstPortable:])
	choices.Projects = names
	choices.Setup = projectSetup(prefs, w)
	return choices, ctx.Err()
}

// memoryPrompt gives the first question to try in a fresh session after approval.
// Use a synthetic example so a successful switch never prints private note text.
func (s SwitchPlan) memoryPrompt(prefix string) string {
	if s.Memories == 0 {
		return prefix + "Remember that we use SQLite for offline storage."
	}
	return prefix + "What did we decide about migrations?"
}

// MemoryHelp shows how to use the approved skill without changing client settings.
func (s SwitchPlan) MemoryHelp() string {
	if !s.Recall {
		return ""
	}
	prefix := "$cairn"
	if s.Tool != codexTool {
		prefix = "/cairn"
	}
	lines := []string{
		"Adapt this example",
		s.memoryPrompt(prefix + " "),
		prefix + " wrap-up",
		prefix + " resume",
	}
	if s.Tool == antigravityTool {
		lines = append(lines, "In Antigravity CLI, check /skills from the repository root.")
	}
	if s.OnStart {
		lines = append(lines, "Review Cairn hooks in your client with /hooks.")
	}
	if s.Capture {
		lines = append(
			lines,
			"Try “For this repo, always include test results in PRs.”",
			"Review suggestions in Cairn with v.",
		)
	}
	if s.Tool == codexTool {
		lines = append(lines, "", "Optional · Show Codex all enabled skill descriptions for one session",
			"codex --disable omit_skill_descriptions",
		)
	}
	return strings.Join(
		append(lines, "", "The agent may ask before running Cairn.", "Revoke access with cairn agent disconnect."),
		"\n",
	)
}

// Summary lists proposed effects without disclosing private note content.
func (s SwitchPlan) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project · %s\n%s\n", s.Project, s.Destination)
	s.describeHooks(&b)
	if s.Bind {
		b.WriteString("Remember this project on this machine.\n")
	}
	if s.Recall {
		fmt.Fprintf(&b, "Cairn skill · Searchable project memories · %d\n", s.Memories)
		if s.Synced != "" {
			fmt.Fprintf(
				&b,
				"Synced Claude notes for this checkout are separate. Preview with --project %s\n",
				s.Synced,
			)
		}
		b.WriteString(
			"Allow any local process here to search, save and correct project notes, review preferences and replace or clear the handoff.\nIncludes future notes.\nHosted agents may send results off this machine.\n",
		)
	} else {
		b.WriteString("No new memory access.\n")
	}
	b.WriteString(
		"Native memory, instructions and global settings stay untouched.\nOther agents may read shared skill paths.\n",
	)
	if len(s.Library.Files()) > 0 {
		fmt.Fprintf(&b, "Save skills and destinations in %s\n", s.Library.Destination)
	}
	for _, skill := range s.Skills {
		fmt.Fprintln(&b, "Skill ·", skill)
	}
	for _, msg := range s.Notices {
		fmt.Fprintln(&b, "Review ·", msg)
	}
	writes := s.plan.Paths()
	for _, match := range s.Matches {
		_, name, _ := strings.Cut(match, " · ")
		status := "Unchanged"
		if slices.Contains(writes, name) {
			status = "Write"
		}
		fmt.Fprintln(&b, status+" · "+match)
	}
	if !s.Changed() {
		b.WriteString("No eligible changes.\n")
	}
	return cleanSwitchText(b.String())
}

func cleanSwitchText(text string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}

func switchCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var opts SwitchOptions
	var apply bool
	cmd := &cobra.Command{
		Use:   "switch claude|codex|antigravity",
		Short: "Preview project skills and optional Cairn memory access",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().BoolVar(&opts.Recall, "with-memory", false, "install the Cairn skill and allow project memory access")
	cmd.Flags().
		BoolVar(&opts.OnStart, "on-start", false, "include memory access and refresh this project at session start")
	cmd.Flags().
		BoolVar(&opts.Capture, "capture", false, "include startup and check prompts locally for project preferences")
	cmd.Flags().BoolVar(&apply, "apply", false, "approve the current plan and write its changes")
	cmd.Flags().
		StringVar(&opts.Project, "project", "", "bind this repository to one project label, including a synced or restored project")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		opts.Tool = args[0]
		plan, err := PrepareSwitch(cmd.Context(), opts, open)
		if err == nil {
			err = showSwitch(plan, apply, out)
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}

func showSwitch(plan SwitchPlan, apply bool, out io.Writer) error {
	if _, err := io.WriteString(out, plan.Summary()); err != nil {
		return errors.New("cannot write switch summary")
	}
	if !plan.Changed() {
		return showMemoryPrompt(out, plan)
	}
	if !apply {
		for _, file := range plan.Files() {
			if utf8.Valid(file.Data) {
				if _, err := fmt.Fprintf(out, "%q\n%q\n", file.Path, file.Data); err != nil {
					return err
				}
			}
		}
		_, err := fmt.Fprintln(out, "Preview only. Repeat with --apply to approve.")
		return err
	}
	if err := plan.Apply(); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "Applied. Start a fresh agent session."); err != nil {
		return err
	}
	return showMemoryPrompt(out, plan)
}

func showMemoryPrompt(out io.Writer, plan SwitchPlan) error {
	if plan.Recall {
		_, err := fmt.Fprintln(out, plan.MemoryHelp())
		return err
	}
	return nil
}

func (s SwitchPlan) describeHooks(b *strings.Builder) {
	if s.Tool == antigravityTool {
		b.WriteString("Antigravity shares .agents/skills with Codex. Check /skills for overrides.\n")
		if s.OnStart {
			b.WriteString("The CLI and App share hooks. Open only this repository root.\n")
			if s.Capture {
				b.WriteString(
					"Check the latest message on the first model call. Review suggestions with v.\n",
				)
			}
		}
	}
	if s.OnStart {
		fmt.Fprintf(
			b,
			"Enable automatic project refresh on startup.\nReview the project hook · %s\nCommand · cairn agent session-start %s\n",
			hookPath(s.Tool),
			s.Tool,
		)
		b.WriteString("Send approved rules and memory availability at startup. Review trust in /hooks.\n")
	}
	if s.OnStart && !s.Capture {
		b.WriteString("Startup only. This replaces any Cairn prompt capture hook for this agent.\n")
	}
	if s.Capture {
		fmt.Fprintf(b, "Command · cairn agent capture %s\n", s.Tool)
		b.WriteString("Check prompts locally. Save matching rules in the configured database for review.\n")
	}
}
