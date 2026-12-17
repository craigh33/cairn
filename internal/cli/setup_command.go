package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

const (
	levelMemory  = "memory"
	levelStartup = "startup"
)

func setupCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var project string
	var apply bool
	cmd := &cobra.Command{
		Use:   "setup AGENT:LEVEL...",
		Short: "Review project memory access for one or more agents",
		Long: `Choose claude, codex or antigravity. Review the checkout before applying.
  memory   Install the Cairn skill and approve project memory access.
  startup  Also refresh on startup. Replaces capture for this agent.
  capture  Also check prompts locally for rules to review.
Memory access covers the whole checkout. Hooks are specific to each agent.`,
		Example: "  cairn setup claude:capture codex:startup\n  cairn setup claude:capture codex:startup --apply",
		Args:    cobra.MinimumNArgs(1),
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "approve the current setup and write its changes")
	cmd.Flags().StringVar(&project, "project", "", "use a specific project in this checkout")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		var choices []SwitchOptions
		for _, arg := range args {
			tool, level, _ := strings.Cut(arg, ":")
			if level != levelMemory && level != levelStartup && level != capture {
				return exitError(report(diagnostics, errors.New("choose AGENT:memory, AGENT:startup or AGENT:capture")))
			}
			choices = append(
				choices,
				SwitchOptions{
					Tool:    tool,
					Project: project,
					Recall:  true,
					OnStart: level == levelStartup || level == capture,
					Capture: level == capture,
				},
			)
		}
		plan, err := PrepareProjectSetup(cmd.Context(), choices, open)
		if err == nil {
			err = showSetup(plan, apply, out)
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}

func showSetup(p ProjectPlan, apply bool, out io.Writer) error {
	if _, err := io.WriteString(out, p.Summary()); err != nil {
		return errors.New("cannot write project setup summary")
	}
	if p.Changed() {
		if !apply {
			_, err := fmt.Fprintln(out, "Preview only. Repeat with --apply to approve.")
			return err
		}
		if err := p.Apply(); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(out, p.MemoryHelp())
	return err
}

func setupLevel(o SwitchOptions) string {
	switch {
	case o.Capture:
		return capture
	case o.OnStart:
		return levelStartup
	default:
		return levelMemory
	}
}

// Summary lists the shared grant once and the effects of each chosen level.
func (p ProjectPlan) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project · %s\nSearchable project memories · %d\n", p.Project, p.Memories)
	b.WriteString(
		"Any local process here can search and edit eligible project notes, including future ones, review preferences and change the handoff.\nHosted agents may send results off this machine.\n",
	)
	fmt.Fprintln(&b, p.snapshot.Destination)
	if p.snapshot.bind {
		b.WriteString("Remember this project on this machine.\n")
	}
	for _, notice := range p.snapshot.Notices {
		fmt.Fprintln(&b, notice)
	}
	if p.Synced != "" {
		fmt.Fprintf(
			&b,
			"Synced Claude notes for this checkout are separate. Preview project %s to use them.\n",
			p.Synced,
		)
	}
	p.describeChoices(&b)
	b.WriteString("Only the Cairn skill and selected hooks are included. Other agents may read shared skill paths.\n")
	paths := p.snapshot.plan.Paths()
	seen := map[string]bool{}
	for _, match := range p.snapshot.Matches {
		_, name, _ := strings.Cut(match, " · ")
		if seen[name] {
			continue
		}
		seen[name] = true
		state := "Unchanged"
		if slices.Contains(paths, name) {
			state = "Write"
		}
		fmt.Fprintln(&b, state+" · "+name)
	}
	if !p.Changed() {
		b.WriteString("No changes needed.\n")
	}
	return cleanSwitchText(b.String())
}

func (p ProjectPlan) describeChoices(b *strings.Builder) {
	for _, o := range p.choices {
		fmt.Fprintf(b, "%s · %s\n", o.Tool, setupLevel(o))
		if o.OnStart || o.Capture {
			fmt.Fprintf(b, "  cairn agent session-start %s\n", o.Tool)
			if o.Capture {
				fmt.Fprintf(b, "  cairn agent capture %s\n", o.Tool)
			} else {
				b.WriteString("  Replaces any Cairn capture hook for this agent.\n")
			}
		}
		if o.Tool == antigravityTool {
			b.WriteString("  Check /skills for overrides. The CLI and App share hooks. Open only this root.\n")
		}
	}
	if p.snapshot.onStart {
		b.WriteString("Refresh and send approved rules and memory availability at startup. Review trust in /hooks.\n")
	}
	if slices.ContainsFunc(p.choices, func(o SwitchOptions) bool { return o.Capture }) {
		b.WriteString("Check prompts locally and save matching rules in the configured database for review.\n")
	}
}

// MemoryHelp suggests the first request to try in each selected client.
func (p ProjectPlan) MemoryHelp() string {
	var b strings.Builder
	b.WriteString("Start a fresh session in this checkout.\n")
	for _, o := range p.choices {
		prefix := "/cairn "
		if o.Tool == codexTool {
			prefix = "$cairn "
		}
		fmt.Fprintf(&b, "%s · %s\n", o.Tool, SwitchPlan{Memories: p.Memories}.memoryPrompt(prefix))
		if o.OnStart || o.Capture {
			fmt.Fprintf(&b, "Check /hooks in %s and review trust.\n", o.Tool)
		}
	}
	b.WriteString("Revoke access with cairn agent disconnect.")
	return b.String()
}
