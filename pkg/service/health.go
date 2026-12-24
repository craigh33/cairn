package service

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

// Kinds of library findings. None imply a change to a note or its scope.
const (
	HealthDuplicate = "duplicate"
	HealthConflict  = "conflict"
	HealthStale     = "stale"
)

// MemoryFinding identifies the notes behind a local, explainable check.
type MemoryFinding struct {
	Kind, Reason string
	IDs          []string
}

// CheckMemories groups exact duplicates, possible preference conflicts and
// explicit review dates. Callers supply unique, module-qualified IDs.
func CheckMemories(notes []models.Memory, today time.Time) []MemoryFinding {
	type key struct {
		scope models.Scope
		text  string
	}
	type copies struct {
		entry models.Entry
		ids   []string
	}
	groups := map[key][]*copies{}
	var ordered []*copies
	var stale []MemoryFinding
	review := regexp.MustCompile(`(?im)^review (?:by|date):[ \t]*(\d{4}-\d{2}-\d{2})[ \t]*\r?$`)
	for _, n := range notes {
		k := key{n.Scope, n.Content}
		at := slices.IndexFunc(groups[k], func(g *copies) bool { return sameRestrictions(g.entry, n.Entry) })
		if at < 0 {
			group := &copies{n.Entry, []string{n.ID}}
			groups[k] = append(groups[k], group)
			ordered = append(ordered, group)
		} else {
			group := groups[k][at]
			group.ids = append(group.ids, n.ID)
		}
		if m := review.FindStringSubmatch(n.Content); m != nil {
			if due, err := time.Parse(time.DateOnly, m[1]); err == nil && !due.After(today.UTC()) {
				stale = append(stale, MemoryFinding{HealthStale, "Review due " + m[1], []string{n.ID}})
			}
		}
	}
	var findings []MemoryFinding
	for _, group := range ordered {
		if len(group.ids) > 1 {
			findings = append(
				findings,
				MemoryFinding{HealthDuplicate, "Identical text, scope and restrictions", group.ids},
			)
		}
	}
	return slices.Concat(findings, preferenceConflicts(notes), stale)
}

func preferenceConflicts(notes []models.Memory) []MemoryFinding {
	// A short, explicit preference supplies both a key and a value. Two
	// unrelated instructions that start with "prefer" do not share a key.
	assignment := regexp.MustCompile(`^preference: ([a-z0-9_. -]+?) *[=:] *(.+)$`)
	prefer := regexp.MustCompile(`^(?:i |we )?prefer (.+?) for ([a-z0-9_. -]+)$`)
	standingRule := regexp.MustCompile(`^(always|never) (.+)$`)
	type preference struct {
		entry models.Entry
		value string
	}
	byKey := map[string][]preference{}
	var result []MemoryFinding
	for _, n := range notes {
		text := strings.TrimSpace(n.Content)
		if len(text) > maxPreferenceBytes || strings.ContainsAny(text, "\r\n?!;") {
			continue
		}
		text = strings.ToLower(strings.TrimSuffix(strings.Join(strings.Fields(text), " "), "."))
		var key, value string
		if m := assignment.FindStringSubmatch(text); m != nil {
			key, value = m[1], m[2]
		} else if m = prefer.FindStringSubmatch(text); m != nil {
			key, value = m[2], m[1]
		} else if m = standingRule.FindStringSubmatch(text); m != nil {
			key, value = "rule/"+m[2], m[1]
		} else {
			continue
		}
		for _, other := range byKey[key] {
			if other.value == value || !overlap(other.entry, n.Entry) {
				continue
			}
			reason := "Different values for the same preference"
			if other.entry.Scope != n.Scope {
				reason = "Different values in overlapping scopes. This may be a project override."
			}
			result = append(result, MemoryFinding{HealthConflict, reason, []string{other.entry.ID, n.ID}})
		}
		byKey[key] = append(byKey[key], preference{n.Entry, value})
	}
	return result
}

func overlap(a, b models.Entry) bool {
	left, right := a.Scope, b.Scope
	if left.Project != "" && right.Project != "" && left.Project != right.Project {
		return false
	}
	if left.Directory != "" && right.Directory != "" &&
		!strings.HasPrefix(left.Directory+"/", right.Directory+"/") &&
		!strings.HasPrefix(right.Directory+"/", left.Directory+"/") {
		return false
	}
	return len(a.Targets) == 0 || len(b.Targets) == 0 ||
		slices.ContainsFunc(a.Targets, func(tool string) bool { return slices.Contains(b.Targets, tool) })
}
