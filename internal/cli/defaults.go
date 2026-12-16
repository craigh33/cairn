package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	useDefault    = "use"
	offDefault    = "off"
	editDefault   = "edit"
	removeDefault = "remove"
)

// PersonalRule shows a reusable default and only this checkout's exception and recipients.
type PersonalRule struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Override string   `json:"override,omitempty"`
	Targets  []string `json:"targets,omitempty"`
}

// DefaultReview separates private defaults from the rules in one approved checkout.
type DefaultReview struct {
	Revision  int64          `json:"revision"`
	Project   string         `json:"project,omitempty"`
	Available []string       `json:"available"`
	Items     []PersonalRule `json:"items"`

	catalog          service.Defaults
	projectRules     service.Preferences
	settings         config.Settings
	profile, binding string
	repo             os.FileInfo
}

func defaultsPath(prefs config.Settings) string {
	return "defaults/" + prefs.StorageID() + ".id"
}

// A new home must not inherit another machine's approvals from shared PostgreSQL.
func defaultsProfile(prefs config.Settings) (string, error) {
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return "", err
	}
	key, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(defaultsPath(prefs), setupFileLimit)
	if err != nil || (found && !models.ValidName(string(key))) {
		return "", errors.New("cannot verify local defaults profile")
	}
	return string(key), nil
}

func (w Workspace) defaultBinding() (string, error) {
	directory, err := filesystem.DirectoryID(w.Repo)
	if err != nil {
		return "", err
	}
	return models.StableID("defaults", models.Scope{Project: w.Project}, w.accessFile()+"\x00"+directory), nil
}

func (w Workspace) readDefaults(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
) (service.Defaults, string, error) {
	profile, err := defaultsProfile(prefs)
	if err != nil || profile == "" {
		return service.Defaults{}, "", err
	}
	binding, err := w.defaultBinding()
	if err != nil {
		return service.Defaults{}, "", err
	}
	catalog, err := db.Defaults(ctx, profile)
	return catalog, binding, err
}

func (w Workspace) startupPreferences(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	tool string,
) (string, bool, error) {
	rules, err := db.Preferences(ctx, w.accessFile())
	if err != nil {
		return "", false, err
	}
	catalog, binding, readErr := w.readDefaults(ctx, prefs, db)
	rendered, incomplete := rules.WithDefaults(catalog, binding, tool)
	return rendered, incomplete || readErr != nil, nil
}

// PersonalDefaults reads a private list. Creating a default needs no project grant.
func PersonalDefaults(ctx context.Context, open OpenStore) (DefaultReview, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return DefaultReview{}, err
	}
	if open == nil {
		return DefaultReview{}, errors.New("private storage unavailable")
	}
	r := DefaultReview{settings: prefs, Items: []PersonalRule{}, Available: []string{}}
	r.profile, err = defaultsProfile(prefs)
	if err != nil {
		return DefaultReview{}, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return DefaultReview{}, err
	}
	defer db.DB.Close()
	if r.profile != "" {
		r.catalog, err = db.Defaults(ctx, r.profile)
		if err != nil {
			return DefaultReview{}, err
		}
	}
	if w, e := currentProject(
		prefs,
		"",
	); e == nil && prefs.Machine.Repository == w.Repo &&
		prefs.Machine.Project == w.Project {
		if err = r.loadProject(ctx, prefs, w, db); err != nil {
			return DefaultReview{}, err
		}
	}
	r.Revision = r.catalog.Revision
	for _, item := range r.catalog.Items {
		use := item.Projects[r.binding]
		r.Items = append(
			r.Items,
			PersonalRule{ID: item.ID, Text: item.Text, Override: use.Text, Targets: slices.Clone(use.Targets)},
		)
	}
	return r, nil
}

// Show and allow revocation of saved choices even while startup is disconnected.
func (r *DefaultReview) loadProject(
	ctx context.Context,
	prefs config.Settings,
	w Workspace,
	db *repository.Notes,
) error {
	binding, err := w.defaultBinding()
	if err != nil {
		return err
	}
	r.Project, r.binding = w.Project, binding
	r.repo, err = checkoutInfo(w.Repo)
	if err != nil {
		return errors.New("cannot verify the project directory")
	}
	if w.checkGrant(prefs) == nil {
		r.projectRules, err = db.Preferences(ctx, w.accessFile())
		for _, tool := range service.ProjectAgents() {
			if w.hasStartup(prefs, tool, false) {
				r.Available = append(r.Available, tool)
			}
		}
	}
	return err
}

// DefaultChange previews an exact personal or checkout-only decision.
type DefaultChange struct {
	Summary string
	Code    string

	review DefaultReview
	next   service.Defaults
}

// Plan validates the full choice before showing it. Only use can enable delivery.
func (r *DefaultReview) Plan(action, id, text string, targets []string) (DefaultChange, error) {
	if (action == useDefault || action == offDefault) && r.binding == "" {
		return DefaultChange{}, errors.New("enable project access in Switch agent first")
	}
	next := r.catalog
	if err := next.Change(r.binding, action, id, text, targets); err != nil {
		return DefaultChange{}, err
	}
	for _, tool := range targets {
		if !slices.Contains(r.Available, tool) {
			return DefaultChange{}, errors.New("enable startup for each receiving agent first")
		}
		if _, over := r.projectRules.WithDefaults(next, r.binding, tool); over {
			return DefaultChange{}, errors.New("startup preferences are full, shorten or remove a rule first")
		}
	}
	var previous PersonalRule
	for _, item := range r.Items {
		if item.ID == id {
			previous = item
			break
		}
	}
	text = strings.TrimSpace(text)
	preview := r.summary(previous, action, text, targets)
	// Bind script confirmation to the reviewed inputs, before assigning any new random ID.
	if r.settings.Config.Driver != config.SQLite {
		preview += "\n\nThe configured PostgreSQL server stores your defaults and project choices."
	}
	data, err := json.Marshal(
		[]any{
			r.settings.StorageID(),
			r.profile,
			r.binding,
			r.catalog,
			r.projectRules,
			r.Available,
			action,
			id,
			text,
			targets,
		},
	)
	if err != nil {
		return DefaultChange{}, errors.New("cannot prepare default")
	}
	return DefaultChange{Summary: preview, Code: string(digest(data)), review: *r, next: next}, nil
}

