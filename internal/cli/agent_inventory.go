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
	Tool                       string
	Connected, Hook            bool
	Paused                     bool
	Command, Remember          bool
	Offline, SkillsUnavailable bool
	Available, Excluded, From  []*AgentMemory
	Skills                     []ModuleSkill
	receipt                    deliveryReceipt
	filter                     service.DeliveryFilter
}

// AgentInventory checks all modules and projects without changing any grants.
func AgentInventory(ctx context.Context, prefs config.Settings, open OpenStore) ([]AgentInfo, error) {
	access, _, err := readAccess(prefs)
	if err != nil {
		return nil, err
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return nil, err
	}
	records, err := access.inventory(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	var local []models.Memory
	for _, item := range records {
		if item.Module == "" {
			local = append(local, item.Note)
		}
	}
	status, receipts := access.deliveries(prefs, records, (Workspace{Root: cfg.Root}).PortableCopies(ctx, local))
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	skills, skillErr := lib.skills(ctx, prefs)
	grouped := make(map[bool][]AgentInfo)
	for _, tool := range config.Providers() {
		a := AgentInfo{Tool: tool, Connected: slices.Contains(access.Providers, tool), Offline: db == nil}
		a.receipt, a.Hook = receipts[tool]
		a.filter = access.Filters[tool]
		a.Paused = a.filter.Paused
		a.Command, a.Remember = access.commandStatus(tool)
		a.SkillsUnavailable = skillErr != nil || db == nil && len(lib.items) > 0
		for _, skill := range skills {
			if slices.Contains(skill.Installed, tool) {
				a.Skills = append(a.Skills, skill)
			}
			a.SkillsUnavailable = a.SkillsUnavailable || slices.Contains(skill.Stale, tool) ||
				slices.Contains(skill.Blocked, tool)
		}
		for _, item := range records {
			a.include(item, status[item.key()])
		}
		grouped[a.Connected] = append(grouped[a.Connected], a)
	}
	return append(grouped[true], grouped[false]...), ctx.Err()
}

func (a *providerAccess) inventory(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
) ([]ModuleMemory, error) {
	if db == nil {
		if a.Store == "" || a.Epoch == "" {
			return nil, ctx.Err()
		}
		return a.offline(ctx, prefs)
	}
	store, err := db.StoreID(ctx)
	if err != nil {
		return nil, err
	}
	if a.Store != "" && a.Store != store {
		a.Providers, a.Skills = nil, nil
	}
	local, err := db.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	modules, err := LibraryModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	records := make([]ModuleMemory, 0, len(local)+len(modules))
	for _, n := range local {
		records = append(records, ModuleMemory{Note: n})
	}
	return append(records, modules...), ctx.Err()
}

func (a *AgentInfo) include(item ModuleMemory, d MemoryDelivery) {
	memory := &AgentMemory{Note: item.Qualified(), Module: cmp.Or(item.Module, LocalModule), Delivery: d}
	if item.Note.Source.Tool == a.Tool {
		a.From = append(a.From, memory)
	}
	if a.Hook && (slices.Contains(d.Ready, a.Tool) || slices.Contains(d.Active, a.Tool)) {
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
