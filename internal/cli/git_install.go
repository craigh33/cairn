package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	changed := map[string]string{}
	for _, plugin := range before.References {
		for _, choice := range plugin.Modules {
			sub := subscription{Plugin: plugin, Choice: choice}
			changed[sub.key()] = sub.policy()
		}
	}
	for _, plugin := range after.References {
		for _, choice := range plugin.Modules {
			sub := subscription{Plugin: plugin, Choice: choice}
			if changed[sub.key()] == sub.policy() {
				delete(changed, sub.key())
			} else {
				changed[sub.key()] = sub.policy()
			}
		}
	}
	private := filesystem.NewPlan(prefs.PrivateDir)
	for key := range changed {
		data, _, err := private.Read(out.library.grantFile(key))
		if err != nil {
			return out, err
		}
		out.grants[key] = data
	}
	var err error
	out.Installation, err = backup.PrepareInstall(prefs, before, after)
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
		return i.Apply(ctx)
	}
	keys := slices.Sorted(maps.Keys(i.grants))
	release, err := BeginModuleChange(ctx, prefs, keys...)
	if err != nil {
		return err
	}
	defer release()
	local := filesystem.NewPlan(prefs.PrivateDir)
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
	if err = applyPlan(local); err != nil {
		return err
	}
	return i.Apply(ctx)
}
