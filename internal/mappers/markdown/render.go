package markdown

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// Native verifies the original scope, file type and current activation before rendering.
func Native(
	ctx context.Context,
	item models.Artifact,
	tool, dir, suffix string,
	mode func(string, []byte) (Activation, error),
) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := item.Extensions["native.path"]
	if item.Source.Tool != tool || len(item.Files) != 1 || item.Scope.Validate() != nil || !models.ValidPath(name) ||
		path.Dir(name) != dir ||
		!strings.HasSuffix(name, suffix) {
		return nil, errors.New("cannot preserve native path and scope")
	}
	data := item.Files[0].Data
	activation, err := mode(name, data)
	if err != nil || activation.Mode != item.Activation {
		return nil, errors.New("unverified or changed native activation")
	}
	if activation.Selector != item.Extensions["native.selector"] {
		return nil, errors.New(
			"missing or changed native selector. Review the source and reimport into a fresh checkout",
		)
	}
	kind := models.Guidance
	if activation.Mode != "" {
		kind = models.Conditional
	}
	if item.Kind != kind {
		return nil, errors.New("native activation does not match record kind")
	}
	return []models.File{{Path: name, Data: data}}, nil
}
