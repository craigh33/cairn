package models

import (
	"strings"
	"time"
)

// Expiry is a portable condition. Checkout evidence and approvals stay local.
type Expiry struct {
	Generation string `json:"generation,omitempty"`
	At         string `json:"at,omitempty"`
	Release    string `json:"release,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Target     string `json:"target,omitempty"`
}

// Valid accepts one absolute date or a named Git event in a project.
func (e Expiry) Valid(project string) bool {
	if e.Generation != "" && !ValidName(e.Generation) {
		return false
	}
	if e.At != "" {
		_, err := time.Parse(time.RFC3339Nano, e.At)
		if err != nil || len(e.At) > len("2006-01-02T15:04:05.999999999-07:00") ||
			e.Release != "" || e.Branch != "" || e.Target != "" {
			return false
		}
		zone := e.At[len(e.At)-len("-07:00"):]
		return strings.HasSuffix(zone, "Z") || zone[1:3] <= "23" && zone[4:] <= "59"
	}
	return project != "" && e.Git()
}

// Git reports whether the condition specifies a single named Git event.
func (e Expiry) Git() bool {
	if e.At != "" {
		return false
	}
	for _, name := range []string{e.Release, e.Branch, e.Target} {
		if !ValidRef(name) || strings.HasPrefix(name, "refs/") || name == "HEAD" {
			return false
		}
	}
	if e.Release != "" {
		return e.Branch == "" && e.Target == ""
	}
	return e.Branch != "" && e.Target != "" && e.Branch != e.Target
}

// Due reports whether the absolute end instant has arrived.
func (e Expiry) Due(now time.Time) bool {
	end, err := time.Parse(time.RFC3339Nano, e.At)
	return err == nil && !now.Before(end)
}

// SameDeadline compares absolute instants without granting a new expiry generation.
func (e *Expiry) SameDeadline(other *Expiry) bool {
	if e == nil || other == nil {
		return false
	}
	a, err := time.Parse(time.RFC3339Nano, e.At)
	if err != nil {
		return false
	}
	b, err := time.Parse(time.RFC3339Nano, other.At)
	return err == nil && a.Equal(b)
}

// Allows reports whether an incoming condition keeps this restriction or
// shortens its absolute deadline. A nil condition would remove the restriction.
func (e Expiry) Allows(incoming *Expiry) bool {
	if incoming == nil {
		return false
	}
	if e == *incoming {
		return true
	}
	next, err := time.Parse(time.RFC3339Nano, incoming.At)
	if err != nil {
		return false
	}
	prior, err := time.Parse(time.RFC3339Nano, e.At)
	return err == nil && next.Before(prior)
}
