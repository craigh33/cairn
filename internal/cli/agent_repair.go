package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff"
	"github.com/spf13/cobra"
)

const repairChanged = "project, approval or files changed, review the repair again"

// RepairPlan restores one agent's approved files without rebinding the checkout.
type RepairPlan struct {
	setup   ProjectSetup
	agent   AgentSetup
	updates Updates
	code    string
}

// Summary shows the exact relative paths and changes to the managed files.
func (r RepairPlan) Summary() string {
	var summary strings.Builder
	level := "memory"
	if r.agent.Capture {
		level = "startup and capture"
	} else if r.agent.Startup {
		level = levelStartup
	}
	fmt.Fprintf(&summary, "Project · %s\nAgent · %s\nKeep existing access · %s\n", r.setup.Project, r.agent.Tool, level)
	for _, file := range r.updates.Files() {
		if strings.HasPrefix(file.Path, ".agents/skills/") {
			summary.WriteString("Codex and Antigravity share this skill path.\n")
		}
		previous, _ := r.updates.Baseline(file.Path)
		summary.WriteString(udiff.Unified(file.Path, file.Path, string(previous), string(file.Data)))
	}
	return cleanSwitchText(summary.String())
}

// Apply revalidates the reviewed checkout, access, file contents and receipts.
func (r RepairPlan) Apply(ctx context.Context) error {
	now, err := r.setup.PrepareRepair(ctx, r.agent.Tool)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || now.code != r.code {
		return errors.New(repairChanged)
	}
	return r.updates.Apply()
}

// PrepareRepair offers only repairs covered by the current project approvals.
func (p ProjectSetup) PrepareRepair(ctx context.Context, tool string) (RepairPlan, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return RepairPlan{}, err
	}
	if !reflect.DeepEqual(p, projectSetup(prefs, w)) {
		return RepairPlan{}, errors.New(repairChanged)
	}
	index := slices.IndexFunc(p.Agents, func(a AgentSetup) bool { return a.Tool == tool })
	if index < 0 || p.Agents[index].Attention == "" {
		return RepairPlan{}, errors.New("no approved files need repair for this agent")
	}
	agent := p.Agents[index]
	w.Tool = tool
	pending, err := w.startUpdates()
	if err != nil {
		return RepairPlan{}, err
	}
	if agent.Managed && agent.Skill != fileCurrent {
		if err = pending.repairSkill(ctx, p.grant, agent); err != nil {
			return RepairPlan{}, err
		}
	}
	if agent.Startup && !agent.HookCurrent() {
		file := hookFile(tool, agent.Capture)
		if agent.Hook != fileMissing {
			return RepairPlan{}, fmt.Errorf("review %s manually, existing hooks are left untouched", file.Path)
		}
		if err = pending.plan.Add(file, nil); err != nil {
			return RepairPlan{}, err
		}
	}
	if err = ctx.Err(); err != nil {
		return RepairPlan{}, err
	}
	repair := RepairPlan{setup: p, agent: agent, updates: pending.Updates}
	repair.code = digestJSON([]any{p.grant.access, agent, agent.baseline, pending.Files(), repair.Summary()})[:16]
	return repair, nil
}

func (p *pendingFiles) repairSkill(ctx context.Context, grant projectGrant, agent AgentSetup) error {
	w := p.workspace
	skill := w.recallSkill()
	dir := skill.Extensions["native.path"]
	name := path.Join(dir, "SKILL.md")
	id := "builtin-cairn-" + grant.checkout
	if agent.Skill == fileUnavailable {
		return fmt.Errorf("review unavailable skill %s manually", name)
	}
	if agent.Skill != fileMissing {
		// Only the previous approved bytes are safe to update.
		if err := p.queueWithReceipt(ctx, skill, w.Tool, id); err != nil {
			return err
		}
		if len(p.Files()) == 0 {
			return fmt.Errorf("review %s manually, changed or unsafe files are left untouched", name)
		}
		return nil
	}
	// Ordinary updates reject deleted managed files. A reviewed repair may
	// recreate this one file, but must never adopt additional bundle assets.
	if err := p.plan.CheckBundle(dir, nil, false); err != nil {
		return err
	}
	files, err := w.ManagedFiles(ctx, skill)
	if err != nil {
		return err
	}
	if len(files) != 1 || files[0].Path != name || !bytes.Equal(agent.baseline, digest(files[0].Data)) {
		return errors.New("skill differs from its approved version, review the skill before restoring it")
	}
	return p.plan.Add(files[0], nil)
}

func agentRepairCommand(out, diagnostics io.Writer) *cobra.Command {
	var approval string
	cmd := &cobra.Command{
		Use:   "repair PROVIDER",
		Short: "Review a repair of one agent's approved project files",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().StringVar(&approval, "approve", "", "apply the reviewed repair using its approval code")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		setup, err := InspectProject(ctx)
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		plan, err := setup.PrepareRepair(ctx, args[0])
		switch {
		case err != nil:
			return exitError(report(diagnostics, err))
		case approval == "":
			_, err = fmt.Fprintf(out, "%s\nPreview only. Repeat with --approve %s\n", plan.Summary(), plan.code)
		case approval != plan.code:
			err = errors.New(repairChanged)
		default:
			if err = plan.Apply(ctx); err == nil {
				_, err = fmt.Fprintln(out, "Files repaired. Review client trust and start a fresh session.")
			}
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}
