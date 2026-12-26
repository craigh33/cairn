package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	compareShared       = "shared"
	compareMissing      = "missing"
	compareExcluded     = "excluded"
	compareIncompatible = "incompatible"
	compareUnknown      = "unknown"
)

// Comparison actions open the corresponding review without changing any permissions.
const (
	AgentConnected = "Connected"
	AgentPaused    = "Memory delivery paused"
	ActionAccess   = "access"
	ActionFilters  = "filters"
	ActionModule   = "module"
	ActionManaged  = "managed"
)

// AgentComparison shows which of the first agent's available items the second can use.
type AgentComparison struct {
	From              string          `json:"from"`
	To                string          `json:"to"`
	FromStatus        string          `json:"from_status"`
	ToStatus          string          `json:"to_status"`
	Offline           bool            `json:"offline"`
	SkillsUnavailable bool            `json:"skills_unavailable"`
	Memories          ComparisonGroup `json:"memories"`
	Skills            ComparisonGroup `json:"skills"`
}

// ComparisonGroup counts each qualified memory or skill once.
type ComparisonGroup struct {
	Shared       int              `json:"shared"`
	Missing      int              `json:"missing"`
	Excluded     int              `json:"excluded"`
	Incompatible int              `json:"incompatible"`
	Unknown      int              `json:"unknown"`
	Items        []ComparisonItem `json:"items"`
}

