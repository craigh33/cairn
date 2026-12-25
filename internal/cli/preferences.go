package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/service"
)

const capture = "capture"
const replacePreference = "replace"

func (w Workspace) hasStartup(prefs config.Settings, tool string, requireCapture bool) bool {
	return w.hasStartupContext(context.Background(), prefs, tool, requireCapture)
}

func (w Workspace) hasStartupContext(
	ctx context.Context,
	prefs config.Settings,
	tool string,
	requireCapture bool,
) bool {
	if !slices.Contains(service.ProjectAgents(), tool) || !slices.Contains(prefs.Portable.Providers, tool) {
		return false
	}
	grant, err := w.grantContext(ctx, prefs)
	if err != nil {
		return false
	}
	raw, ok, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.startupFile(tool), setupFileLimit)
	return err == nil && ok &&
		(bytes.Equal(raw, grant.hook(tool, true)) || (!requireCapture && bytes.Equal(raw, grant.hook(tool, false))))
}

func readHook(input io.Reader, event any) bool {
	const maxEvent = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(input, maxEvent+1))
	return err == nil && len(data) <= maxEvent && utf8.Valid(data) && json.Unmarshal(data, event) == nil
}

func submittedPreference(input io.Reader) string {
	var event struct {
		Event  string `json:"hook_event_name"`
		CWD    string `json:"cwd"`
		Prompt string `json:"prompt"`
	}
	if !readHook(input, &event) || event.Event != "UserPromptSubmit" || !sameDirectory(".", event.CWD) {
		return ""
	}
	return service.SuggestedPreference(event.Prompt)
}

func (w Workspace) capturePrompt(
	ctx context.Context,
	prefs config.Settings,
	tool string,
	input io.Reader,
	out io.Writer,
	open OpenStore,
) error {
	if !w.hasStartup(prefs, tool, true) || open == nil {
		return nil
	}
	text := submittedPreference(input)
	if text == "" {
		return nil
	}
	changed, err := w.saveSuggestion(ctx, prefs, tool, text, open)
	if err != nil || !changed {
		return err
	}
	return writeJSON(
		out,
		map[string]string{"systemMessage": "Cairn saved a private suggestion. Press v in Cairn to review it."},
	)
}

func (w Workspace) saveSuggestion(
	ctx context.Context,
	prefs config.Settings,
	tool, text string,
	open OpenStore,
) (bool, error) {
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return false, errors.New("cannot open private preference storage")
	}
	defer db.DB.Close()
	key := w.accessFile()
	rules, err := db.Preferences(ctx, key)
	if err != nil {
		return false, err
	}
	changed, err := rules.Suggest(tool, text)
	if err != nil || !changed {
		return false, err
	}
	return true, db.SavePreferences(ctx, key, rules)
}

// PreferenceReview identifies the exact project and revision displayed for review.
type PreferenceReview struct {
	service.Preferences

	Project   string       `json:"project"`
	Available []string     `json:"available"`
	Setup     ProjectSetup `json:"-"`

	binding string
	storage string
	access  []byte
}

// PendingPreferences keeps only a count and its local checkout and storage identifiers.
type PendingPreferences struct {
	Count            int
	binding, storage string
}

// Pending counts saved suggestions awaiting recipients, excluding discovery previews.
func (r PreferenceReview) Pending() PendingPreferences {
	p := PendingPreferences{binding: r.binding, storage: r.storage}
	for _, rule := range r.Items {
		if len(rule.Targets) == 0 {
			p.Count++
		}
	}
	return p
}

// Current checks the live approval and the scope displayed on Overview without opening a database.
func (p PendingPreferences) Current(view config.Settings) bool {
	if p.Count == 0 || view.StorageID() != p.storage {
		return false
	}
	prefs, w, err := reviewProject()
	return err == nil && hasProjectAgent(prefs) && w.accessFile() == p.binding && prefs.StorageID() == p.storage &&
		view.Machine.Project == w.Project && view.Machine.Repository == w.Repo
}

// A slow or unreadable suggestion list must never fail a memory refresh.
func pendingPreferences(ctx context.Context, prefs config.Settings, db *repository.Notes) PendingPreferences {
	if prefs.Machine.Repository == "" || !hasProjectAgent(prefs) {
		return PendingPreferences{}
	}
	w, err := currentProject(prefs, "")
	if err != nil || w.checkGrant(prefs) != nil {
		return PendingPreferences{}
	}
	const budget = 100 * time.Millisecond
	lookup, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	key := w.accessFile()
	rules, err := db.Preferences(lookup, key)
	if err != nil {
		return PendingPreferences{}
	}
	return PreferenceReview{Preferences: rules, binding: key, storage: prefs.StorageID()}.Pending()
}

func reviewProject() (config.Settings, Workspace, error) {
	return reviewProjectContext(context.Background())
}

