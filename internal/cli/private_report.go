package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// The terminal and the command use the same selection, including when a conflict
// blocks every write. Only expected review outcomes can become report rows.
func (r NoteReview) decisions(
	selected []models.Artifact,
	reviewErr error,
	keep bool,
) ([]service.PrivateDecision, error) {
	decision := r.plan.Decision
	blocked, conflict := errors.AsType[*service.PrivateImportConflictError](reviewErr)
	switch {
	case conflict:
		decision = blocked.Decision
	case errors.Is(reviewErr, ErrPrivateEditKept):
		return fileDecision(selected, service.PortableUnchanged, ErrPrivateEditKept), nil
	case errors.Is(reviewErr, errReviewedDeletion):
		return fileDecision(selected, service.PortableConflict, errReviewedDeletion), nil
	case errors.Is(reviewErr, errReviewedPath):
		return fileDecision(selected, service.PortableConflict, errReviewedPath), nil
	case reviewErr != nil:
		return nil, reviewErr
	}
	rows := make([]service.PrivateDecision, 0, len(selected))
	for _, item := range selected {
		d := decision(item.ID)
		if d.Action == "" {
			return nil, errors.New("cannot classify the selected note")
		}
		if !conflict && d.Action == service.PortableDuplicate {
			if keep {
				d.Reason += ", keep both"
			} else {
				d.Reason += ", skip this copy"
			}
		}
		rows = append(rows, d)
	}
	return rows, nil
}

func fileDecision(items []models.Artifact, action string, reason error) []service.PrivateDecision {
	d := service.PrivateDecision(service.NewImportDecision(items[0]))
	d.Action, d.Reason = action, reason.Error()
	return []service.PrivateDecision{d}
}

func writePrivateReport(out io.Writer, rows []service.PrivateDecision, json bool) error {
	if json {
		return writeJSON(out, rows)
	}
	for _, d := range rows {
		if _, err := fmt.Fprintln(out, d); err != nil {
			return errors.New("cannot write private import report")
		}
	}
	return nil
}
