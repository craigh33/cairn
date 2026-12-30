package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

// ModuleSkill describes a stored skill and the agents with verified installations.
type ModuleSkill struct {
	Key        string
	Entry      models.Entry
	Installed  []string
	Stale      []string
	Blocked    []string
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
	var access providerAccess
	if len(lib.items) > 0 {
		access, _, err = readAccess(prefs)
		if err != nil {
			return nil, err
		}
	}
	return lib.skills(ctx, prefs, access)
}

func (l *moduleLibrary) skills(
	ctx context.Context,
	prefs config.Settings,
	access providerAccess,
) ([]ModuleSkill, error) {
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
	if len(l.items) == 0 {
		return items, ctx.Err()
	}
	state := moduleSkills{access: access}
	if _, err := state.load(prefs); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(state.home)
	if err != nil {
		return nil, errors.New("cannot open provider home")
	}
	defer root.Close()
	// Verify retained copies against the accepted version while proposals await review.
	current := *l
	current.items = slices.Clone(l.items)
	for i := range current.items {
		current.items[i].State.Pending = nil
	}
	state.desired(ctx, current, false)
	for i := range items {
		if items[i].Key != LocalModule {
			state.installed(ctx, root, &items[i])
		}
	}
	return items, ctx.Err()
}

func (s *moduleSkills) installed(ctx context.Context, root *os.Root, item *ModuleSkill) {
	for _, tool := range config.Providers() {
		dir := path.Join(skillRoot(tool), path.Base(item.Entry.Path))
		wanted := s.wanted[dir]
		i := slices.IndexFunc(wanted, func(next skillInstall) bool {
			return next.receipt.Module == item.Key && next.receipt.Entry == item.Entry.ID
		})
		if i < 0 {
			continue
		}
		readers := skillReaders(tool)
		c := s.inspect(ctx, root, dir)
		switch {
		case len(c.previous) > 0 && !c.remove && len(wanted) == 1 && s.receipts[dir] != wanted[i].receipt:
			item.Stale = append(item.Stale, readers...)
		case c.blocked != "":
			item.Blocked = append(item.Blocked, readers...)
		case len(c.previous) > 0 && s.receipts[dir] == wanted[i].receipt:
			item.Installed = append(item.Installed, readers...)
		}
	}
	item.Installed = slices.DeleteFunc(item.Installed, func(tool string) bool {
		return slices.Contains(item.Stale, tool) || slices.Contains(item.Blocked, tool)
	})
	for _, list := range []*[]string{&item.Installed, &item.Stale, &item.Blocked} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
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
		group, checkErr := p.compare(ctx, item.ID, tool, files)
		if checkErr != nil || slices.ContainsFunc(group, func(c comparison) bool {
			return c.old == nil || !bytes.Equal(c.file.Data, c.old) || !bytes.Equal(c.prior, c.stamp.Data)
		}) {
			continue
		}
		s.Installed = append(s.Installed, tool)
	}
}