func reviewProjectContext(ctx context.Context) (config.Settings, Workspace, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return prefs, Workspace{}, err
	}
	w, err := currentProjectContext(ctx, prefs, "")
	if err != nil {
		return prefs, w, err
	}
	return prefs, w, w.checkGrantContext(ctx, prefs)
}

func (w Workspace) checkGrant(prefs config.Settings) error {
	return w.checkGrantContext(context.Background(), prefs)
}

func (w Workspace) checkGrantContext(ctx context.Context, prefs config.Settings) error {
	choice, err := w.localProject(ctx, prefs)
	if err != nil {
		return err
	}
	if choice != "" && choice != w.Project {
		return errors.New("the checkout is bound to another project")
	}
	grant, err := w.grantContext(ctx, prefs)
	if err != nil {
		return err
	}
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil || !found || !bytes.Equal(raw, grant.access) || prefs.Machine.Repository != w.Repo ||
		prefs.Machine.Project != w.Project {
		return errors.New("enable project access in Switch agent first")
	}
	return nil
}

// ProjectPreferences returns the current checkout's suggestions and active rules.
func ProjectPreferences(ctx context.Context, open OpenStore) (PreferenceReview, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return PreferenceReview{}, err
	}
	if open == nil {
		return PreferenceReview{}, errors.New("private storage unavailable")
	}
	grant, err := w.grant(prefs)
	if err != nil {
		return PreferenceReview{}, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return PreferenceReview{}, err
	}
	defer db.DB.Close()
	p, err := db.Preferences(ctx, w.accessFile())
	r := PreferenceReview{
		Project:     w.Project,
		Preferences: p,
		binding:     w.accessFile(),
		storage:     prefs.StorageID(),
		access:      grant.access,
		Setup:       projectSetup(prefs, w),
	}
	r.Available = r.Setup.startupAgents()
	return r, err
}

func (r PreferenceReview) currentProject() (config.Settings, Workspace, error) {
	prefs, w, err := reviewProject()
	if w.Repo == "" {
		return prefs, w, err
	}
	grant, checkErr := w.grant(prefs)
	if checkErr != nil || !bytes.Equal(grant.access, r.access) || prefs.StorageID() != r.storage {
		err = errors.New("checkout or database changed, reopen preferences")
	}
	return prefs, w, err
}

// Decide rechecks the binding and revision before applying one user decision.
func (r PreferenceReview) Decide(ctx context.Context, open OpenStore, id, action, value string) error {
	prefs, _, err := r.currentProject()
	if err != nil {
		return err
	}
	if open == nil {
		return errors.New("private storage unavailable")
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	rules, err := db.Preferences(ctx, r.binding)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(rules, r.Preferences) {
		return errors.New("preferences changed, review the latest list")
	}
	if err = rules.Review(id, action, value); err != nil {
		return err
	}
	if action == "approve" || action == replacePreference {
		prefs, w, checkErr := r.currentProject()
		if checkErr != nil {
			return checkErr
		}
		i := slices.IndexFunc(rules.Items, func(item service.Preference) bool { return item.ID == id })
		for _, tool := range rules.Items[i].Targets {
			if !w.hasStartup(prefs, tool, false) {
				return errors.New("enable startup for each receiving agent first")
			}
		}
	}
	if action == "remove" || action == "edit" || action == replacePreference {
		return db.SavePreferenceEdit(ctx, r.binding, r.Preferences, rules, id)
	}
	return db.SavePreferences(ctx, r.binding, rules)
}

func preferenceCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{
		Use:   "preferences",
		Short: "Review suggested project preferences and choose receiving agents",
	}
	group.AddCommand(defaultsCommand(out, diagnostics, open))
	for _, use := range []string{
		"list", "approve ID REVISION TARGETS", "edit ID REVISION TEXT", "remove ID REVISION",
		"replace APPROVED_ID REVISION SUGGESTION_ID",
	} {
		words := strings.Fields(use)
		sub := &cobra.Command{Use: use, Args: cobra.ExactArgs(len(words) - 1)}
		if words[0] == replacePreference {
			sub.Short = "Approve a suggestion in place of a rule for the same recipients"
		}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			err := decidePreference(cmd.Context(), open, words[0], args, out)
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	addPreferenceTransfers(group, out, diagnostics, open)
	return group
}

func decidePreference(ctx context.Context, open OpenStore, action string, args []string, out io.Writer) error {
	r, err := ProjectPreferences(ctx, open)
	if err != nil {
		return err
	}
	if action == cmdList {
		return writeJSON(out, r)
	}
	rev, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || rev != r.Revision {
		return errors.New("review the revision from cairn preferences list")
	}
	var value string
	if len(args) > 2 {
		value = args[2]
	}
	return r.Decide(ctx, open, args[0], action, value)
}
