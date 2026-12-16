package cli

import (
	"context"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// PortableBlocked marks a scan-only entry that must not be selected or previewed.
const PortableBlocked = "blocked"

// InspectPortable estimates the result of importing all eligible scan entries.
// The actual selection goes through Prepare again before any write.
func (w Workspace) InspectPortable(
	ctx context.Context,
	items []models.Artifact,
) (map[string]service.PortableDecision, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return nil, err
	}
	estimates := make(map[string]service.PortableDecision, len(items))
	ids := make(map[string]int)
	for _, item := range items {
		ids[item.ID]++
	}
	paths := make(map[string]int)
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d := service.PortableDecision{ID: item.ID, Kind: item.Kind, Source: item.Source, Scope: item.Scope}
		// One sensitive bundle must not prevent review of unrelated files.
		_, err := service.Select([]models.Artifact{item}, []string{item.ID})
		switch {
		case ids[item.ID] > 1:
			d.Action, d.Reason = PortableBlocked, "ambiguous candidate ID"
		case err != nil:
			d.Action, d.Reason = PortableBlocked, err.Error()
		default:
			paths[item.Path]++
			continue
		}
		estimates[item.ID] = d
	}
	var eligible []models.Artifact
	for _, item := range items {
		if _, blocked := estimates[item.ID]; blocked {
			continue
		}
		if paths[item.Path] > 1 {
			estimates[item.ID] = service.PortableDecision{
				ID: item.ID, Kind: item.Kind, Source: item.Source, Scope: item.Scope,
				Action: service.PortableConflict, Reason: "multiple sources use this destination, select only one",
			}
			continue
		}
		eligible = append(eligible, item)
	}
	if len(eligible) == 0 {
		return estimates, ctx.Err()
	}
	o := w.transfer()
	o.inspect = true
	review, err := o.preparePortable(ctx, eligible, nil, nil)
	if err != nil {
		return nil, err
	}
	defer review.Release()
	for _, d := range review.decisions {
		estimates[d.ID] = d
	}
	return estimates, ctx.Err()
}

// PortableDecisions returns the results for the reviewed subset in selection order.
func (r Review) PortableDecisions() []service.PortableDecision {
	return slices.Clone(r.decisions)
}

// FileCount counts planned writes without copying the file payloads.
func (r Review) FileCount() int { return len(r.plan.Paths()) }
