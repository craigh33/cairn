package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
)

// ExpiryStatus describes a temporary note and whether an agent may still receive it.
type ExpiryStatus struct {
	Expired    bool   `json:"expired"`
	Unresolved bool   `json:"unresolved"`
	Withheld   bool   `json:"withheld"`
	Reason     string `json:"reason"`
}

type expiryBinding struct {
	Repository string                `json:"repository"`
	Storage    string                `json:"storage"`
	Pin        gittransport.Evidence `json:"pin"`
}

type expiryProbe struct {
	binding   expiryBinding
	condition models.Expiry
}

func activeMemories(ctx context.Context, prefs config.Settings, notes []models.Memory) []models.Memory {
	status := MemoryExpiries(ctx, prefs, notes)
	if len(status) == 0 {
		return notes
	}
	return slices.DeleteFunc(slices.Clone(notes), func(n models.Memory) bool { return status[n.ID].Withheld })
}

func expiryPath(n models.Memory) string {
	return "expiry/" + digestJSON([]any{n.ID, n.Scope, n.Source, n.Expiry})
}

func expiryStorage(prefs config.Settings) (string, error) {
	storage, err := syncStorage(prefs)
	if err != nil || prefs.Config.Driver != config.SQLite {
		return storage, err
	}
	file, err := filesystem.FileID(prefs.Config.Database)
	return digestJSON([]string{storage, file}), err
}

// MemoryExpiries checks an entire batch using one bounded local Git budget.
// Read-only previews leave the expiry record untouched. A confirmed expiry
// survives later clock changes and missing Git evidence.
func MemoryExpiries(ctx context.Context, prefs config.Settings, notes []models.Memory) map[string]ExpiryStatus {
	const budget = 350 * time.Millisecond
	probe, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	results := make(map[string]ExpiryStatus)
	checks := make(map[expiryProbe]ExpiryStatus)
	for _, n := range notes {
		if n.Expiry == nil {
			continue
		}
		results[n.ID] = memoryExpiry(probe, prefs, n, checks)
	}
	return results
}

func memoryExpiry(
	ctx context.Context,
	prefs config.Settings,
	n models.Memory,
	checks map[expiryProbe]ExpiryStatus,
) ExpiryStatus {
	unavailable := ExpiryStatus{
		Unresolved: true,
		Withheld:   true,
		Reason:     "Unresolved · cannot verify private expiry state",
	}
	if prefs.PrivateDir == "" || checkPrivateState(prefs.PrivateDir) != nil || !n.Expiry.Valid(n.Scope.Project) {
		return unavailable
	}
	plan := filesystem.NewPlan(prefs.PrivateDir)
	base := expiryPath(n)
	_, expired, err := plan.ReadLimit(base+".ended", setupFileLimit)
	if err != nil {
		return unavailable
	}
	status := ExpiryStatus{Reason: "Active until " + n.Expiry.At}
	if !expired && n.Expiry.At == "" {
		data, found, readErr := plan.ReadLimit(base+".json", setupFileLimit)
		var binding expiryBinding
		if readErr != nil || !found || json.Unmarshal(data, &binding) != nil || binding.Pin.Checkout == "" {
			return ExpiryStatus{
				Unresolved: true,
				Withheld:   true,
				Reason:     "Unresolved · review this project's checkout on this machine",
			}
		}
		event := *n.Expiry
		event.Generation = ""
		key := expiryProbe{binding, event}
		var seen bool
		if status, seen = checks[key]; !seen {
			status = binding.observe(ctx, prefs, n.Scope.Project, event)
			checks[key] = status
		}
	}
	if expired || status.Expired || n.Expiry.Due(time.Now()) {
		if !expired && !prefs.Config.ReadOnly {
			if err = plan.Add(
				models.File{Path: base + ".ended", Data: []byte("expired\n")},
				nil,
			); err != nil ||
				plan.Apply("") != nil {
				return unavailable
			}
		}
		return ExpiryStatus{Expired: true, Withheld: true, Reason: "Expired · review in Archive"}
	}
	return status
}

func (b *expiryBinding) observe(
	ctx context.Context,
	prefs config.Settings,
	project string,
	event models.Expiry,
) ExpiryStatus {
	unverified := ExpiryStatus{Unresolved: true, Withheld: true, Reason: "Unresolved · checkout unavailable or changed"}
	storage, err := expiryStorage(prefs)
	if err != nil || b.Storage != storage || b.Repository == "" {
		return unverified
	}
	w, err := (Workspace{Repo: b.Repository, Project: project, Root: prefs.Config.Root}).AdoptionScope()
	if err != nil {
		return unverified
	}
	evidence, confirmed, err := gittransport.Observe(ctx, w.Repo, event, b.Pin)
	if evidence.Checkout == "" || ctx.Err() != nil {
		return unverified
	}
	if b.Pin.Checkout == "" {
		b.Pin = evidence
	}
	if err != nil {
		return ExpiryStatus{Unresolved: true, Reason: "Unresolved · local Git history does not confirm this event"}
	}
	if confirmed {
		return ExpiryStatus{Expired: true, Withheld: true, Reason: "Expired · local Git event confirmed"}
	}
	return ExpiryStatus{Reason: "Active · branch not yet merged"}
}

func (b *expiryBinding) save(prefs config.Settings, n models.Memory, previous []byte) error {
	data, err := json.Marshal(b)
	if err != nil || checkPrivateState(prefs.PrivateDir) != nil {
		return errors.New("cannot verify private expiry state")
	}
	plan := filesystem.NewPlan(prefs.PrivateDir)
	if err = plan.Add(models.File{Path: expiryPath(n) + ".json", Data: data}, previous); err != nil {
		return err
	}
	return plan.Apply(filepath.Join(prefs.PrivateDir, "backups"))
}
