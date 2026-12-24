package dotfiles

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// RetiredCopy binds cleanup to a managed entry with known contents.
func RetiredCopy(plan *filesystem.Plan, m models.Manifest, marker models.Retirement) (string, string, error) {
	for _, entry := range m.Entries {
		if entry.ID != marker.ID {
			continue
		}
		n, err := ReadNote(plan, entry)
		if err != nil || !service.MatchesRetirement(marker, n) {
			return "", "", errors.New("portable memory differs or is unavailable, review it before retiring")
		}
		if err = checkRetiredPath(m, marker.ID, entry.Path); err != nil {
			return "", "", err
		}
		return entry.Path, fmt.Sprintf("%x", sha256.Sum256([]byte(n.Content))), nil
	}
	return "", "", nil
}

func checkRetiredPath(m models.Manifest, id, path string) error {
	if path == "" {
		return nil
	}
	project, rest, _ := strings.Cut(strings.TrimPrefix(path, "projects/"), "/")
	if !strings.HasPrefix(path, "personal/notes/") && (!strings.HasPrefix(path, "projects/") ||
		!models.ValidName(project) || !strings.HasPrefix(rest, "notes/")) {
		return errors.New("invalid retired note path")
	}
	name := strings.ToLower(path) + "/"
	for _, e := range m.Entries {
		other := strings.ToLower(e.Path) + "/"
		if e.ID != id && (strings.HasPrefix(name, other) || strings.HasPrefix(other, name)) {
			return errors.New("another entry uses the retired note path, review it before cleanup")
		}
	}
	return nil
}

// PublishRetirement publishes the marker before removing an exact managed copy.
// A retry may find the marker already installed, with only file cleanup left.
func PublishRetirement(root, backup string, marker models.Retirement, path, hash string) error {
	dir, err := os.Stat(root)
	if err != nil {
		return err
	}
	plan := filesystem.NewPlan(root)
	m, raw, err := Load(plan)
	if err != nil {
		return err
	}
	idx := slices.IndexFunc(m.Retired, func(r models.Retirement) bool { return r.ID == marker.ID })
	if idx >= 0 && m.Retired[idx].ScopeID != marker.ScopeID {
		return errors.New("retirement scope changed, review again")
	}
	if err = checkRetiredPath(m, marker.ID, path); err != nil {
		return err
	}
	if idx >= 0 && m.Retired[idx].Revision == marker.Revision &&
		slices.Equal(m.Retired[idx].Fingerprints, marker.Fingerprints) {
		return plan.RemoveChecked(path, hash, dir)
	}
	if idx >= 0 {
		prior := m.Retired[idx]
		if marker.Revision < prior.Revision ||
			slices.ContainsFunc(
				prior.Fingerprints,
				func(s string) bool { return !slices.Contains(marker.Fingerprints, s) },
			) {
			return errors.New("portable retirement changed, review again")
		}
		m.Retired[idx] = marker
	} else {
		current, digest, readErr := RetiredCopy(plan, m, marker)
		if readErr != nil || current != path || digest != hash {
			return errors.New("portable memory changed, review it before cleanup")
		}
		m.Entries = slices.DeleteFunc(m.Entries, func(e models.Entry) bool { return e.ID == marker.ID })
		m.Retired = append(m.Retired, marker)
	}
	if err = m.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err = plan.Add(models.File{Path: manifestName, Data: append(data, '\n')}, raw); err != nil {
		return err
	}
	if err = plan.ApplyExisting(backup, dir); err != nil {
		return err
	}
	return plan.RemoveChecked(path, hash, dir)
}
