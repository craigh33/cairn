package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
)

type gitInstall struct {
	*backup.Installation

	library moduleLibrary
	grants  map[string][]byte
}

// Compare selections by module so editing one subscription leaves siblings intact.
func (s *gitState) prepareInstall(prefs config.Settings, before, after backup.Inventory) (gitInstall, error) {
	out := gitInstall{library: moduleLibrary{storage: s.Storage}, grants: map[string][]byte{}}
	prior := map[string]subscription{}
	for _, plugin := range before.References {
		for _, choice := range plugin.Modules {
			sub := subscription{Plugin: plugin, Choice: choice}
			prior[sub.key()] = sub
			out.grants[sub.key()] = nil
		}
	}
	next := map[string]subscription{}
	disables := map[string]string{}
	for _, plugin := range after.References {
		for _, choice := range plugin.Modules {
			sub := subscription{Plugin: plugin, Choice: choice}
			key := sub.key()
			next[key] = sub
			out.grants[key] = nil
			if prior[key].Choice.Enabled && !choice.Enabled {
				disables[plugin.ID] += "cairn module disable " + key + ", then "
			}
		}
	}
	private := filesystem.NewPlan(prefs.PrivateDir)
	for key := range out.grants {
		old, sub := prior[key], next[key]
		if old.policy() == sub.policy() {
			delete(out.grants, key)
			continue
		}
		data, _, err := private.Read(out.library.grantFile(key))
		if err != nil {
			return out, err
		}
		out.grants[key] = data
		plugin := sub.Plugin
		if old.Plugin.Ref != plugin.Ref && isPin(old.Plugin.Ref) && isPin(plugin.Ref) &&
			old.Plugin.Repo == plugin.Repo && old.Plugin.Path == plugin.Path && json.Unmarshal(data, &old.Grant) == nil &&
			old.Grant.Store == s.Store && old.Grant.Binding == old.binding() {
			return out, fmt.Errorf(
				"%s is pinned locally, review and approve %scairn source add with --ref %s and all subscribed modules before retrying Git sync",
				key,
				disables[plugin.ID],
				plugin.Ref,
			)
		}
	}
	var err error
	previous := cmp.Or(s.Journal, &gitReceipt{})
	out.Installation, err = backup.PrepareInstall(prefs, before, after, previous.Removals)
	return out, err
}

func (i *gitInstall) apply(ctx context.Context, prefs config.Settings, incoming []string) error {
	var ids []string
	for _, key := range incoming {
		if id, ok := strings.CutPrefix(key, "entry/"); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		if err := InvalidateDelivery(ctx, prefs, "", ids...); err != nil {
			return err
		}
	}
	if len(i.grants) == 0 {
		return i.Apply(ctx, nil)
	}
	keys := slices.Sorted(maps.Keys(i.grants))
	release, err := BeginModuleChange(ctx, prefs, keys...)
	if err != nil {
		return err
	}
	defer release()
	local := filesystem.NewPlan(prefs.PrivateDir)
	if err = local.BindRoot(); err != nil {
		return err
	}
	defer local.Release()
	for _, key := range keys {
		name := i.library.grantFile(key)
		data, found, issue := local.Read(name)
		if issue != nil || !bytes.Equal(data, i.grants[key]) {
			return errors.New("module approval changed, review Git sync again")
		}
		if !found {
			continue
		}
		var grant moduleGrant
		if json.Unmarshal(data, &grant) != nil {
			return errors.New("cannot verify local module approval")
		}
		// Keep the local binding and private corrections. A restored declaration must not revive old access.
		grant.Policy = ""
		grant.Notes = nil
		if issue = stageModuleGrant(local, name, grant); issue != nil {
			return issue
		}
	}
	return i.Apply(ctx, local)
}
