package backup

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

// Exchange holds one validated remote snapshot and its isolated index until Close.
type Exchange struct {
	Remote      Inventory
	Preferences config.Preferences
	Tips        Tips
	repo        *checkout
	commit      string
}

// OpenExchange reads the selected branch, using the base only on first setup.
func OpenExchange(ctx context.Context, binding Binding, established bool) (*Exchange, error) {
	binding.Published = ""
	g, err := openCheckout(ctx, binding, forSync)
	if err != nil {
		return nil, err
	}
	exchange := &Exchange{repo: g, Tips: g.tips}
	if established && (g.tips.Head == "" || !g.owned[manifestName]) {
		g.close()
		return nil, errors.New("sync branch or library missing, review your repository before reconnecting")
	}
	if g.owned[manifestName] {
		exchange.Remote, exchange.Preferences, err = g.inventory(ctx)
		if err != nil {
			g.close()
			return nil, err
		}
	}
	return exchange, nil
}

// Close releases the bare scratch repository.
func (e *Exchange) Close() { e.repo.close() }

// Includes checks the history of the original tip after an interrupted push.
func (e *Exchange) Includes(ctx context.Context, commit string) bool {
	if e.Tips.Head == "" || len(commit) != len(e.Tips.Head) ||
		strings.Trim(commit, "0123456789abcdef") != "" {
		return false
	}
	g := e.repo
	if err := g.reviewAddress(ctx); err != nil {
		return false
	}
	if _, err := g.git(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules",
		"--no-auto-maintenance", "--unshallow", "--", g.address, heads+g.binding.Branch); err != nil {
		return false
	}
	_, err := g.git(ctx, "merge-base", "--is-ancestor", commit, e.Tips.Head)
	return err == nil
}

// Descriptions summarises checked portable revisions without note text or host paths.
func (i *Inventory) Descriptions() map[string]string {
	labels := make(map[string]string)
	var m models.Manifest
	for _, f := range i.Files {
		switch f.Path {
		case config.PreferencesFile:
			labels["settings"] = strings.Join(strings.Fields(string(f.Data)), " ")
		case manifestName:
			if json.Unmarshal(f.Data, &m) != nil || m.Validate() != nil {
				return nil
			}
		}
	}
	for _, e := range m.Entries {
		labels["entry/"+e.ID] = fmt.Sprintf(
			"%s r%d · %s/%s · %s · %s",
			e.Kind,
			e.Revision,
			e.Source.Tool,
			e.Source.Format,
			cmp.Or(e.Scope.Project, "personal"),
			cmp.Or(strings.Join(e.Targets, ", "), "local policy"),
		)
		if e.Scope.Directory != "" {
			labels["entry/"+e.ID] += fmt.Sprintf(" · directory %q", e.Scope.Directory)
		}
		if e.Activation != "" {
			labels["entry/"+e.ID] += fmt.Sprintf(" · activation %q", e.Activation)
		}
		if e.Expiry != nil {
			labels["entry/"+e.ID] += " · expires " + cmp.Or(
				e.Expiry.At,
				e.Expiry.Release,
				e.Expiry.Branch+" into "+e.Expiry.Target,
			)
		}
	}
	for _, r := range m.Retired {
		labels["entry/"+r.ID] = fmt.Sprintf("retired r%d", r.Revision)
	}
	for _, identity := range m.Projects {
		key := "project/" + identity.Project
		labels[key] = strings.TrimSpace(labels[key] + " " + identity.Remote[:12])
	}
	for _, ref := range m.Plugins {
		var msg strings.Builder
		fmt.Fprintf(&msg, "%s @ %s · %s", ref.Repo, cmp.Or(ref.Ref, "default"), cmp.Or(ref.Path, "root"))
		for _, selection := range ref.Modules {
			fmt.Fprintf(
				&msg,
				" · %s · enabled %t · %s · project %s · entries %s · skills %t",
				selection.ID,
				selection.Enabled,
				cmp.Or(strings.Join(selection.Providers, ", "), "private"),
				cmp.Or(
					selection.Project,
					"all",
				),
				cmp.Or(strings.Join(selection.Entries, ", "), "all"),
				selection.Skills,
			)
		}
		labels["module/"+ref.ID] = msg.String()
	}
	return labels
}

// ItemFiles selects only the metadata and files belonging to one review key.
func (i *Inventory) ItemFiles(key string) (map[string]models.File, error) {
	t, err := splitInventory(*i)
	if err != nil {
		return nil, err
	}
	item, ok := t.items[key]
	if !ok {
		return map[string]models.File{}, nil
	}
	files := map[string]models.File{}
	for _, f := range item.files {
		files[f.Path] = f
	}
	if key != "settings" {
		var record any
		switch {
		case item.entry != nil:
			record = item.entry
		case item.module != nil:
			record = item.module
		case item.retired != nil:
			record = item.retired
		case len(item.projects) > 0:
			record = item.projects
		default:
			return nil, errors.New("unknown Git review item")
		}
		data, e := json.MarshalIndent(record, "", "  ")
		if e != nil {
			return nil, e
		}
		files[manifestName] = models.File{Path: manifestName, Data: append(data, '\n')}
	}
	return files, nil
}

// Stage prepares a child of this exact tip without publishing it.
func (e *Exchange) Stage(ctx context.Context, proposal Inventory) (string, error) {
	e.commit = e.repo.tips.Head
	if e.commit != "" && e.Remote.Digest() == proposal.Digest() {
		return e.commit, nil
	}
	p, files, err := e.repo.plan(ctx, proposal)
	if err != nil {
		return "", err
	}
	if !p.Empty() || e.commit == "" {
		e.commit, err = e.repo.commit(ctx, p.BackupChanges, files)
	}
	return e.commit, err
}

// Check rejects either branch moving while the library was being reviewed.
func (e *Exchange) Check(ctx context.Context) error {
	current, err := e.repo.lookup(ctx)
	if err != nil || current != e.repo.tips {
		return errors.New("sync repository changed, review again")
	}
	return nil
}

// Send rechecks local consent after the remote lookup, before a fast-forward push.
func (e *Exchange) Send(ctx context.Context, verify func() error) error {
	if e.commit == "" || verify == nil {
		return errors.New("stage the sync revision first")
	}
	if e.commit == e.repo.tips.Head {
		if err := e.Check(ctx); err != nil {
			return err
		}
		return verify()
	}
	_, err := e.repo.send(ctx, e.commit, verify)
	return err
}
