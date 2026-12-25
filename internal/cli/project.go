package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	projectBind     = "bind"
	projectSeparate = "separate"
	projectSkip     = "skip"
	projectUndo     = "undo"
)

type projectChoice struct {
	Checkout string `json:"checkout"`
	Storage  string `json:"storage"`
	Project  string `json:"project,omitempty"`
	Skipped  bool   `json:"skipped,omitempty"`
}

func (w Workspace) projectFile() string {
	return "projects/" + models.StableID("binding", models.Scope{}, w.Repo+"\x00"+w.Root) + ".json"
}

func (w Workspace) localProject(ctx context.Context, prefs config.Settings) (string, error) {
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return "", err
	}
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.projectFile(), setupFileLimit)
	if err != nil || !found {
		return "", err
	}
	var choice projectChoice
	if json.Unmarshal(raw, &choice) != nil {
		return "", errors.New("cannot read the saved project choice")
	}
	if choice.Skipped || choice == (projectChoice{}) {
		return "", nil
	}
	if !models.ValidName(choice.Project) {
		return "", errors.New("invalid saved project name")
	}
	grant, err := w.grantContext(ctx, prefs)
	if err != nil || choice.Checkout != grant.checkout || choice.Storage != grant.storage {
		return "", err
	}
	return choice.Project, nil
}

