package filesystem

import (
	"errors"
	"os"
)

// ApplyExclusive serializes competing Cairn writes on a bound library. Check
// the original bytes inside the lock so a stale writer must preview again.
func (p *Plan) ApplyExclusive(backup string) error {
	if p.anchor == nil || len(p.anchor.missing) > 0 {
		return errors.New("review an existing library before saving")
	}
	root, err := p.anchor.open()
	if err != nil {
		return err
	}
	defer root.Close()
	const lock = ".cairn-preferences.lock"
	const private = 0o700
	if err = root.Mkdir(lock, private); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("another preference write may be active, check .cairn-preferences.lock and preview again")
		}
		return errors.New("cannot reserve the library for preference changes")
	}
	writeErr := p.applyChanges(root, backup, false)
	if err = root.Remove(lock); err != nil {
		return errors.Join(writeErr, errors.New("check the saved preferences and .cairn-preferences.lock"))
	}
	return writeErr
}