// ComparisonItem keeps private display data separate from CLI output.
type ComparisonItem struct {
	ID           string         `json:"id"`
	Module       string         `json:"module"`
	Project      string         `json:"project"`
	Source       string         `json:"source"`
	Revision     int64          `json:"revision"`
	Status       string         `json:"status"`
	FromStatus   string         `json:"from_status"`
	ToStatus     string         `json:"to_status"`
	FromRevision int64          `json:"from_sent_revision,omitempty"`
	ToRevision   int64          `json:"to_sent_revision,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	Action       string         `json:"action,omitempty"`
	Note         *models.Memory `json:"-"`
	Name         string         `json:"-"`
}

func (g *ComparisonGroup) add(item ComparisonItem) {
	switch item.Status {
	case compareShared:
		g.Shared++
	case compareMissing:
		g.Missing++
	case compareExcluded:
		g.Excluded++
	case compareIncompatible:
		g.Incompatible++
	default:
		g.Unknown++
	}
	g.Items = append(g.Items, item)
}

func (a *AgentInfo) connection() string {
	switch {
	case !a.Connected:
		return "Disconnected"
	case a.Paused:
		return AgentPaused
	case !a.Hook:
		return "Check startup hook"
	default:
		return AgentConnected
	}
}

// CompareAgents compares provider access using the same read-only evidence as Agents.
func CompareAgents(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	from, to string,
) (AgentComparison, error) {
	if from == to || !slices.Contains(config.Providers(), from) || !slices.Contains(config.Providers(), to) {
		return AgentComparison{}, errors.New("choose two different supported agents")
	}
	if open == nil {
		return AgentComparison{}, errors.New("private storage unavailable")
	}
	inventory, err := AgentInventory(ctx, prefs, open)
	if err != nil {
		return AgentComparison{}, err
	}
	agents := make(map[string]*AgentInfo, len(inventory))
	for i := range inventory {
		agents[inventory[i].Tool] = &inventory[i]
	}
	source, target := agents[from], agents[to]
	result := AgentComparison{
		From: from, To: to, FromStatus: source.connection(), ToStatus: target.connection(),
		Offline: source.Offline, SkillsUnavailable: source.SkillsUnavailable || target.SkillsUnavailable,
		Memories: ComparisonGroup{Items: make([]ComparisonItem, 0, len(source.Available))},
		Skills:   ComparisonGroup{Items: make([]ComparisonItem, 0, len(source.Skills))},
	}
	excluded := make(map[string]*AgentMemory, len(target.Excluded))
	for _, m := range target.Excluded {
		excluded[m.Note.ID] = m
	}
	for _, m := range source.Available {
		item := ComparisonItem{
			ID: m.Note.ID, Module: m.Module, Project: m.Note.Scope.Project, Source: m.Note.Source.Tool,
			Revision: m.Note.Revision, Status: compareShared, Note: &m.Note,
		}
		item.FromStatus, item.FromRevision = source.DeliveryEvidence(m)
		if other := excluded[item.ID]; other != nil {
			item.Status, item.Action, item.Reason = compareExcluded, other.Action, other.Reason
			if other.Action == ActionAccess || other.Action == "" {
				item.Status = compareMissing
			}
			item.ToStatus, item.ToRevision = target.DeliveryEvidence(other)
		} else {
			item.ToStatus, item.ToRevision = target.DeliveryEvidence(m)
		}
		result.Memories.add(item)
	}
	for _, skill := range source.Skills {
		if err = ctx.Err(); err != nil {
			return AgentComparison{}, err
		}
		item := skill.compare(ctx, prefs, agents, to)
		result.Skills.add(item)
	}
	return result, ctx.Err()
}

// DeliveryEvidence reports this agent's startup status and last known sent revision.
func (a *AgentInfo) DeliveryEvidence(m *AgentMemory) (string, int64) {
	key := m.Note.ID
	label := cmp.Or(m.Reason, "Ready · start a new session")
	if slices.Contains(m.Delivery.Deferred, a.Tool) {
		label = "Deferred at last startup · byte limit"
	}
	switch {
	case m.Reason == "" && slices.Contains(m.Delivery.Active, a.Tool):
		return fmt.Sprintf("Sent revision %d", m.Note.Revision), m.Note.Revision
	case a.receipt.unreadable:
		return label + " · delivery unknown", 0
	case a.receipt.Notes[key] == "":
		return label, 0
	case a.receipt.Revisions[key] <= 0:
		return label + " · last revision unknown", 0
	default:
		return fmt.Sprintf("%s · last sent revision %d", label, a.receipt.Revisions[key]), a.receipt.Revisions[key]
	}
}

func (s *ModuleSkill) compare(
	ctx context.Context,
	prefs config.Settings,
	agents map[string]*AgentInfo,
	to string,
) ComparisonItem {
	item := ComparisonItem{
		ID: s.Key + "/" + s.Entry.ID, Module: s.Key, Name: path.Base(s.Entry.Path),
		Project: s.Entry.Scope.Project, Source: s.Entry.Source.Tool, Revision: s.Entry.Revision,
		FromStatus: "Installed", ToStatus: "No verified installation", Status: compareMissing,
	}
	switch {
	case slices.Contains(s.Installed, to):
		item.Status, item.ToStatus = compareShared, item.FromStatus
	case s.Key == LocalModule:
		item.compareLocal(ctx, prefs, s.Entry, to)
	case !slices.Contains(s.recipients, to):
		item.Status, item.Action, item.Reason = compareExcluded, ActionModule, "Module access excludes this agent"
	case !agents[to].Connected:
		item.Action, item.Reason = ActionAccess, "Agent disconnected"
	case !agents[to].filter.Skills.Allows(s.Key, item.ID):
		item.Status, item.Action, item.Reason = compareExcluded, ActionFilters, "Agent filter excludes this skill"
	case slices.Contains(s.Stale, to):
		item.ToStatus, item.Action, item.Reason = "Older copy", ActionModule, "Retry sync to install the approved revision"
	case slices.Contains(s.Blocked, to):
		item.ToStatus, item.Action, item.Reason = "Blocked", ActionModule, "Check for a name collision or local edits"
	default:
		item.Action, item.Reason = ActionModule, "Review the module skill and check for local edits"
		for _, reader := range skillReaders(to) {
			switch {
			case len(s.Entry.Targets) > 0 && !slices.Contains(s.Entry.Targets, reader):
				item.Status, item.Action, item.Reason = compareIncompatible, "", "Shared directory cannot preserve the skill's targets"
			case !slices.Contains(s.recipients, reader) || !agents[reader].Connected || !agents[reader].filter.Skills.Allows(s.Key, item.ID):
				item.Status, item.Reason = compareExcluded, "Shared directory also requires approval for "+reader
			default:
				continue
			}
			break
		}
	}
	return item
}

func (item *ComparisonItem) compareLocal(ctx context.Context, prefs config.Settings, entry models.Entry, to string) {
	skill, err := dotfiles.ReadEntry(ctx, prefs.Config.Root, entry)
	if err != nil {
		item.Status, item.Reason = compareUnknown, "Cannot read the local skill"
		return
	}
	w := Workspace{Tool: to, Root: prefs.Config.Root, Project: entry.Scope.Project}
	if w.Project != "" {
		w.Repo = prefs.Machine.Repository
	}
	_, err = w.ManagedFiles(ctx, skill)
	switch {
	case err != nil:
		item.Status, item.Reason = compareIncompatible, "Cannot preserve the skill's scope or policy at this destination"
	case !slices.Contains(Destinations(skill), to):
		item.Status, item.Action, item.Reason = compareExcluded, ActionManaged, "Agent is outside the managed destinations"
	default:
		item.Action, item.Reason = ActionManaged, "Review the managed installation and check for local edits"
	}
}

func (c *AgentComparison) summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s) → %s (%s)\n", c.From, c.FromStatus, c.To, c.ToStatus)
	if c.Offline {
		b.WriteString("Offline copy · only verified cached memories are available\n")
	}
	if c.SkillsUnavailable {
		b.WriteString("Skill inventory incomplete\n")
	}
	for _, section := range []struct {
		name  string
		group ComparisonGroup
	}{{"Memories", c.Memories}, {"Skills", c.Skills}} {
		g := section.group
		fmt.Fprintf(&b, "\n%s · %d shared · %d missing · %d excluded · %d incompatible · %d unknown\n",
			section.name, g.Shared, g.Missing, g.Excluded, g.Incompatible, g.Unknown)
		for _, item := range g.Items {
			fmt.Fprintf(
				&b,
				"  %s · %s · %s · %s · revision %d · %s\n    %s → %s\n",
				item.ID,
				item.Module,
				cmp.Or(
					item.Project,
					service.PersonalProject,
				),
				item.Source,
				item.Revision,
				item.Status,
				item.FromStatus,
				item.ToStatus,
			)
			if !strings.HasPrefix(item.ToStatus, item.Reason) {
				fmt.Fprintf(&b, "    %s\n", item.Reason)
			}
			if item.Action != "" {
				fmt.Fprintf(&b, "    Review %s\n", item.Action)
			}
		}
	}
	return b.String()
}

func agentCompareCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   "compare FROM TO",
		Short: "Compare available memories and installed skills",
		Args:  cobra.ExactArgs(2),
	}
	cmd.Flags().BoolVar(&json, "json", false, "show comparison metadata without note text or private paths")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		result, err := CompareAgents(cmd.Context(), prefs, open, args[0], args[1])
		if err == nil {
			if json {
				err = writeJSON(out, result)
			} else {
				_, err = io.WriteString(out, result.summary())
			}
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}
