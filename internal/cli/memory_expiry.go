package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

// ExpiryPlan reviews a change to an owned memory's expiry or its local Git checkout.
type ExpiryPlan struct {
	ID                string        `json:"id"`
	Revision          int64         `json:"revision"`
	Project           string        `json:"project,omitempty"`
	Condition         models.Expiry `json:"condition,omitzero"`
	Status            ExpiryStatus  `json:"status"`
	Recipients        []string      `json:"eligible,omitempty"`
	CommandRecipients []string      `json:"command_recipients,omitempty"`
	ProjectRecipients []string      `json:"project_recipients,omitempty"`
	Elsewhere         string        `json:"other_machines,omitempty"`
	CheckoutOnly      bool          `json:"checkout_only,omitempty"`
	Code              string        `json:"approval,omitempty"`

	note     models.Memory
	incoming *models.Memory
	binding  expiryBinding
	previous []byte
}

// PrepareExpiry checks a proposed date, Git event, or reactivation without changing the memory.
func PrepareExpiry(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	id string,
	revision int64,
	condition models.Expiry,
) (ExpiryPlan, error) {
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return ExpiryPlan{}, err
	}
	defer db.DB.Close()
	condition.Generation = ""
	p := ExpiryPlan{ID: id, Revision: revision, Condition: condition}
	err = p.review(ctx, prefs, db)
	return p, err
}

func (p *ExpiryPlan) review(ctx context.Context, prefs config.Settings, db *repository.Notes) error {
	if !models.ValidName(p.ID) {
		return errors.New("choose a local memory")
	}
	n, err := db.Get(ctx, p.ID)
	if err != nil || n.Source.Tool == obsidian.Tool || p.Revision != 0 && p.Revision != n.Revision {
		return errors.New("choose a current, owned memory")
	}
	if err = checkRetirement(prefs.Config.Root, p.ID); err != nil {
		return err
	}
	store, err := db.StoreID(ctx)
	if err != nil || store == "" {
		return errors.New("run cairn sync before setting an expiry")
	}
	p.note, p.Revision, p.Project = n, n.Revision, n.Scope.Project
	if incoming, readErr := dotfiles.SelectedNote(filesystem.NewPlan(prefs.Config.Root), p.ID); readErr == nil {
		if err = p.matchingExpiry(incoming); err != nil {
			return err
		}
	}
	if err = p.event(ctx, prefs); err != nil {
		return err
	}
	a, raw, err := readAccess(prefs)
	if err != nil || a.Store != "" && a.Store != store {
		return errors.New("review memory sync access first")
	}
	access := p.reviewRecipients(prefs, a)
	p.Code = digestJSON([]any{cmdExpiry, store, prefs.StorageID(), n, p, p.incoming, p.binding, p.previous, raw, access})[:16]
	return ctx.Err()
}

func (p *ExpiryPlan) reviewRecipients(prefs config.Settings, a providerAccess) ProjectSetup {
	if p.Status.Withheld {
		return ProjectSetup{}
	}
	n := p.note
	p.Recipients, p.CommandRecipients = a.recipients(ModuleMemory{Note: n})
	var access ProjectSetup
	if p.Project != "" && prefs.Machine.Project == p.Project && eligibleMemory(n, models.Scope{Project: p.Project}) {
		w := Workspace{Root: prefs.Config.Root, Repo: prefs.Machine.Repository, Project: p.Project}
		access = projectSetup(prefs, w)
	}
	for _, agent := range access.Agents {
		if access.Access && agent.Skill == fileCurrent {
			p.ProjectRecipients = append(p.ProjectRecipients, agent.Tool)
		}
	}
	return access
}

// Match the portable generation only for the reviewed change to the same note.
// Text conflicts still need their own review.
func (p *ExpiryPlan) matchingExpiry(incoming models.Memory) error {
	if incoming.Revision <= p.Revision || reflect.DeepEqual(incoming.Expiry, p.note.Expiry) {
		return nil
	}
	local := p.note.Entry
	local.Revision, local.Updated, local.Expiry = incoming.Revision, incoming.Updated, incoming.Expiry
	if !reflect.DeepEqual(local, incoming.Entry) {
		return nil
	}
	var event models.Expiry
	if incoming.Expiry != nil {
		event = *incoming.Expiry
		event.Generation = ""
	}
	if event != p.Condition && !p.Condition.SameDeadline(incoming.Expiry) {
		return nil
	}
	if incoming.Content != p.note.Content {
		return errors.New(
			"incoming text and expiry both changed, publish the expiry separately with the original text, then sync and review again",
		)
	}
	p.incoming = &incoming
	return nil
}

