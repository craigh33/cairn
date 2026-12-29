package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (p *SourcePlan) updatePin(l *moduleLibrary, prior, next models.Plugin) error {
	opts := p.options
	if opts.Alias == "" || prior.Path != next.Path || len(opts.Modules) != len(prior.Modules) {
		return errors.New("update a pin using the same alias, repository path and every subscribed module")
	}
	if opts.projectSet || opts.Project != "" || opts.Entries != nil || opts.Providers != nil ||
		opts.skillsSet || opts.Skills || opts.ReviewRevisions {
		return errors.New("update a pin separately from changes to scope or access")
	}
	for _, choice := range prior.Modules {
		existing := l.find(prior.ID + "/" + choice.ID)
		if existing != nil && existing.trusted && !existing.resuming &&
			!strings.EqualFold(existing.State.Current.Commit, prior.Ref) {
			return errors.New(
				"resume the configured pin with cairn module resume " + existing.key() + " before updating",
			)
		}
		if existing == nil || existing.State.Paused ||
			existing.Grant.Folder != p.folder || !slices.Contains(opts.Modules, choice.ID) ||
			!existing.resuming && (!existing.trusted || len(existing.State.Pending) > 0) {
			return errors.New(
				"resolve pending changes and verify every subscribed module and folder before updating a pin",
			)
		}
		if override, ok := opts.Selections[choice.ID]; ok && !reflect.DeepEqual(override, choice) {
			return errors.New("keep the existing module choices during a pin update")
		}
	}
	p.PreviousPin = prior.Ref
	return nil
}

func (s *subscription) acceptsBinding(next subscription, previousPin string) bool {
	if s.resuming && (previousPin == "" || !strings.EqualFold(next.Plugin.Ref, s.State.Current.Commit)) {
		return false
	}
	if !s.bound && !s.resuming {
		return false
	}
	if previousPin != "" {
		if !s.trusted && !s.resuming || s.Plugin.Ref != previousPin || !isPin(next.Plugin.Ref) ||
			!reflect.DeepEqual(s.Choice, next.Choice) {
			return false
		}
		next.Plugin.Ref = previousPin
	}
	return s.binding() == next.binding()
}

func validatePinUpdate(snapshot modules.Snapshot, old *subscription, next service.ModuleVersion) error {
	if !snapshot.IsAncestor(old.State.Current.Commit) {
		return errors.New("new pin does not descend from the approved commit")
	}
	for id, entry := range next.Entries {
		if before, ok := old.State.Current.Entries[id]; ok && !service.SamePortablePolicy(before.Entry, entry.Entry) {
			return errors.New("source restrictions changed, review a separate connection")
		}
	}
	return nil
}

// An interrupted publication may have replaced only some grants. The receipt
// binds both possible copies to the same approved row without storing note text.
type pinReceipt struct {
	From     string               `json:"from"`
	To       string               `json:"to"`
	Before   string               `json:"before"`
	After    string               `json:"after"`
	Proofs   map[string][2]string `json:"proofs"`
	manifest *filesystem.Plan
}

func (r pinReceipt) proof(key string, version int64, snapshot string, grant moduleGrant) string {
	return digestJSON([]any{r.From, r.To, r.Before, r.After, key, version, snapshot, grant})
}

// Only a new review of the identical pin can resume. Reads, startup and
// automatic refresh never treat a receipt as access to an untrusted row.
func (l *moduleLibrary) resumePin(prefs config.Settings, opts SourceOptions) {
	if !isPin(opts.Ref) || opts.Alias == "" || len(opts.Modules) == 0 || l.store == "" {
		return
	}
	name := "pin-" + digestJSON([]string{l.storage, l.store, opts.Alias})
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(name, setupFileLimit)
	var r pinReceipt
	if err != nil || !found || json.Unmarshal(data, &r) != nil || !strings.EqualFold(r.To, opts.Ref) || !isPin(r.From) {
		return
	}
	index := slices.IndexFunc(l.manifest.Plugins, func(p models.Plugin) bool { return p.ID == opts.Alias })
	if index < 0 || len(l.manifest.Plugins[index].Modules) != len(r.Proofs) {
		return
	}
	base := digestJSON(l.manifest.Plugins[index])
	if base != r.Before && base != r.After {
		return
	}
	items := slices.Clone(l.items)
	for i := range items {
		s := &items[i]
		if s.Plugin.ID != opts.Alias {
			continue
		}
		proofs := r.Proofs[digestJSON(s.key())]
		if s.Grant.Store != l.store || !slices.Contains(proofs[:], r.proof(s.key(), s.Version, s.snapshot, s.Grant)) ||
			json.Unmarshal([]byte(s.snapshot), &s.State) != nil {
			return
		}
		s.Plugin.Ref, s.resuming = r.From, true
	}
	l.manifest.Plugins[index].Ref = r.From
	l.items = items
}

func (l *moduleLibrary) publishPin(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	records []repository.ModuleRecord,
	grants *filesystem.Plan,
) error {
	name := "pin-" + digestJSON([]string{l.storage, l.store, records[0].Binding})
	first := l.find(records[0].Binding + "/" + records[0].Module)
	if !first.resuming {
		plugin := first.Plugin
		l.pin.Before = digestJSON(plugin)
		plugin.Ref = l.pin.To
		l.pin.After = digestJSON(plugin)
		if err := l.stagePin(prefs, name, records, grants); err != nil {
			return err
		}
		if err := db.SaveModules(ctx, l.storage, records); err != nil {
			return err
		}
	}
	err := l.pin.manifest.ApplyWithReceipts(filepath.Join(prefs.PrivateDir, "backups"), grants)
	if err == nil {
		root, openErr := os.OpenRoot(prefs.PrivateDir)
		if openErr != nil {
			return openErr
		}
		defer root.Close()
		return root.Remove(name)
	}
	if first.resuming {
		return err
	}
	// Restore only the versions saved by this update, even if the request was cancelled.
	for i := range records {
		records[i].Version++
		records[i].Snapshot = records[i].Previous
		records[i].Rollback = true
	}
	const timeout = 5 * time.Second
	rollback, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	return errors.Join(err, db.SaveModules(rollback, l.storage, records))
}

func (l *moduleLibrary) stagePin(
	prefs config.Settings, name string, records []repository.ModuleRecord, grants *filesystem.Plan,
) error {
	previous, _, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(name, setupFileLimit)
	if err != nil {
		return err
	}
	next := make(map[string]moduleGrant)
	for _, file := range grants.Preview() {
		var grant moduleGrant
		if json.Unmarshal(file.Data, &grant) != nil {
			return errors.New("invalid staged module grant")
		}
		next[file.Path] = grant
	}
	for _, row := range records {
		key := row.Binding + "/" + row.Module
		old := l.find(key)
		grant := next[l.grantFile(key)]
		if old == nil || !old.trusted || grant.Store != l.store {
			return errors.New("module changed, review the pin again")
		}
		l.pin.Proofs[digestJSON(key)] = [2]string{
			l.pin.proof(key, row.Version+1, row.Snapshot, old.Grant),
			l.pin.proof(key, row.Version+1, row.Snapshot, grant),
		}
	}
	data, err := json.Marshal(l.pin)
	if err != nil {
		return err
	}
	return filesystem.ReplacePrivate(prefs.PrivateDir, name, data, previous)
}
