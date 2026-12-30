package cli

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// AgentMemory keeps a qualified library entry with evidence for one agent.
type AgentMemory struct {
	MemoryExclusion

	Note     models.Memory
	Module   string
	Delivery MemoryDelivery
}

// AgentInfo separates startup access, imported memories and installed skills.
type AgentInfo struct {
	Tool                         string
	Connected, Hook              bool
	Paused                       bool
	Command, Remember            bool
	SavedCommand, ManagedCommand bool
	Offline, SkillsUnavailable   bool
	Available, Excluded, From    []*AgentMemory
	Sent                         int // Available memories sent at their current revision.
	Skills                       []ModuleSkill
	receipt                      deliveryReceipt
	filter                       service.DeliveryFilter
}

// AgentInventory checks all modules and projects without changing any grants.
func AgentInventory(ctx context.Context, prefs config.Settings, open OpenStore) ([]AgentInfo, error) {
	saved, _, err := savedAccess(prefs)
	if err != nil {
		return nil, err
	}
	access, err := saved.currentAccess(prefs)
	if err != nil {
		return nil, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err == nil {
		defer db.DB.Close()
	} else if !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return nil, err
	}
	inventory, err := access.inventory(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	skills, skillErr := inventory.library.skills(ctx, prefs, access)
	grouped := make(map[bool][]AgentInfo)
	for _, tool := range config.Providers() {
		a := AgentInfo{Tool: tool, Connected: slices.Contains(access.Providers, tool), Offline: db == nil}
		a.receipt, a.Hook = inventory.receipts[tool]
		a.filter = access.Filters[tool]
		a.Paused = a.filter.Paused
		a.Command, a.Remember = access.commandStatus(tool)
		_, a.SavedCommand = saved.Skills[tool]
		a.ManagedCommand = saved.CommandBundles[tool] != ""
		a.SkillsUnavailable = skillErr != nil || db == nil && len(inventory.library.items) > 0
		for _, skill := range skills {
			if slices.Contains(skill.Installed, tool) {
				a.Skills = append(a.Skills, skill)
			}
			a.SkillsUnavailable = a.SkillsUnavailable || slices.Contains(skill.Stale, tool) ||
				slices.Contains(skill.Blocked, tool)
		}
		for _, item := range inventory.records {
			a.include(item, inventory.status[item.key()])
		}
		grouped[a.Connected] = append(grouped[a.Connected], a)
	}
	return append(grouped[true], grouped[false]...), ctx.Err()
}

type memoryInventory struct {
	store    string
	local    []models.Memory
	library  moduleLibrary
	records  []ModuleMemory
	status   map[string]MemoryDelivery
	receipts map[string]deliveryReceipt
}

func (a *providerAccess) inventory(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
) (memoryInventory, error) {
	var inventory memoryInventory
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return inventory, err
	}
	inventory.library = lib
	if db != nil {
		inventory.store, err = db.StoreID(ctx)
		if err != nil {
			return inventory, err
		}
		if a.Store != "" && a.Store != inventory.store {
			a.Providers, a.Skills = nil, nil
		}
		inventory.local, err = db.ListAll(ctx)
		if err != nil {
			return inventory, err
		}
		for _, n := range inventory.local {
			inventory.records = append(inventory.records, ModuleMemory{Note: n})
		}
		inventory.records = append(inventory.records, lib.memories()...)
	}
	if db == nil && a.Store != "" && a.Epoch != "" {
		inventory.records, err = a.offline(ctx, prefs)
		if err != nil {
			return inventory, err
		}
		for _, n := range inventory.records {
			if n.Module == "" {
				inventory.local = append(inventory.local, n.Note)
			}
		}
	}
	copies := (Workspace{Root: prefs.Config.Root}).portableCopies(ctx, inventory.local, &lib)
	inventory.status, inventory.receipts = a.deliveries(
		prefs,
		inventory.records,
		copies,
		MemoryExpiries(ctx, prefs, inventory.local),
	)
	return inventory, ctx.Err()
}

func (a *AgentInfo) include(item ModuleMemory, d MemoryDelivery) {
	memory := &AgentMemory{Note: item.Qualified(), Module: cmp.Or(item.Module, LocalModule), Delivery: d}
	if item.Note.Source.Tool == a.Tool {
		a.From = append(a.From, memory)
	}
	sent := slices.Contains(d.Active, a.Tool)
	if a.Hook && (slices.Contains(d.Ready, a.Tool) || sent || slices.Contains(d.Deferred, a.Tool)) {
		if sent {
			a.Sent++
		}
		a.Available = append(a.Available, memory)
		return
	}
	memory.MemoryExclusion = MemoryExclusion{Tool: a.Tool, Reason: "Agent disconnected", Action: ActionAccess}
	for _, exclusion := range d.Withheld {
		if exclusion.Tool == a.Tool {
			memory.MemoryExclusion = exclusion
			break
		}
	}
	a.Excluded = append(a.Excluded, memory)
}
