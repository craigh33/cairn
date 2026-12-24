package models

import (
	"encoding/hex"
	"errors"
	"strings"
)

// ProjectIdentity pairs a portable project name with a fingerprint of a reviewed Git remote.
type ProjectIdentity struct {
	Project string `json:"project"`
	Remote  string `json:"remote"`
}

func validateProjects(projects []ProjectIdentity) error {
	seen := map[ProjectIdentity]bool{}
	for _, p := range projects {
		if !ValidName(p.Project) || len(p.Remote) != 64 || seen[p] {
			return errors.New("invalid or duplicate project identity")
		}
		if _, err := hex.DecodeString(p.Remote); err != nil || strings.ToLower(p.Remote) != p.Remote {
			return errors.New("invalid project remote fingerprint")
		}
		seen[p] = true
	}
	return nil
}
