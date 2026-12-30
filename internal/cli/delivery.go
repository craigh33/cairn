package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

// MemoryDelivery describes the portable copy and startup deliveries for this revision.
type MemoryDelivery struct {
	Copy          CopyStatus
	Ready, Active []string
	Deferred      []string
	Withheld      []MemoryExclusion
	Pending       bool
	Expiry        ExpiryStatus
}

// MemoryExclusion describes why a connected recipient cannot receive this revision.
type MemoryExclusion struct {
	Tool, Reason, Action string
}

func (a *providerAccess) exclusion(tool string, n ModuleMemory, hook bool, copyState CopyStatus) MemoryExclusion {
	e := MemoryExclusion{Tool: tool}
	reason := a.Filters[tool].Exclusion(cmp.Or(n.Module, n.Note.Source.Tool), n.Note.Scope.Project, n.key())
	switch {
	case a.Filters[tool].Paused:
		e.Reason, e.Action = reason, ActionFilters
	case !hook:
		e.Reason, e.Action = "Startup hook missing or changed", ActionAccess
	case n.Module != "" && !slices.Contains(n.Providers, tool):
		e.Reason, e.Action = "Module has no approval for this memory", ActionModule
	case n.Pending:
		e.Reason, e.Action = "Module change pending review", ActionModule
	case n.Module != "" && n.Note.Expiry != nil:
		e.Reason = "Temporary memories require a local expiry review"
	case !portableCandidate(n.Note):
		e.Reason = "Private · ineligible for sync"
	case n.Module == "" && copyState != CopyCurrent:
		e.Reason = "No current copy in .cairn"
	case reason != "":
		e.Reason = reason
		e.Action = ActionFilters
	default:
		e.Reason = "Revision not approved for startup"
	}
	return e
}

func (a *providerAccess) allows(tool string, n ModuleMemory) bool {
	source := n.Note.Source.Tool
	if n.Module != "" {
		if n.Pending || n.Note.Expiry != nil || !slices.Contains(n.Providers, tool) {
			return false
		}
		source = n.Module
	}
	return slices.Contains(a.Providers, tool) && a.Filters[tool].Allows(source, n.Note.Scope.Project, n.key())
}

// recipients lists startup and explicit recall independently under the same filters.
func (a *providerAccess) recipients(n ModuleMemory) ([]string, []string) {
	var startup, commands []string
	if !portableCandidate(n.Note) {
		return nil, nil
	}
	for _, tool := range a.Providers {
		if !a.allows(tool, n) {
			continue
		}
		if hookInstalled(tool) {
			startup = append(startup, tool)
		}
		if enabled, _ := a.commandStatus(tool); enabled {
			commands = append(commands, tool)
		}
	}
	return startup, commands
}

func (a *providerAccess) approved(tool string, n ModuleMemory) bool {
	key := n.key()
	if a.Notes[key] == "" || !portableCandidate(n.Note) || !a.allows(tool, n) {
		return false
	}
	current, err := n.fingerprint()
	if err != nil || current != a.Notes[key] {
		return false
	}
	// Pre-upgrade grants can still deliver verified local notes while online.
	if a.Store == "" {
		return n.Module == ""
	}
	cached, ok := a.Records[key]
	if a.Epoch == "" || !ok || cached.key() != key || !a.allows(tool, cached) {
		return false
	}
	digest, err := cached.fingerprint()
	return err == nil && digest == current
}

// MemoryView combines local delivery evidence with the current module grants.
type MemoryView struct {
	Modules           []ModuleMemory
	Delivery          map[string]MemoryDelivery
	SyncEnabled       bool
	Skills            []ModuleSkill
	SkillsUnavailable bool
}