func (p *ExpiryPlan) event(ctx context.Context, prefs config.Settings) error {
	e := p.Condition
	p.Status.Reason = "Permanent"
	p.Elsewhere = "Other machines still require their own access approvals."
	switch {
	case e == (models.Expiry{}):
		if p.note.Expiry == nil {
			return errors.New("this memory is already permanent")
		}
		if p.incoming != nil {
			p.Elsewhere = "Use the reviewed permanent revision. Other machines keep their own approvals."
		}
		return nil
	case !e.Valid(p.Project) || service.Sensitive(models.File{Data: []byte(e.Release + " " + e.Branch + " " + e.Target)}):
		return errors.New("choose one RFC3339 instant with zone, project release tag, or source and target branch")
	case e.At != "":
		p.Elsewhere = "A restored copy uses the same instant in every time zone."
		p.Status.Reason = "Active until the selected instant"
		if e.Due(time.Now()) {
			p.Status = ExpiryStatus{Expired: true, Withheld: true, Reason: "Archive immediately"}
		}
		if p.incoming != nil {
			p.Elsewhere = "Use the reviewed portable deadline for the unchanged text."
			prefs.Config.ReadOnly = true
			p.Status = MemoryExpiries(ctx, prefs, []models.Memory{*p.incoming})[p.ID]
		}
		return nil
	}
	storage, err := expiryStorage(prefs)
	if err != nil || prefs.Machine.Project != p.Project || prefs.Machine.Repository == "" {
		return errors.New("associate this project with its checkout first")
	}
	p.binding = expiryBinding{Repository: prefs.Machine.Repository, Storage: storage}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	p.Status = p.binding.observe(probe, prefs, p.Project, e)
	if p.binding.Pin.Checkout == "" || e.Branch != "" && p.Status.Unresolved {
		return errors.New("check the associated Git checkout and both branch names")
	}
	p.Elsewhere = "The Git names travel with this note. Delivery on another machine waits for a reviewed checkout."
	n := p.note
	if p.incoming != nil {
		n = *p.incoming
		p.Elsewhere = "Use the reviewed portable revision and bind this checkout only."
	} else if n.Expiry != nil {
		e.Generation = n.Expiry.Generation
		p.CheckoutOnly = e == *n.Expiry
	}
	if p.incoming == nil && !p.CheckoutOnly {
		return nil
	}
	return p.reviewBinding(prefs, n)
}

func (p *ExpiryPlan) reviewBinding(prefs config.Settings, n models.Memory) error {
	plan := filesystem.NewPlan(prefs.PrivateDir)
	base := expiryPath(n)
	_, ended, err := plan.ReadLimit(base+".ended", setupFileLimit)
	if err != nil || ended && p.incoming == nil {
		return errors.New("cannot rebind this expiry, choose a new condition or make the memory permanent")
	}
	if ended {
		// A prior attempt can persist the event before the note transaction
		// fails. Finish importing that generation without reopening delivery.
		p.Status = ExpiryStatus{Expired: true, Withheld: true, Reason: "Expired · review in Archive"}
	}
	if p.CheckoutOnly {
		p.Elsewhere = "Review this checkout only. The portable expiry and other machines stay unchanged."
	}
	p.previous, _, err = plan.ReadLimit(base+".json", setupFileLimit)
	return err
}

// Summary describes the event, current recipients and how a restored copy behaves.
func (p *ExpiryPlan) Summary() string {
	e := p.Condition
	event := "Reactivate permanently"
	switch {
	case e.At != "":
		event = "Expire at " + e.At
	case e.Release != "":
		event = "Expire on local release tag " + reviewText(e.Release)
	case e.Branch != "":
		event = "Expire when " + reviewText(e.Branch) + " is merged into " + reviewText(e.Target)
	}
	project := ""
	if len(p.ProjectRecipients) > 0 {
		project = "\nProject recall · " + strings.Join(p.ProjectRecipients, ", ")
	}
	return fmt.Sprintf(
		"%s · %s r%d\n%s · %s\nStartup delivery · %s\nExplicit command recall · %s%s\n%s",
		cmp.Or(
			p.Project,
			"Personal",
		),
		p.ID,
		p.Revision,
		event,
		p.Status.Reason,
		cmp.Or(strings.Join(p.Recipients, ", "), "none"),
		cmp.Or(strings.Join(p.CommandRecipients, ", "), "none"),
		project,
		p.Elsewhere,
	)
}

