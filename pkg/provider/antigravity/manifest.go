package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	native "github.com/craigh33/cairn/internal/models/antigravity"
	"github.com/craigh33/cairn/pkg/models"
)

func ruleNames(plan *filesystem.Plan, scope models.Scope, inv inventory) ([]string, error) {
	base := scope.Directory
	if scope.Project == "" {
		base = personalBase
	}
	names := []string{path.Join(base, "AGENTS.md"), path.Join(base, "GEMINI.md")}
	for _, dir := range locations(scope) {
		root := path.Join(scope.Directory, dir)
		names = append(names, path.Join(root, "AGENTS.md"), path.Join(root, "GEMINI.md"))
		defaults, err := plan.List(path.Join(root, "rules"), ".md")
		if err != nil {
			return nil, err
		}
		names = append(names, defaults...)
	}
	return inv.combine(scope, names), nil
}

const personalBase = ".gemini"
const personalRoot = ".gemini/config"
const rules = "rules"
const skills = "skills"

type inventory struct {
	kind       string
	repository string
	override   string
	priority   []string
	resolved   int
	added      map[models.Scope][]string
	exclude    []string
	visiting   map[string]bool
}

func (p Provider) discover(plan *filesystem.Plan, levels []models.Scope, kind string) (inventory, error) {
	inv := inventory{kind: kind, added: map[models.Scope][]string{}, visiting: map[string]bool{}}
	inv.repository = levels[0].Directory
	if levels[0].Project != "" {
		if err := inv.checkOverrides(plan, p.user); err != nil {
			return inv, err
		}
	}
	for _, level := range levels {
		for _, dir := range locations(level) {
			name := path.Join(level.Directory, dir, kind+".json")
			extra, err := inv.resolve(plan, name, level.Project == "", true)
			if err != nil {
				return inv, err
			}
			inv.added[level] = append(inv.added[level], extra...)
		}
	}
	return inv, nil
}

func (inv *inventory) checkOverrides(plan *filesystem.Plan, user string) error {
	data, exists, err := plan.Read(path.Join(inv.repository, ".gemini/config.json"))
	if err != nil || !exists {
		return err
	}
	var config native.Config
	if json.Unmarshal(data, &config) != nil {
		return errors.New("invalid repository customisation settings")
	}
	if config.Personal == "" {
		return nil
	}
	if !models.ValidName(user) {
		return errors.New("select --antigravity-user to inspect the repository personal folder")
	}
	dir := strings.ReplaceAll(config.Personal, "{user}", user)
	if !safe(dir) || strings.ContainsAny(dir, "{}") {
		return errors.New("unsafe repository personal folder")
	}
	inv.override = path.Join(inv.repository, dir, ".agents")
	manifest := path.Join(inv.override, inv.kind+".json")
	extras, err := inv.resolve(plan, manifest, false, true)
	if err != nil {
		return err
	}
	defaults, err := list(plan, path.Join(inv.override, inv.kind), inv.kind)
	if err != nil {
		return err
	}
	if inv.kind == rules {
		defaults = append(defaults, path.Join(inv.override, "AGENTS.md"), path.Join(inv.override, "GEMINI.md"))
	}
	inv.priority = slices.Concat(defaults, extras)
	return nil
}

func (inv *inventory) personalPaths() []string {
	var result []string
	for _, name := range inv.priority {
		if !matches(inv.exclude, name) && !slices.Contains(result, name) {
			result = append(result, name)
		}
	}
	return result
}

func (inv *inventory) local(plan *filesystem.Plan, base, name string) string {
	file := path.Join(base, name)
	if base != personalRoot && base != inv.repository && !plan.Exists(file) {
		return path.Join(inv.repository, name)
	}
	return file
}

func (inv *inventory) combine(scope models.Scope, defaults []string) []string {
	var names []string
	for _, name := range append(defaults, inv.added[scope]...) {
		if !matches(inv.exclude, name) && !slices.Contains(names, name) && !slices.Contains(inv.priority, name) {
			names = append(names, name)
		}
	}
	return names
}

func matches(filters []string, name string) bool {
	for _, filter := range filters {
		plain := strings.TrimSuffix(name, ".md")
		if filter == name || filter == path.Base(name) || filter == plain || filter == path.Base(plain) ||
			strings.HasSuffix(name, "/"+filter) ||
			strings.HasSuffix(plain, "/"+filter) {
			return true
		}
	}
	return false
}