func (r *DefaultReview) summary(item PersonalRule, action, text string, targets []string) string {
	switch action {
	case cmdAdd:
		return "New personal default\n" + text + "\n\nStored privately. Choose a project and agents separately."
	case removeDefault:
		return "Personal default\n" + item.Text + "\n\nRemove from every project, including all local exceptions."
	case editDefault:
		return "Personal default\n" + item.Text + "\n\nNew wording\n" + text + "\n\nClear all project exceptions and approvals. Choose agents again in each project."
	}
	summary := "Project · " + r.Project + "\nPersonal default · " + item.Text
	if len(item.Targets) != 0 {
		summary += "\nCurrent agents · " + strings.Join(item.Targets, ", ")
	}
	if item.Override != "" {
		summary += "\nCurrent exception · " + item.Override
	}
	if action == offDefault {
		return summary + "\n\nStop using this default here and clear its local exception."
	}
	if text == "" {
		text = item.Text
	}
	return fmt.Sprintf(
		"%s\n\nSend to %s at startup\n%s\n\nReplaces recipients and wording here only. %s",
		summary,
		strings.Join(targets, ", "),
		text,
		DeliveryWarning(strings.Join(targets, ", ")),
	)
}

// DeliveryWarning explains what happens to approved startup instructions.
func DeliveryWarning(target string) string {
	warning := "Hosted agents may receive the rule."
	if strings.Contains(target, codexTool) {
		warning += " Codex treats it as a developer instruction."
	}
	if strings.Contains(target, antigravityTool) {
		warning += " Antigravity workspace hooks can run in the CLI and App."
	}
	return warning
}

// Apply checks the local profile, grants and checkout again before saving the revision.
func (p DefaultChange) Apply(ctx context.Context, open OpenStore) error {
	r, err := PersonalDefaults(ctx, open)
	if err != nil {
		return err
	}
	before := p.review
	if r.profile != before.profile || r.binding != before.binding ||
		!reflect.DeepEqual(r.settings, before.settings) || !reflect.DeepEqual(r.catalog, before.catalog) ||
		!reflect.DeepEqual(r.projectRules, before.projectRules) || !slices.Equal(r.Available, before.Available) ||
		(before.repo != nil && !os.SameFile(before.repo, r.repo)) {
		return errors.New("defaults, access or project changed, review again")
	}
	db, err := open(ctx, r.settings.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if r.profile == "" {
		r.profile, err = createDefaultsProfile(r.settings)
		if err != nil {
			return err
		}
	}
	return db.SaveDefaults(ctx, r.profile, p.next)
}

func defaultsCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "defaults", Short: "Manage private defaults and opt in per checkout"}
	for _, spec := range [][2]string{
		{"list", "Show defaults and this checkout's choices"},
		{"add TEXT", "Create a private default without choosing recipients"},
		{"edit ID TEXT", "Replace a default and clear all approvals and exceptions"},
		{"remove ID", "Remove a default from all projects"},
		{"use ID AGENTS [WORDING]", "Set startup agents and optional wording for this checkout"},
		{"off ID", "Turn off a default in this checkout"},
	} {
		words := strings.Fields(spec[0])
		action := words[0]
		cmd := &cobra.Command{Use: spec[0], Short: spec[1], Args: cobra.ExactArgs(len(words) - 1)}
		if action == useDefault {
			cmd.Args = cobra.RangeArgs(2, 3)
		}
		var approval string
		if action != cmdList {
			cmd.Flags().StringVar(&approval, "approve", "", "confirm the exact preview")
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if err := changeDefault(cmd.Context(), open, out, action, approval, args); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(cmd)
	}
	return group
}

func changeDefault(ctx context.Context, open OpenStore, out io.Writer, action, approval string, args []string) error {
	review, err := PersonalDefaults(ctx, open)
	if err != nil {
		return err
	}
	if action == cmdList {
		return writeJSON(out, review)
	}
	id, text := args[0], ""
	var tools []string
	switch action {
	case cmdAdd:
		id, text = "", args[0]
	case editDefault:
		text = args[1]
	case useDefault:
		tools = strings.Split(args[1], ",")
		if len(args) == 3 {
			if strings.TrimSpace(args[2]) == "" {
				return errors.New("enter project wording or omit it to use the default")
			}
			text = args[2]
		}
	}
	plan, err := review.Plan(action, id, text, tools)
	if err != nil {
		return err
	}
	if approval == "" {
		_, err = fmt.Fprintf(out, "%s\n\nRepeat with --approve %s\n", plan.Summary, plan.Code)
		return err
	}
	if approval != plan.Code {
		return errors.New("default or project changed, preview again")
	}
	return plan.Apply(ctx, open)
}
