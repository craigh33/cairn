package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Use an explicit allowlist so paths, contents, history and fingerprints stay private.
type privateDecision struct {
	ID     string      `json:"id"`
	Kind   models.Kind `json:"kind"`
	Action string      `json:"action"`
	Reason string      `json:"reason"`
}

// The terminal and the command use the same selection, including when a conflict
// blocks every write. Only expected review outcomes can become report rows.
func (r NoteReview) decisions(selected []models.Artifact, reviewErr error, keep bool) ([]privateDecision, error) {
	status := r.plan.Status
	blocked, conflict := errors.AsType[*service.PrivateImportConflictError](reviewErr)
	switch {
	case conflict:
		status = blocked.Status
	case errors.Is(reviewErr, ErrPrivateEditKept):
		return fileDecision(selected, service.PortableUnchanged, ErrPrivateEditKept), nil
	case errors.Is(reviewErr, errReviewedDeletion):
		return fileDecision(selected, service.PortableConflict, errReviewedDeletion), nil
	case errors.Is(reviewErr, errReviewedPath):
		return fileDecision(selected, service.PortableConflict, errReviewedPath), nil
	case reviewErr != nil:
		return nil, reviewErr
	}
	rows := make([]privateDecision, 0, len(selected))
	for _, item := range selected {
		d := privateDecision{ID: item.ID, Kind: item.Kind}
		switch status(item.ID) {
		case service.NoteNew:
			d.Action, d.Reason = service.PortableNew, "new private note"
		case service.NoteDuplicate:
			d.Action, d.Reason = service.PortableDuplicate, "same text and restrictions in this scope or selection"
			if keep {
				d.Reason += ", keep both"
			} else {
				d.Reason += ", skip this copy"
			}
		case service.NoteUnchanged:
			d.Action, d.Reason = service.PortableUnchanged, "already in private memories"
		case service.NoteConflict:
			d.Action, d.Reason = service.PortableConflict, "a private note or its destination differs"
		case service.NoteBlocked:
			return nil, errors.New("cannot import a blocked note")
		default:
			return nil, errors.New("cannot classify the selected note")
		}
		if conflict && (d.Action == service.PortableNew || d.Action == service.PortableDuplicate) {
			d.Reason = "pending conflict review"
		}
		rows = append(rows, d)
	}
	return rows, nil
}

func fileDecision(items []models.Artifact, action string, reason error) []privateDecision {
	return []privateDecision{{ID: items[0].ID, Kind: items[0].Kind, Action: action, Reason: reason.Error()}}
}

func writePrivateReport(out io.Writer, rows []privateDecision, json bool) error {
	if json {
		return writeJSON(out, rows)
	}
	for _, d := range rows {
		if _, err := fmt.Fprintf(out, "%s  %s  %s  %s\n", d.ID, d.Kind, d.Action, d.Reason); err != nil {
			return errors.New("cannot write private import report")
		}
	}
	return nil
}
