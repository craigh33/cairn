package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ProjectSetup reports machine-local approvals and the files in this checkout.
// No client is started and no private memories are read.
type ProjectSetup struct {
	Project string       `json:"project"`
	State   string       `json:"state"`
	Granted bool         `json:"grant_saved"`
	Access  bool         `json:"access"`
	Agents  []AgentSetup `json:"agents"`

	// BoundRepository is the local checkout selected through project recognition.
	BoundRepository string `json:"-"`

	grant projectGrant
}

// AgentSetup separates file checks from the permission to run each hook.
type AgentSetup struct {
	Tool      string `json:"tool"`
	Skill     string `json:"skill"`
	Hook      string `json:"hook"`
	Startup   bool   `json:"startup_approved"`
	Capture   bool   `json:"capture_approved"`
	Reminder  bool   `json:"reminder_approved,omitempty"`
	Managed   bool   `json:"skill_managed"`
	Attention string `json:"attention,omitempty"`

	baseline []byte
}

const (
	cmdStatus       = "status"
	setupFileLimit  = 64 * 1024
	fileCurrent     = "current"
	fileMissing     = "missing"
	fileChanged     = "changed"
	fileUnavailable = "unavailable"
	projectPrevious = "previous"
	projectLegacy   = "legacy-approval"
	projectReplaced = "changed-checkout"
	projectStorage  = "changed-storage"
)

// A checkout hint survives moving to a different project in the machine profile.
// The grant remains the sole authority for access.
type checkoutHint struct {
	Project  string `json:"project"`
	Checkout string `json:"checkout"`
	Storage  string `json:"storage"`
}

func (w Workspace) checkoutHintPath() string {
	return "checkouts/" + models.StableID(agentName, models.Scope{}, w.Repo) + ".json"
}

func (w Workspace) checkoutHint(prefs config.Settings) checkoutHint {
	if checkPrivateState(prefs.PrivateDir) != nil {
		return checkoutHint{}
	}
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.checkoutHintPath(), setupFileLimit)
	var hint checkoutHint
	if err != nil || !found || json.Unmarshal(data, &hint) != nil || !models.ValidName(hint.Project) {
		return checkoutHint{}
	}
	return hint
}

func (w Workspace) connectionState(prefs config.Settings, grant projectGrant) string {
	if checkPrivateState(prefs.PrivateDir) != nil || len(grant.access) == 0 {
		return fileUnavailable
	}
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil {
		return fileUnavailable
	}
	if string(raw) == "off" {
		return "disconnected"
	}
	if bytes.Equal(raw, grant.access) {
		return projectPrevious
	}
	hint := w.checkoutHint(prefs)
	different := hint.Project != "" && hint.Checkout != grant.checkout
	if different {
		dir, issue := filesystem.DirectoryID(w.Repo)
		if issue != nil {
			return fileUnavailable
		}
		if hint.Checkout != dir {
			return projectReplaced
		}
	}
	switch {
	case hint.Project != "" && hint.Storage != grant.storage:
		return projectStorage
	case different:
		return projectLegacy
	case found:
		return fileChanged
	default:
		return "new"
	}
}

