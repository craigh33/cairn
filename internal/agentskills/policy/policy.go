// Package policy checks native invocation restrictions in portable skills.
package policy

import (
	"errors"
	"slices"

	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/internal/mappers/cursor"
	"github.com/craigh33/cairn/pkg/models"
)

// VerifySource checks that edited files still match the recorded native policy.
func VerifySource(item models.Artifact) error {
	check := models.Artifact{Files: item.Files}
	var err error
	switch item.Source.Tool {
	case "claude":
		err = claude.ApplyPolicy(&check)
	case "codex":
		// Profile overrides are absent from the bundle. Keep disabled skills inert.
		if item.Activation == "disabled" {
			return nil
		}
		err = codex.ApplyPolicy(&check)
	case "cursor":
		err = cursor.Policy(&check)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	if check.Activation != item.Activation || !slices.Equal(check.Targets, item.Targets) {
		return errors.New("skill policy changed, review and reimport the bundle")
	}
	return nil
}

// Unrestricted checks both native formats before installation, even for a generic source.
func Unrestricted(files []models.File) bool {
	check := models.Artifact{Files: files}
	return claude.ApplyPolicy(&check) == nil && codex.ApplyPolicy(&check) == nil &&
		check.Activation == "" && len(check.Targets) == 0 && len(check.Warnings) == 0
}
