package cli

import (
	"errors"
	"os"
	"path"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Publish a complete profile ID exactly once. Concurrent first saves must
// contend for the same local file before either writes its catalog to SQL.
func createDefaultsProfile(prefs config.Settings) (string, error) {
	const private = 0o700
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(prefs.PrivateDir, private); err != nil {
		return "", errors.New("cannot prepare private defaults storage")
	}
	root, err := os.OpenRoot(prefs.PrivateDir)
	if err != nil {
		return "", errors.New("cannot open private defaults storage")
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil {
		return "", errors.New("cannot identify private defaults storage")
	}
	name := defaultsPath(prefs)
	if err = root.Mkdir(path.Dir(name), private); err != nil && !errors.Is(err, os.ErrExist) {
		return "", errors.New("cannot create private defaults directory")
	}

	profile := models.StableID("defaults", models.Scope{}, uuid.NewString())
	plan := filesystem.NewPlan(prefs.PrivateDir)
	if err = plan.Add(models.File{Path: name, Data: []byte(profile)}, nil); err != nil {
		return "", errors.New("cannot reserve defaults profile, review again")
	}
	// ApplyExisting installs new files with an exclusive link, so a racing
	// writer can never replace the winning profile after checking the path.
	if err = plan.ApplyExisting("", info); err != nil {
		return "", errors.New("cannot reserve defaults profile, review again")
	}
	return profile, nil
}