// ReadMemoryView uses the open library for both notes and optional skill search.
// A nil database limits the view to local notes. Skill failures leave notes available.
func ReadMemoryView(
	ctx context.Context, prefs config.Settings, db *repository.Notes, local []models.Memory, withSkills bool,
) (MemoryView, error) {
	access, _, accessErr := readAccess(prefs)
	view := MemoryView{SyncEnabled: access.Local || len(access.Providers) > 0}
	if db == nil {
		view.Delivery = access.memoryDeliveries(ctx, prefs, local, nil, nil)
		return view, nil
	}
	lib, err := loadModules(ctx, prefs, db)
	if err == nil {
		view.Modules = lib.memories()
	}
	// The draft editor still needs local delivery evidence if a module failed.
	view.Delivery = access.memoryDeliveries(ctx, prefs, local, view.Modules, &lib)
	if err == nil && withSkills {
		if len(lib.items) == 0 || accessErr == nil {
			view.Skills, accessErr = lib.skills(ctx, prefs, access)
		}
		view.SkillsUnavailable = accessErr != nil
	}
	return view, err
}

// MemoryDeliveries checks local and module revisions against the same delivery receipts.
func MemoryDeliveries(
	ctx context.Context, prefs config.Settings, local []models.Memory, modules ...ModuleMemory,
) map[string]MemoryDelivery {
	a, _, _ := readAccess(prefs)
	return a.memoryDeliveries(ctx, prefs, local, modules, nil)
}

func (a *providerAccess) memoryDeliveries(
	ctx context.Context, prefs config.Settings, local []models.Memory, modules []ModuleMemory, lib *moduleLibrary,
) map[string]MemoryDelivery {
	records := make([]ModuleMemory, 0, len(local)+len(modules))
	for _, n := range local {
		records = append(records, ModuleMemory{Note: n})
	}
	records = append(records, modules...)
	copies := (Workspace{Root: prefs.Config.Root}).portableCopies(ctx, local, lib)
	status, _ := a.deliveries(prefs, records, copies, MemoryExpiries(ctx, prefs, local))
	return status
}

func (a *providerAccess) deliveries(
	prefs config.Settings,
	notes []ModuleMemory,
	copies map[string]CopyStatus,
	expiries map[string]ExpiryStatus,
) (map[string]MemoryDelivery, map[string]deliveryReceipt) {
	receipts := map[string]deliveryReceipt{}
	for _, tool := range a.Providers {
		if hookInstalled(tool) {
			receipts[tool], _, _ = a.receipts(prefs, tool)
		}
	}
	result := make(map[string]MemoryDelivery, len(notes))
	for _, n := range notes {
		key := n.key()
		d := MemoryDelivery{Copy: copies[key], Pending: n.Pending, Expiry: expiries[key]}
		for _, tool := range a.Providers {
			saved, ok := receipts[tool]
			switch {
			case d.Expiry.Withheld:
				d.Withheld = append(d.Withheld, MemoryExclusion{Tool: tool, Reason: d.Expiry.Reason})
			case !ok || n.Module == "" && d.Copy != CopyCurrent || !a.approved(tool, n):
				d.Withheld = append(d.Withheld, a.exclusion(tool, n, ok, d.Copy))
			case saved.Deferred[key] == a.Notes[key]:
				d.Deferred = append(d.Deferred, tool)
			case saved.Notes[key] == a.Notes[key]:
				d.Active = append(d.Active, tool)
			default:
				d.Ready = append(d.Ready, tool)
			}
		}
		result[key] = d
	}
	return result, receipts
}

type deliveryReceipt struct {
	Notes      map[string]string `json:"notes"`
	Revisions  map[string]int64  `json:"revisions,omitempty"`
	Deferred   map[string]string `json:"deferred,omitempty"`
	At         time.Time         `json:"at"`
	Offline    bool              `json:"offline"`
	unreadable bool
}

func (a *providerAccess) receipts(prefs config.Settings, tool string) (deliveryReceipt, *filesystem.Plan, []byte) {
	plan := filesystem.NewPlan(prefs.PrivateDir)
	raw, found, err := plan.Read(a.receiptPath(tool))
	var seen deliveryReceipt
	if err != nil || json.Unmarshal(raw, &seen) != nil || seen.Notes == nil {
		seen = deliveryReceipt{}
		if json.Unmarshal(raw, &seen.Notes) != nil || seen.Notes == nil {
			seen.Notes = make(map[string]string)
			seen.unreadable = found || err != nil
		}
	}
	return seen, plan, raw
}