func projectSetup(prefs config.Settings, w Workspace) ProjectSetup {
	setup := ProjectSetup{Project: w.Project, Agents: []AgentSetup{}}
	if w.bound {
		setup.BoundRepository = w.Repo
	}
	setup.grant, _ = w.grant(prefs)
	setup.Granted = w.checkGrant(prefs) == nil
	plan := filesystem.NewPlan(w.Repo)
	receipts := filesystem.NewPlan(prefs.PrivateDir)
	for _, tool := range service.ProjectAgents() {
		if !slices.Contains(prefs.Portable.Providers, tool) {
			continue
		}
		w.Tool = tool
		setup.Access = setup.Granted
		a := AgentSetup{Tool: tool}
		skill := w.recallSkill()
		file := path.Join(skill.Extensions["native.path"], "SKILL.md")
		a.Skill = setupFile(plan, file, skill.Files[0].Data)
		if setup.Granted {
			mode, _, _ := receipts.ReadLimit(w.startupFile(tool), setupFileLimit)
			a.Capture = bytes.Equal(mode, setup.grant.hook(tool, true))
			a.Startup = a.Capture || bytes.Equal(mode, setup.grant.hook(tool, false))
			a.Reminder = w.reminderToken(prefs, tool) != ""
			name := w.managedReceipt(w.Repo, recallReceipt, tool, file, setup.grant.checkout)
			a.baseline, a.Managed, _ = receipts.ReadLimit(name, setupFileLimit)
		}
		if a.Managed && a.Skill == fileCurrent && plan.CheckBundle(path.Dir(file), skill.Files, true) != nil {
			a.Skill = fileChanged
		}
		expected := [][]byte{hookFile(tool, a.Capture, a.Reminder).Data}
		if !a.Startup {
			// Disconnect leaves an unapproved capture template on disk.
			expected = append(
				expected,
				hookFile(tool, true, false).Data,
				hookFile(tool, false, true).Data,
				hookFile(tool, true, true).Data,
			)
		}
		a.Hook = setupFile(plan, hookPath(tool), expected...)
		var changes []string
		if a.Managed && a.Skill != fileCurrent {
			changes = append(changes, "skill "+a.Skill)
		}
		if a.Startup && !a.HookCurrent() {
			changes = append(changes, "startup hook "+a.Hook)
		}
		a.Attention = strings.Join(changes, ", ")
		setup.Agents = append(setup.Agents, a)
	}
	switch {
	case !setup.Granted:
		setup.State = w.connectionState(prefs, setup.grant)
	case !setup.Access:
		setup.State = "paused"
	default:
		setup.State = fileCurrent
	}
	return setup
}

// Attention returns the first relevant action on a previously connected checkout.
func (p ProjectSetup) Attention() string {
	if len(p.Agents) == 0 {
		return ""
	}
	switch p.State {
	case projectPrevious:
		return "Review access before returning to " + p.Project + "."
	case projectLegacy:
		return "After upgrading, approve project access again in Switch agent."
	case projectReplaced:
		return "Checkout replaced. Review access in Switch agent."
	case projectStorage:
		return "Storage changed. Review access in Switch agent."
	case fileChanged:
		return "Checkout or storage changed. Review access in Switch agent."
	}
	for _, a := range p.Agents {
		if a.Attention != "" {
			return a.Tool + " · " + a.Attention
		}
	}
	return ""
}

// Disconnect rechecks the checkout and approval before revoking project access.
func (p ProjectSetup) Disconnect() error {
	prefs, w, err := reviewProject()
	if err != nil {
		return err
	}
	if !p.Granted || !reflect.DeepEqual(p, projectSetup(prefs, w)) {
		return errors.New("project or access changed, review again")
	}
	return w.disconnect(context.Background(), prefs)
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
		b.WriteString("Choose a supported agent in Settings → Import sources & storage → Providers.\n")
		return b.String()
	}
	if p.Access {
		b.WriteString("Project memory access approved for this checkout.\n")
	} else {
		b.WriteString("Project memory access off. Use Switch agent to review access.\n")
		if hint := p.Attention(); hint != "" {
			fmt.Fprintln(&b, hint)
		}
	}
	for _, a := range p.Agents {
		fmt.Fprintf(&b, "\n%s · %s\n", a.Tool, a.Label())
		fmt.Fprintf(&b, "  Skill file · %s\n", a.Skill)
		if a.Reminder {
			b.WriteString("  Session end reminders on\n")
		}
		if a.Startup || a.Hook != fileMissing {
			fmt.Fprintf(&b, "  %s · %s\n", hookPath(a.Tool), a.Hook)
		}
		if a.Attention != "" {
			fmt.Fprintf(&b, "  Review with cairn agent repair %s. Custom files are preserved.\n", a.Tool)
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

// InspectProject checks the current checkout without opening a database or contacting a client.
func InspectProject(ctx context.Context) (ProjectSetup, error) {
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
		setup, err := InspectProject(cmd.Context())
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
