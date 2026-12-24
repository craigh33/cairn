package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// ModuleSkill describes a stored skill and the agents with verified installations.
type ModuleSkill struct {
	Key        string
	Entry      models.Entry
	Installed  []string
	recipients []string
}

// ModuleSkills lists local and accepted module skills without applying changes.
func ModuleSkills(ctx context.Context, prefs config.Settings, open OpenStore) ([]ModuleSkill, error) {
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return nil, err
	}
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	return lib.skills(ctx, prefs)
}

func (l *moduleLibrary) skills(ctx context.Context, prefs config.Settings) ([]ModuleSkill, error) {
	var items []ModuleSkill
	for _, entry := range l.manifest.Entries {
		if entry.Kind != models.Bundle {
			continue
		}
		skill := ModuleSkill{Key: LocalModule, Entry: entry}
		skill.checkLocal(ctx, prefs)
		items = append(items, skill)
	}
	for _, sub := range l.items {
		if !sub.trusted {
			continue
		}
		for id, entry := range sub.State.Current.Entries {
			if entry.Kind == models.Bundle && !sub.State.Excluded[id] {
				items = append(items, ModuleSkill{Key: sub.key(), Entry: entry.Entry, recipients: sub.Choice.Providers})
			}
		}
	}
	slices.SortFunc(items, func(a, b ModuleSkill) int {
		return strings.Compare(a.Key+"/"+a.Entry.Path, b.Key+"/"+b.Entry.Path)
	})
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(moduleReceipts)
	if err != nil {
		return nil, err
	}
	if !found {
		return items, ctx.Err()
	}
	var receipts map[string]skillReceipt
	if json.Unmarshal(data, &receipts) != nil || receipts == nil {
		return nil, errors.New("review invalid module skill receipts")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, errors.New("cannot open provider home")
	}
	defer root.Close()
	state := moduleSkills{home: home, receipts: receipts}
	for i := range items {
		item := &items[i]
		item.Installed = state.installed(ctx, root, item)
	}
	return items, ctx.Err()
}

func (s *moduleSkills) installed(ctx context.Context, root *os.Root, item *ModuleSkill) []string {
	if item.Key == LocalModule {
		return item.Installed
	}
	var tools []string
	for _, tool := range config.Providers() {
		dir := path.Join(skillRoot(tool), path.Base(item.Entry.Path))
		prior, ok := s.receipts[dir]
		if !ok || prior.Tool != tool || prior.Module != item.Key || prior.Entry != item.Entry.ID {
			continue
		}
		if _, owned := s.owned(ctx, root, dir, prior); owned {
			tools = append(tools, skillReaders(tool)...)
		}
	}
	slices.Sort(tools)
	return slices.Compact(tools)
}

func (s *ModuleSkill) checkLocal(ctx context.Context, prefs config.Settings) {
	w := Workspace{Root: prefs.Config.Root, Project: s.Entry.Scope.Project}
	if w.Project != "" {
		if w.Project != prefs.Machine.Project {
			return
		}
		w.Repo = prefs.Machine.Repository
	}
	item, err := dotfiles.ReadEntry(ctx, w.Root, s.Entry)
	if err != nil {
		return
	}
	for _, tool := range Destinations(item) {
		w.Tool = tool
		files, renderErr := w.ManagedFiles(ctx, item)
		if renderErr != nil || len(files) == 0 {
			continue
		}
		p, startErr := w.startUpdates()
		if startErr != nil {
			continue
		}
		group, checkErr := p.compare(item.ID, tool, files)
		if checkErr != nil || slices.ContainsFunc(group, func(c comparison) bool {
			return c.old == nil || !bytes.Equal(c.file.Data, c.old) || !bytes.Equal(c.prior, c.stamp.Data)
		}) {
			continue
		}
		s.Installed = append(s.Installed, tool)
	}
}
