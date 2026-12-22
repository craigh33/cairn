package service

import (
	"errors"
	"slices"
)

// BackupChanges lists the portable paths affected by a reviewed direct push.
type BackupChanges struct {
	Added   []string `json:"added"`
	Changed []string `json:"changed"`
	Removed []string `json:"removed"`
}

// CompareBackup uses fingerprints that include file modes. A remote file not
// owned by the old manifest stays outside the backup, even if its bytes match.
func CompareBackup(remote, local map[string]string, owned map[string]bool) (BackupChanges, error) {
	var changes BackupChanges
	for name, hash := range local {
		current, found := remote[name]
		switch {
		case !found:
			changes.Added = append(changes.Added, name)
		case !owned[name]:
			return BackupChanges{}, errors.New("backup collides with an unrelated file, review the working branch")
		case current != hash:
			changes.Changed = append(changes.Changed, name)
		}
	}
	for name := range remote {
		if _, keep := local[name]; !keep && owned[name] {
			changes.Removed = append(changes.Removed, name)
		}
	}
	slices.Sort(changes.Added)
	slices.Sort(changes.Changed)
	slices.Sort(changes.Removed)
	return changes, nil
}

// Empty reports whether repeating the backup requires no new commit.
func (d BackupChanges) Empty() bool { return len(d.Added)+len(d.Changed)+len(d.Removed) == 0 }

// CheckApproval requires the exact reviewed version, including explicit consent for removals.
func (d BackupChanges) CheckApproval(current, approved string, remove bool) error {
	if current == "" || current != approved {
		return errors.New("backup changed, preview again with cairn repo push --dry-run")
	}
	if len(d.Removed) > 0 && !remove {
		return errors.New("review removals and confirm them with --allow-delete")
	}
	return nil
}