func (a *providerAccess) receiptPath(tool string) string {
	return "delivery/" + cmp.Or(a.ReceiptGenerations[tool], a.Generation) + "-" + tool + ".json"
}

func (a *providerAccess) record(prefs config.Settings, tool string, startup StartupPreview) error {
	seen, plan, previous := a.receipts(prefs, tool)
	seen.At, seen.Offline = time.Now().UTC(), startup.Offline
	seen.Deferred = make(map[string]string)
	if seen.Revisions == nil {
		seen.Revisions = make(map[string]int64, len(startup.Records))
	}
	for _, item := range startup.Records {
		if item.Deferred {
			seen.Deferred[item.ID] = a.Notes[item.ID]
			continue
		}
		seen.Notes[item.ID] = a.Notes[item.ID]
		seen.Revisions[item.ID] = item.Revision
	}
	data, err := json.Marshal(seen)
	if err != nil {
		return err
	}
	if err = plan.Add(models.File{Path: a.receiptPath(tool), Data: data}, previous); err != nil {
		return err
	}
	return applyPlan(plan)
}

type startupEvent struct {
	Event        string `json:"hook_event_name"`
	Name         string `json:"hookEventName"`
	Conversation string `json:"conversationId"`
	Root         string `json:"rootConversationId"`
}

func (e startupEvent) valid(tool string) bool {
	switch tool {
	case antigravityTool:
		return e.Name == sessionEvent && e.Root != "" && e.Root == e.Conversation
	case cursorTool:
		return e.Event == cursorEvent
	case kiroTool:
		return e.Event == sessionEvent || e.Event == "agentSpawn" || e.Event == "AgentSpawn"
	default:
		return e.Event == sessionEvent
	}
}

func portableSession(ctx context.Context, tool string, input io.Reader, out io.Writer, open OpenStore) error {
	var e startupEvent
	if open == nil || !readHook(input, &e) || !e.valid(tool) {
		return WriteProviderContext(out, tool, "")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return WriteProviderContext(out, tool, "")
	}
	a, prior, err := readAccess(prefs)
	if err != nil || !slices.Contains(a.Providers, tool) || a.Filters[tool].Paused || !hookInstalled(tool) {
		return WriteProviderContext(out, tool, "")
	}
	records, offline, err := a.startupRecords(ctx, prefs, open)
	if err != nil || ctx.Err() != nil {
		return WriteProviderContext(out, tool, "")
	}

	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return WriteProviderContext(out, tool, "")
	}
	defer lock.Close()
	current, err := config.ReadSettings("")
	if err != nil {
		return WriteProviderContext(out, tool, "")
	}
	check, raw, err := readAccess(current)
	if err != nil || check.Storage != a.Storage || !bytes.Equal(raw, prior) || !hookInstalled(tool) {
		return WriteProviderContext(out, tool, "")
	}
	if !offline && a.prune(records) {
		if err = a.save(current, raw); err != nil {
			return WriteProviderContext(out, tool, "")
		}
	}
	startup, message, err := a.contextFor(ctx, current, tool, records, a.Limits[tool], nil)
	if err != nil || ctx.Err() != nil || len(startup.Records) == 0 {
		return WriteProviderContext(out, tool, "")
	}
	if err = WriteProviderContext(out, tool, message); err != nil {
		return err
	}
	startup.Offline = offline
	return a.record(prefs, tool, startup)
}

func (a *providerAccess) startupRecords(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
) ([]ModuleMemory, bool, error) {
	records, err := a.online(ctx, prefs, open)
	offline := errors.Is(err, repository.ErrDatabaseUnavailable)
	if offline && a.Store != "" && a.Epoch != "" {
		records, err = a.offline(ctx, prefs)
	}
	return records, offline, err
}