func (inv *inventory) resolve(plan *filesystem.Plan, file string, personal, optional bool) ([]string, error) {
	const maxDepth = 24
	if inv.visiting[file] || len(inv.visiting) >= maxDepth {
		return nil, errors.New("cyclic or excessive manifest inheritance")
	}
	inv.visiting[file] = true
	defer delete(inv.visiting, file)
	data, exists, err := plan.Read(file)
	if err != nil {
		return nil, err
	}
	if !exists && optional {
		return nil, nil
	}
	const maxManifests = 256
	inv.resolved++
	if inv.resolved > maxManifests {
		return nil, errors.New("too many inherited manifests")
	}
	var manifest native.Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) || !json.Valid(data) || dec.Decode(&manifest) != nil {
		return nil, errors.New("invalid or missing Antigravity manifest")
	}
	inv.exclude = append(inv.exclude, manifest.Exclude...)
	base := path.Dir(path.Dir(file))
	if path.Dir(file) == inv.override {
		base = inv.repository
	}
	if personal {
		base = personalRoot
	}
	names, err := inv.entries(plan, base, manifest.Entries)
	if err != nil {
		return nil, err
	}
	return inv.inherit(plan, manifest.Inherits, base, personal, names)
}

func (inv *inventory) inherit(
	plan *filesystem.Plan,
	parents []native.Location,
	base string,
	personal bool,
	names []string,
) ([]string, error) {
	for _, parent := range parents {
		if personal || !safe(parent.Path) || path.Base(parent.Path) != inv.kind+".json" {
			return nil, errors.New("only local project manifests of the same type may be inherited")
		}
		file := inv.local(plan, base, parent.Path)
		if !slices.Contains(locations(models.Scope{Project: "project"}), path.Base(path.Dir(file))) {
			return nil, errors.New("inheritance requires a project customisation folder")
		}
		extra, err := inv.resolve(plan, file, false, false)
		if err != nil {
			return nil, err
		}
		for _, name := range extra {
			if (parent.Include == nil || matches(parent.Include, name)) && !matches(parent.Exclude, name) {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

func safe(name string) bool {
	if !models.ValidPath(name) || strings.HasPrefix(name, "~") {
		return false
	}
	for segment := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(segment, ".") && segment != ".agents" && segment != ".agent" {
			return false
		}
	}
	return true
}

func (inv *inventory) entries(plan *filesystem.Plan, base string, entries []native.Location) ([]string, error) {
	var result []string
	for _, entry := range entries {
		if !safe(entry.Path) {
			return nil, errors.New("unsafe Antigravity manifest path")
		}
		dir := inv.local(plan, base, entry.Path)
		names, err := expand(plan, dir, inv.kind, entry.Include)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if !matches(entry.Exclude, name) {
				result = append(result, name)
			}
		}
	}
	return result, nil
}

func expand(plan *filesystem.Plan, dir, kind string, only []string) ([]string, error) {
	if only == nil {
		return list(plan, dir, kind)
	}
	var names []string
	for _, name := range only {
		if !safe(name) {
			return nil, errors.New("unsafe manifest filter")
		}
		if kind == rules && !strings.HasSuffix(name, ".md") {
			name += ".md"
		}
		file := path.Join(dir, name)
		check := file
		if kind == skills {
			check = path.Join(file, "SKILL.md")
		}
		if plan.Exists(check) {
			names = append(names, file)
		}
	}
	return names, nil
}

func list(plan *filesystem.Plan, dir, kind string) ([]string, error) {
	if kind == rules {
		if strings.HasSuffix(dir, ".md") {
			if !plan.Exists(dir) {
				return nil, nil
			}
			return []string{dir}, nil
		}
		return plan.List(dir, ".md")
	}
	if !plan.Exists(dir) {
		return nil, nil
	}
	if plan.Exists(path.Join(dir, "SKILL.md")) {
		return []string{dir}, nil
	}
	dirs, err := plan.Directories(dir)
	if err != nil {
		return nil, err
	}
	var result []string
	for _, name := range dirs {
		if plan.Exists(path.Join(name, "SKILL.md")) {
			result = append(result, name)
		}
	}
	return result, nil
}
