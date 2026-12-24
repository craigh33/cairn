package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	exportRule        = "export"
	revokeRule        = "revoke"
	reviewPreferences = "project or preferences changed, reopen Project preferences"
)

// PortableRules holds the exact project, local and portable snapshots under review.
type PortableRules struct {
	local             PreferenceReview
	file              dotfiles.PreferenceCopies
	raw               []byte
	checkout, library string
	source            string
}

// Portable loads only the bound project's copies. No copy is imported automatically.
func (r PreferenceReview) Portable(ctx context.Context) (PortableRules, error) {
	return r.portableFrom(ctx, "")
}

func (r PreferenceReview) portableFrom(ctx context.Context, source string) (PortableRules, error) {
	if err := ctx.Err(); err != nil {
		return PortableRules{}, err
	}
	_, w, err := r.currentProject()
	if err != nil {
		return PortableRules{}, err
	}
	p := PortableRules{local: r, source: source}
	if source == "" {
		source = w.Root
	}
	if p.checkout, err = filesystem.DirectoryID(w.Repo); err != nil {
		return PortableRules{}, errors.New("cannot verify project directory")
	}
	if p.library, err = filesystem.DirectoryID(source); err != nil {
		return PortableRules{}, errors.New("cannot verify library directory")
	}
	p.file, p.raw, err = dotfiles.ReadPreferences(filesystem.NewPlan(source), w.Project)
	return p, err
}

// Items returns inert copies of the portable rules.
func (p PortableRules) Items() []service.PortablePreference { return slices.Clone(p.file.Rules) }

// PreferenceTransfer is a preview of one export, private restore or revocation.
type PreferenceTransfer struct {
	before     PortableRules
	action, id string
	copy       service.PortablePreference
	next       service.Preferences
	file       dotfiles.PreferenceCopies
}

// Export previews writing exactly one local rule without private identifiers.
func (p PortableRules) Export(id string) (PreferenceTransfer, error) {
	i := slices.IndexFunc(p.local.Items, func(r service.Preference) bool { return r.ID == id })
	if i < 0 {
		return PreferenceTransfer{}, errors.New("choose a current preference")
	}
	t := PreferenceTransfer{before: p, action: exportRule, id: id, copy: p.local.Items[i].Copy(), file: p.file}
	t.file.Rules = append(p.Items(), t.copy)
	return t, t.file.Check()
}

// Select chooses one portable rule to revoke or restore for private review.
func (p PortableRules) Select(key string, revoke bool) (PreferenceTransfer, error) {
	i := slices.IndexFunc(p.file.Rules, func(r service.PortablePreference) bool { return r.Key(p.file.Project) == key })
	if i < 0 {
		return PreferenceTransfer{}, errors.New("choose a key from cairn preferences portable")
	}
	t := PreferenceTransfer{before: p, action: cmdRestore, id: key, copy: p.file.Rules[i]}
	if revoke {
		t.action = revokeRule
		t.file = p.file
		t.file.Rules = slices.Delete(p.Items(), i, i+1)
		return t, nil
	}
	t.next = p.local.Preferences
	added, err := t.next.RestorePreference(t.copy)
	if err == nil && !added {
		err = errors.New("already in Project preferences, existing approvals unchanged")
	}
	return t, err
}

// Details shows the exact wording and what the decision can change.
func (t PreferenceTransfer) Details() string {
	origin := t.copy.Source
	if t.copy.CorrectedBy != "" {
		origin += " · Corrected by " + t.copy.CorrectedBy
	}
	effect := "Save an inactive copy. Anyone with library access can read it. Check the wording for private details."
	switch t.action {
	case cmdRestore:
		effect = "Save a private suggestion. No agent receives it until you approve recipients."
	case revokeRule:
		effect = "Remove only this library copy.\nGit history, backups, private rules and recipients stay unchanged."
	}
	return fmt.Sprintf(
		"Project · %s\nFrom · %s\nLibrary · %s\n\n%s\n\n%s",
		t.before.file.Project,
		origin,
		t.before.file.Path(),
		t.copy.Text,
		effect,
	)
}

func (t PreferenceTransfer) approval() string {
	p := t.before
	raw, _ := json.Marshal(
		[]any{p.local.binding, p.local.storage, p.local, p.checkout, p.library, p.raw, t.action, t.id, t.copy},
	)
	return string(digest(raw))
}

// Apply rechecks the checkout grant, database, rule list and portable contents.
// A restore only changes the private store. Other decisions only change the library.
func (t PreferenceTransfer) Apply(ctx context.Context, open OpenStore) error {
	p := t.before
	prefs, w, err := p.local.currentProject()
	if err != nil || open == nil {
		return errors.New(reviewPreferences)
	}
	source := w.Root
	if p.source != "" && t.action != cmdRestore {
		return errors.New(reviewPreferences)
	}
	if p.source != "" {
		source = p.source
	}
	plan := filesystem.NewPlan(source)
	if err = plan.BindRoot(); err != nil {
		return err
	}
	defer plan.Release()
	prefs.Config.ReadOnly = t.action != cmdRestore
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	local, err := db.Preferences(ctx, p.local.binding)
	if err != nil || !reflect.DeepEqual(local, p.local.Preferences) {
		return errors.New(reviewPreferences)
	}
	current, err := p.local.portableFrom(ctx, p.source)
	if err != nil || !bytes.Equal(current.raw, p.raw) || p.checkout != current.checkout ||
		p.library != current.library || plan.CheckRoot() != nil {
		return errors.New(reviewPreferences)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if t.action == cmdRestore {
		return db.SavePreferences(ctx, p.local.binding, t.next)
	}
	if err = t.file.Stage(plan, p.raw); err != nil {
		return err
	}
	return plan.ApplyExclusive(filepath.Join(prefs.PrivateDir, "backups"), nil)
}

func (p PortableRules) transfer(action string, args []string) (PreferenceTransfer, error) {
	if action == exportRule {
		revision, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || revision != p.local.Revision {
			return PreferenceTransfer{}, errors.New("review the revision from cairn preferences list")
		}
		return p.Export(args[0])
	}
	return p.Select(args[0], action == revokeRule)
}

// LocalID identifies the selected or newly created rule on the local review screen.
func (t PreferenceTransfer) LocalID() string {
	switch t.action {
	case cmdRestore:
		return t.next.Items[len(t.next.Items)-1].ID
	case exportRule:
		return t.id
	default:
		return ""
	}
}
