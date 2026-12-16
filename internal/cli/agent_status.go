package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/service"
)

// ProjectSetup reports machine-local approvals and the files in this checkout.
// No client is started and no private memories are read.
type ProjectSetup struct {
	Project string       `json:"project"`
	Granted bool         `json:"grant_saved"`
	Access  bool         `json:"access"`
	Agents  []AgentSetup `json:"agents"`
}

// AgentSetup separates file checks from the permission to run each hook.
type AgentSetup struct {
	Tool    string `json:"tool"`
	Skill   string `json:"skill"`
	Hook    string `json:"hook"`
	Startup bool   `json:"startup_approved"`
	Capture bool   `json:"capture_approved"`
}

const (
	cmdStatus       = "status"
	setupFileLimit  = 64 * 1024
	fileCurrent     = "current"
	fileMissing     = "missing"
	fileChanged     = "changed"
	fileUnavailable = "unavailable"
)

func projectSetup(prefs config.Settings, w Workspace) ProjectSetup {
	setup := ProjectSetup{Project: w.Project, Agents: []AgentSetup{}}
	setup.Granted = w.checkGrant(prefs) == nil
	plan := filesystem.NewPlan(w.Repo)
	for _, tool := range service.ProjectAgents() {
		if !slices.Contains(prefs.Portable.Providers, tool) {
			continue
		}
		w.Tool = tool
		setup.Access = setup.Granted
		a := AgentSetup{
			Tool:    tool,
			Startup: setup.Granted && w.hasStartup(prefs, tool, false),
			Capture: setup.Granted && w.hasStartup(prefs, tool, true),
		}
		skill := w.recallSkill()
		file := path.Join(skill.Extensions["native.path"], "SKILL.md")
		a.Skill = setupFile(plan, file, skill.Files[0].Data)
		expected := [][]byte{hookFile(tool, a.Capture).Data}
		if !a.Startup {
			// Disconnect leaves an unapproved capture template on disk.
			expected = append(expected, hookFile(tool, true).Data)
		}
		a.Hook = setupFile(plan, hookPath(tool), expected...)
		setup.Agents = append(setup.Agents, a)
	}
	return setup
}

func (p ProjectSetup) startupAgents() []string {
	available := []string{}
	for _, agent := range p.Agents {
		if agent.Startup {
			available = append(available, agent.Tool)
		}
	}
	return available
}

func setupFile(plan *filesystem.Plan, name string, expected ...[]byte) string {
	data, found, err := plan.ReadLimit(name, setupFileLimit)
	switch {
	case err != nil:
		return fileUnavailable
	case !found:
		return fileMissing
	case !slices.ContainsFunc(expected, func(template []byte) bool { return bytes.Equal(data, template) }):
		return fileChanged
	default:
		return fileCurrent
	}
}

// Summary describes the current local setup separately from any proposed changes.
func (p ProjectSetup) Summary() string {
	var b strings.Builder
	fmt.Fprintln(&b, "Project · "+p.Project)
	if len(p.Agents) == 0 {
		if p.Granted {
			b.WriteString("Memory access paused. Enabling a supported agent restores access.\n")
			b.WriteString("Revoke the saved grant with cairn agent disconnect.\n")
		}
		b.WriteString("Choose a supported agent in Settings → Providers.\n")
		return b.String()
	}
	if p.Access {
		b.WriteString("Project memory access approved for this checkout.\n")
	} else {
		b.WriteString("Project memory access off. Use Switch agent to review access.\n")
	}
	for _, a := range p.Agents {
		fmt.Fprintf(&b, "\n%s · %s\n", a.Tool, a.Label())
		fmt.Fprintf(&b, "  Skill file · %s\n", a.Skill)
		if a.Skill != fileCurrent {
			fmt.Fprintf(&b, "  Preview the skill with cairn switch %s --with-memory\n", a.Tool)
		}
		if a.Startup || a.Hook != fileMissing {
			fmt.Fprintf(&b, "  %s · %s\n", hookPath(a.Tool), a.Hook)
		}
		if a.Startup && !a.HookCurrent() {
			flag := "--on-start"
			if a.Capture {
				flag = "--capture"
			}
			fmt.Fprintf(&b, "  Review the hook file. Preview with cairn switch %s %s\n", a.Tool, flag)
		} else if a.Startup {
			b.WriteString("  Check trust in /hooks and start a fresh session.\n")
		}
	}
	if p.Access {
		b.WriteString("\nRevoke access for this checkout with cairn agent disconnect.\n")
	}
	return b.String()
}

// HookCurrent reports whether the local file matches the expected Cairn hook.
func (a AgentSetup) HookCurrent() bool {
	return a.Hook == fileCurrent
}

// Label shows Cairn's local approvals, never a claim that a client ran the hook.
func (a AgentSetup) Label() string {
	switch {
	case a.Startup && !a.HookCurrent():
		if a.Capture {
			return "Check hook · capture approved"
		}
		return "Check hook · startup approved"
	case a.Capture:
		return "Startup + capture approved"
	case a.Startup:
		return "Startup approved"
	default:
		return "Startup off"
	}
}

func inspectProject(ctx context.Context) (ProjectSetup, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return ProjectSetup{}, err
	}
	w, err := currentProject(prefs, "")
	if err != nil {
		return ProjectSetup{}, err
	}
	return projectSetup(prefs, w), ctx.Err()
}

func agentStatusCommand(out, diagnostics io.Writer) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   cmdStatus,
		Short: "Check local memory access, skill files and startup approvals",
		Args:  cobra.NoArgs,
	}
	cmd.Flags().BoolVar(&json, "json", false, "show machine-readable setup details")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		setup, err := inspectProject(cmd.Context())
		if err == nil {
			if json {
				err = writeJSON(out, setup)
			} else {
				_, err = io.WriteString(out, setup.Summary())
			}
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}