// ProjectBinding previews one checkout's association without authorising access.
type ProjectBinding struct {
	Action     string   `json:"action"`
	Project    string   `json:"project,omitempty"`
	Suggested  string   `json:"suggested,omitempty"`
	Reason     string   `json:"reason"`
	Access     string   `json:"access,omitempty"`
	Code       string   `json:"approval,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	Matches    []string `json:"matches,omitempty"`
	Bound      bool     `json:"bound"`
	Skipped    bool     `json:"skipped"`
	Portable   bool     `json:"portable"`

	request        string
	local, library *filesystem.Plan
}

// PrepareProjectBinding reviews the nearest checkout and the current library without writing either.
func PrepareProjectBinding(ctx context.Context, action, project string) (ProjectBinding, error) {
	p := ProjectBinding{Action: action, request: project}
	if project != "" && (action != projectBind || !models.ValidName(project)) {
		return p, errors.New("choose a valid project name with bind")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return p, err
	}
	w, err := (Workspace{Root: prefs.Config.Root}).AdoptionScope()
	if err != nil || w.Repo == "" {
		return p, errors.New("open Cairn inside a Git checkout")
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return p, err
	}
	p.local = filesystem.NewPlan(prefs.PrivateDir)
	p.library = filesystem.NewPlan(w.Root)
	if prefs.Machine.Repository == w.Repo {
		w.Project = prefs.Machine.Project
	}
	grant, err := w.grant(prefs)
	if err != nil {
		return p, err
	}
	old, _, err := p.local.ReadLimit(w.projectFile(), setupFileLimit)
	if err != nil {
		return p, err
	}
	var choice projectChoice
	if json.Unmarshal(old, &choice) == nil && choice.Checkout == grant.checkout && choice.Storage == grant.storage {
		p.Skipped = choice.Skipped
		p.Bound = !choice.Skipped && models.ValidName(choice.Project)
	}
	p.Project = w.Project
	if p.Bound {
		p.Project = choice.Project
	}
	current := p.Project
	review, err := p.reviewProject(ctx, w, prefs, grant.checkout)
	if err != nil || action == cmdStatus {
		return p, err
	}
	baselines, err := p.stageChoice(w, grant, old, prefs, current)
	if err != nil {
		return p, err
	}
	changes := p.local.Preview()
	for _, file := range changes {
		before, _ := p.local.Baseline(file.Path)
		baselines = append(baselines, before)
	}
	p.Code = digestJSON([]any{
		w.Repo, grant.checkout, grant.storage, prefs.Machine, prefs.Portable.Providers,
		p, old, review, changes, baselines, p.library.Preview(),
	})[:16]
	return p, ctx.Err()
}

func (p *ProjectBinding) reviewProject(
	ctx context.Context,
	w Workspace,
	prefs config.Settings,
	checkout string,
) (string, error) {
	switch p.Action {
	case projectUndo:
		return "", p.undo(w, prefs)
	case projectSkip:
		if p.Bound {
			return "", errors.New("this checkout already has a confirmed project")
		}
		p.Reason = "Skip suggestions for this checkout. Existing access stays unchanged."
		return "", ctx.Err()
	case cmdStatus, projectBind, projectSeparate:
	default:
		return "", errors.New("choose status, bind, separate, skip or undo")
	}
	if err := profile().CheckPath(w.Root); err != nil {
		return "", err
	}
	m, raw, err := dotfiles.Load(p.library)
	if err != nil {
		return "", err
	}
	root, err := filesystem.DirectoryID(w.Root)
	if err != nil {
		if _, statErr := os.Lstat(w.Root); !os.IsNotExist(statErr) {
			return "", err
		}
	}
	sources, gitErr := gittransport.Remotes(ctx, w.Repo)
	p.match(m, sources)
	if gitErr != nil {
		p.Reason = "Git remotes unavailable. Choose a local project manually."
	}
	if p.Action == cmdStatus && (p.Skipped || p.Bound) {
		p.Portable = p.Bound && p.Project == p.Suggested
		p.Suggested = ""
		if !p.Portable {
			p.Reason = "This choice is local to this checkout."
		}
	}
	switch p.Action {
	case projectBind:
		err = p.bind(m, raw, sources)
	case projectSeparate:
		current := p.Project
		p.Project = "project-" + models.StableID("separate", models.Scope{}, w.Repo+"\x00"+checkout)
		for slices.Contains(p.Candidates, p.Project) || prefs.Machine.Project == p.Project || p.Project == current {
			p.Project = "project-" + models.StableID("separate", models.Scope{}, w.Repo+"\x00"+p.Project)
		}
		p.Reason = "Use a separate project on this machine. Keep the portable project identities unchanged."
	}
	return digestJSON([]any{root, raw, sources}), errors.Join(err, ctx.Err())
}

func (p *ProjectBinding) match(m models.Manifest, sources gittransport.ProjectRemotes) {
	for _, entry := range m.Entries {
		if entry.Scope.Project != "" {
			p.Candidates = append(p.Candidates, entry.Scope.Project)
		}
	}
	for _, link := range m.Projects {
		p.Candidates = append(p.Candidates, link.Project)
		if slices.Contains(sources.Remotes, link.Remote) {
			p.Matches = append(p.Matches, link.Project)
		}
	}
	slices.Sort(p.Candidates)
	p.Candidates = slices.Compact(p.Candidates)
	slices.Sort(p.Matches)
	p.Matches = slices.Compact(p.Matches)
	switch {
	case sources.Ignored:
		p.Reason = "An unsupported or private Git URL cannot identify this project. Choose a local project manually."
	case len(sources.Remotes) == 0:
		p.Reason = "No Git remote configured. Choose a local project manually."
	case len(sources.Remotes) > 1:
		p.Reason = "Multiple Git remotes may include a fork. Choose a local project manually."
	case len(p.Matches) > 1:
		p.Reason = "Several projects share this Git remote. Choose the intended project."
	case len(p.Matches) == 1:
		p.Suggested = p.Matches[0]
		p.Reason = "The Git host and full repository path match a reviewed project."
	default:
		p.Reason = "No reviewed Git remote matches. Check the owner and repository before choosing a project."
	}
}

func (p *ProjectBinding) bind(m models.Manifest, raw []byte, sources gittransport.ProjectRemotes) error {
	p.Project = p.request
	if p.Project == "" {
		p.Project = p.Suggested
	}
	if p.Project == "" {
		return errors.New("choose an explicit project with cairn project bind PROJECT")
	}
	if len(sources.Remotes) != 1 || sources.Ignored {
		return nil
	}
	link := models.ProjectIdentity{Project: p.Project, Remote: sources.Remotes[0]}
	if slices.Contains(m.Projects, link) {
		p.Portable = true
		return nil
	}
	if len(p.Matches) > 0 ||
		slices.ContainsFunc(m.Projects, func(x models.ProjectIdentity) bool { return x.Project == p.Project }) {
		p.Reason = "The project and remote have different recorded associations. Keep this choice local to avoid linking a fork."
		return nil
	}
	m.Projects = append(m.Projects, link)
	if err := m.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	p.Portable = true
	return p.library.Add(models.File{Path: "cairn.json", Data: append(data, '\n')}, raw)
}

func (p *ProjectBinding) stageChoice(
	w Workspace, grant projectGrant, old []byte, prefs config.Settings, current string,
) ([][]byte, error) {
	next := projectChoice{Checkout: grant.checkout, Storage: grant.storage}
	switch p.Action {
	case projectBind, projectSeparate:
		next.Project = p.Project
	case projectSkip:
		next.Skipped = true
	case projectUndo:
		next = projectChoice{}
	}
	data, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	if err = p.local.Add(models.File{Path: w.projectFile(), Data: data}, old); err != nil {
		return nil, err
	}
	resume := current != w.Project && (p.Action == projectUndo || next.Project == w.Project)
	pause := current == w.Project && next.Project != "" && next.Project != w.Project
	if prefs.Machine.Repository != w.Repo || (!resume && !pause) {
		return nil, nil
	}
	raw, _, err := p.local.ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil || !bytes.Equal(raw, grant.access) {
		return [][]byte{raw}, err
	}
	p.Access = "Pause existing access for " + w.Project + "."
	if resume {
		p.Access = "Resume existing access for " + w.Project + "."
	}
	receipts := [][]byte{raw}
	for _, tool := range service.ProjectAgents() {
		mode, _, readErr := p.local.ReadLimit(w.startupFile(tool), setupFileLimit)
		if readErr != nil {
			return nil, readErr
		}
		receipts = append(receipts, mode)
		switch {
		case !slices.Contains(prefs.Portable.Providers, tool):
			continue
		case bytes.Equal(mode, grant.hook(tool, true)):
			p.Access += "\n" + tool + " · capture and startup"
		case bytes.Equal(mode, grant.hook(tool, false)):
			p.Access += "\n" + tool + " · startup"
		default:
			continue
		}
		if token := w.reminderToken(prefs, tool); token != "" {
			receipts = append(receipts, []byte(token))
			p.Access += " and session-end reminders"
		}
	}
	return receipts, nil
}

func (p *ProjectBinding) undo(w Workspace, prefs config.Settings) error {
	if !p.Skipped && !p.Bound {
		return errors.New("no saved project choice for this checkout")
	}
	p.Reason = "Forget this choice on this machine. Portable matches stay available."
	if !p.Bound {
		return nil
	}
	w.Project = p.Project
	grant, err := w.grant(prefs)
	if err != nil {
		return err
	}
	raw, _, err := p.local.ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil || !bytes.Equal(raw, grant.access) {
		return err
	}
	p.Reason += " Turn off this checkout’s project access and startup approvals."
	if err = w.disableStartup(p.local); err != nil {
		return err
	}
	return p.local.Add(models.File{Path: w.accessFile(), Data: []byte("off")}, raw)
}

// Summary explains recognition and the separate access review without exposing a URL or path.
func (p *ProjectBinding) Summary() string {
	lines := []string{"Project · " + p.Project, p.Reason}
	if p.Access != "" {
		lines = append(lines, p.Access)
	}
	switch p.Action {
	case cmdStatus:
		switch {
		case p.Bound:
			lines = append(lines, "Confirmed on this checkout")
		case p.Skipped:
			lines = append(lines, "Suggestions skipped here")
		case p.Suggested != "":
			lines = append(lines, "Suggested · "+p.Suggested)
		case len(p.Matches) > 0:
			lines = append(lines, "Matches · "+strings.Join(p.Matches, ", "))
		}
		if len(p.Candidates) > 0 {
			lines = append(lines, "Available · "+strings.Join(p.Candidates, ", "))
		}
	case projectBind, projectSeparate:
		if p.library != nil && len(p.library.Paths()) > 0 {
			lines = append(lines, "Save the project name and remote fingerprint in .cairn for other machines.")
		}
		if p.Access == "" {
			lines = append(
				lines,
				"No new agent access. Existing approvals stay with their original project and checkout.",
				"Review access separately with cairn setup.",
			)
		}
	}
	return strings.Join(lines, "\n")
}

// Apply checks the choice, checkout, Git configuration and current approvals again.
func (p *ProjectBinding) Apply(ctx context.Context) error {
	if p.Action == cmdStatus || p.Code == "" {
		return errors.New("review a project change first")
	}
	current, err := PrepareProjectBinding(ctx, p.Action, p.request)
	if err != nil || current.Code != p.Code || current.Project != p.Project {
		return errors.New("project or checkout changed, review again")
	}
	if err = applyPlan(current.library); err != nil {
		return err
	}
	return applyPlan(current.local)
}

func projectCommand() *cobra.Command {
	var approval string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "project [status|bind [PROJECT]|separate|skip|undo]",
		Short: "Review this checkout’s project association",
		Args:  cobra.MaximumNArgs(2),
	}
	cmd.Flags().StringVar(&approval, "approve", "", "code from the exact review")
	cmd.Flags().BoolVar(&asJSON, "json", false, "show a redacted review")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		action, project := cmdStatus, ""
		if len(args) > 0 {
			action = args[0]
		}
		if len(args) == 2 {
			project = args[1]
		}
		p, err := PrepareProjectBinding(cmd.Context(), action, project)
		if err == nil && approval != "" {
			p.Code = approval
			err = p.Apply(cmd.Context())
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if asJSON {
			return writeJSON(cmd.OutOrStdout(), p)
		}
		out := p.Summary()
		if approval != "" {
			out = "Saved project choice · " + p.Project
		} else if p.Code != "" {
			out += "\nConfirm with --approve " + p.Code
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), out)
		return err
	}
	return cmd
}