// Apply rechecks access and evidence before saving the checkout or a new revision.
func (p *ExpiryPlan) Apply(ctx context.Context, open OpenStore) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	db, err := GuardDelivery(open)(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	fresh := ExpiryPlan{ID: p.ID, Revision: p.Revision, Condition: p.Condition}
	err = fresh.review(ctx, prefs, db)
	if err != nil || fresh.Code != p.Code || p.Code == "" {
		return errors.New("memory, access or local Git evidence changed, review again")
	}
	n := fresh.note
	switch {
	case fresh.Condition == (models.Expiry{}):
		n.Expiry = nil
	case fresh.incoming != nil:
		n.Expiry = fresh.incoming.Expiry
	case !fresh.CheckoutOnly:
		fresh.Condition.Generation = uuid.NewString()
		n.Expiry = &fresh.Condition
	}
	if n.Expiry != nil && n.Expiry.At == "" {
		if err = fresh.binding.save(prefs, n, fresh.previous); err != nil {
			return err
		}
	}
	if fresh.Status.Expired && !MemoryExpiries(ctx, prefs, []models.Memory{n})[n.ID].Expired {
		return errors.New("cannot confirm expiry, review again")
	}
	if !fresh.CheckoutOnly {
		if src := fresh.incoming; src != nil && src.Content == n.Content && src.Revision > n.Revision {
			n = *src
		} else {
			n.Revision++
			n.Updated = time.Now().UTC()
		}
		if err = db.Save(ctx, []service.Change{{Memory: n, Expected: fresh.Revision}}); err != nil {
			return err
		}
	}
	if err = SyncAfterSave(ctx, prefs.Config, db); err != nil {
		return errors.New("expiry saved privately, retry cairn sync")
	}
	return nil
}

func expiryCommand(open OpenStore) *cobra.Command {
	var event models.Expiry
	var reactivate, asJSON bool
	var approval string
	cmd := &cobra.Command{Use: "expiry ID", Args: cobra.ExactArgs(1), SilenceUsage: true, SilenceErrors: true}
	flags := cmd.Flags()
	flags.StringVar(&event.At, "at", "", "absolute RFC3339 instant with time zone")
	flags.StringVar(&event.Release, "release", "", "local release tag")
	flags.StringVar(&event.Branch, "branch", "", "local source branch")
	flags.StringVar(&event.Target, "target", "", "local merge target")
	flags.BoolVar(&reactivate, "reactivate", false, "make this memory permanent")
	flags.StringVar(&approval, "approve", "", "review code")
	flags.BoolVar(&asJSON, "json", false, "print review metadata")
	cmd.MarkFlagsMutuallyExclusive("at", "branch", "release", "reactivate")
	cmd.MarkFlagsRequiredTogether("branch", "target")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if !reactivate && event == (models.Expiry{}) {
			return errors.New("choose --at, --release, --branch with --target, or --reactivate")
		}
		p, err := PrepareExpiry(cmd.Context(), prefs, open, args[0], 0, event)
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if approval != "" {
			if approval != p.Code {
				return exitError(report(cmd.ErrOrStderr(), errors.New("expiry review changed, preview again")))
			}
			if err = p.Apply(cmd.Context(), open); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
		}
		switch {
		case asJSON:
			err = writeJSON(cmd.OutOrStdout(), p)
		case approval == "":
			_, err = fmt.Fprintln(cmd.OutOrStdout(), p.Summary()+"\nConfirm with --approve "+p.Code)
		default:
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Updated expiry for", p.ID)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}

func archiveCommand(open OpenStore) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{Use: cmdArchive, Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true}
	cmd.Flags().BoolVar(&asJSON, "json", false, "list archived memory metadata")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		cfg := prefs.Config
		cfg.ReadOnly = true
		db, err := open(cmd.Context(), cfg)
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		defer db.DB.Close()
		notes, err := db.ListAll(cmd.Context())
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		expiries := MemoryExpiries(cmd.Context(), prefs, notes)
		entries := []ExpiryPlan{}
		for _, n := range notes {
			status := expiries[n.ID]
			switch {
			case !status.Withheld:
				continue
			case asJSON:
				entries = append(
					entries,
					ExpiryPlan{
						ID:        n.ID,
						Revision:  n.Revision,
						Project:   n.Scope.Project,
						Condition: *n.Expiry,
						Status:    status,
					},
				)
				continue
			}
			if _, err = fmt.Fprintf(
				cmd.OutOrStdout(),
				"%s  r%d  %s  %s  %s\n",
				n.ID,
				n.Revision,
				cmp.Or(n.Scope.Project, "Personal"),
				status.Reason,
				reviewText(n.Content),
			); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
		}
		if asJSON {
			err = writeJSON(cmd.OutOrStdout(), entries)
		}
		if err = errors.Join(err, cmd.Context().Err()); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}
