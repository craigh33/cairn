package filesystem

import (
	"errors"
	"os"
)

// ApplyExclusive serializes writes on a bound library. Optional withdrawals
// must take effect first and roll back if the library write fails.
func (p *Plan) ApplyExclusive(backup string, withdrawals *Plan) error {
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
	var writeErr error
	if withdrawals != nil {
		writeErr = withdrawals.ApplyWithReceipts(backup, p)
	} else {
		writeErr = p.applyChanges(root, backup, false)
	}
	if err = root.Remove(lock); err != nil {
		return errors.Join(writeErr, errors.New("check the saved preferences and .cairn-preferences.lock"))
	}
	return writeErr
}
