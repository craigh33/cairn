package agentskills

import (
	"errors"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
)

// VerifyPolicy rechecks restrictions after a portable bundle has been edited.
func VerifyPolicy(item models.Artifact, read func(*models.Artifact) error) error {
	check := models.Artifact{Files: item.Files}
	if err := read(&check); err != nil {
		return err
	}
	if check.Activation != item.Activation || !slices.Equal(check.Targets, item.Targets) {
		return errors.New("skill policy changed, review and reimport the bundle")
	}
	return nil
}
