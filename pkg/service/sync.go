package service

import (
	"errors"
	"fmt"
	"math"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

// ErrSyncConflict means that automatic refresh would risk losing a private change or altering a restriction.
var ErrSyncConflict = errors.New("memory conflict")

// Reconcile compares a source against its last successful private import.
// A zero current record indicates absence. A nil change without an error
// means that the source and private copy already agree.
func Reconcile(source, current models.Memory, baseline string) (*Change, error) {
	file := models.File{Path: path.Base(source.Path), Data: []byte(source.Content)}
	if name := source.Extensions["native.path"]; name != "" {
		file.Path = path.Base(name)
	}
	if strings.ContainsRune(source.Content, 0) || Sensitive(file) {
		return nil, errors.New("review potentially sensitive or binary text")
	}

	// Native topics have no clock. Use the private clock for comparison,
	// assigning a new revision only after detecting a genuine change.
	native := source.Revision == 0 && source.Updated.IsZero()
	if native {
		source.Revision, source.Updated = current.Revision, current.Updated
		if current.ID == "" {
			source.Revision, source.Updated = 1, time.Now().UTC()
		}
	}
	next, err := Fingerprint(source)
	if err != nil {
		return nil, err
	}
	if current.ID == "" {
		if baseline != "" {
			return nil, fmt.Errorf("%w, deleted locally", ErrSyncConflict)
		}
		return &Change{Memory: source}, nil
	}
	old, err := Fingerprint(current)
	if err != nil {
		return nil, err
	}
	if old == next {
		return nil, nil //nolint:nilnil // Identical snapshots need no pending database change.
	}
	if old != baseline || !sameSyncIdentity(source.Entry, current.Entry) ||
		current.Expiry != nil && !reflect.DeepEqual(source.Expiry, current.Expiry) {
		return nil, ErrSyncConflict
	}
	if native && current.Revision < math.MaxInt64 {
		source.Revision++
		source.Updated = time.Now().UTC()
	}
	if source.Revision <= current.Revision {
		return nil, fmt.Errorf("%w, source revision is not newer", ErrSyncConflict)
	}
	return &Change{Memory: source, Expected: current.Revision}, nil
}

func sameSyncIdentity(source, current models.Entry) bool {
	return source.ID == current.ID && source.Scope == current.Scope && source.Path == current.Path &&
		source.Source == current.Source && slices.Equal(source.Targets, current.Targets) &&
		source.Extensions["native.path"] == current.Extensions["native.path"]
}
