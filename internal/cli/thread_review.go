package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	threadRename    = "rename"
	threadOpen      = "open"
	threadResolve   = "resolve"
	threadRedact    = "redact"
	threadPromote   = "promote"
	threadExport    = "export"
	remainingCopies = "Earlier exports, client sessions, copied excerpts, saved decisions and database backups can retain this text."
)

type threadScope struct {
	project, access, checkout string
	streamCheckout            string
	head                      gittransport.Head
}

// Owners can use discussions without an agent grant. A known replacement at
// the same path needs a new project choice or connection first.
func threadProject(prefs config.Settings) (Workspace, threadScope, error) {
	w, err := currentProject(prefs, "")
	if err != nil {
		return Workspace{}, threadScope{}, err
	}
	grant, err := w.grant(prefs)
	if err != nil {
		return Workspace{}, threadScope{}, err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return Workspace{}, threadScope{}, err
	}
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.projectFile(), setupFileLimit)
	var choice projectChoice
	if err != nil || found && json.Unmarshal(raw, &choice) != nil {
		return Workspace{}, threadScope{}, errors.New("cannot check the saved project binding")
	}
	scope := threadScope{project: w.Project, access: string(grant.access)}
	// Claude's path encoding maps both "a-b" and "a/b" to the same label.
	if w.Project == topicProject("", checkoutTopics(w.Repo)) {
		scope.streamCheckout = digestJSON([]string{w.Repo, grant.checkout})
		if !w.bound {
			scope.checkout = scope.streamCheckout
		}
	}
	if !choice.Skipped && choice.Project == w.Project && choice.Checkout == grant.checkout &&
		choice.Storage == grant.storage {
		return w, scope, nil
	}
	hint := w.checkoutHint(prefs)
	if hint.Project == w.Project && hint.Checkout == grant.checkout && hint.Storage == grant.storage {
		return w, scope, nil
	}
	if hint.Checkout != "" && hint.Checkout != grant.checkout ||
		choice.Checkout != "" && choice.Checkout != grant.checkout {
		return Workspace{}, threadScope{}, errors.New(
			"checkout changed, review cairn project bind PROJECT before opening discussions",
		)
	}
	return w, scope, nil
}

// ProjectThreads returns the current project and its matching discussions.
func ProjectThreads(ctx context.Context, open OpenStore, query string) (string, []models.ThreadSummary, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return "", nil, err
	}
	w, scope, err := threadProject(prefs)
	if err != nil {
		return "", nil, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return "", nil, err
	}
	defer db.DB.Close()
	db.ThreadCheckout = scope.checkout
	items, err := db.Threads(ctx, w.Project, query)
	return w.Project, items, err
}

// ReadThread returns only an exact discussion in the current project.
func ReadThread(ctx context.Context, open OpenStore, id string) (models.Thread, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return models.Thread{}, err
	}
	w, scope, err := threadProject(prefs)
	if err != nil {
		return models.Thread{}, err
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return models.Thread{}, err
	}
	defer db.DB.Close()
	db.ThreadCheckout = scope.checkout
	return db.Thread(ctx, w.Project, id)
}

// ThreadAction describes an owner action on a previously displayed discussion.
// Turns are one-based positions. Value carries a new title or export path.
type ThreadAction struct {
	Project, ID, Action, Value string
	Revision                   int64
	Turns                      []int
}

// ThreadPlan binds one action to its source revision, checkout and database.
type ThreadPlan struct {
	Approval                 string
	request                  ThreadAction
	details, store, checkout string
	next                     models.Thread
	note                     models.Memory
	files                    *filesystem.Plan
	directory                os.FileInfo
}

// Summary shows the effect and the exact decision or messages being exported.
func (p *ThreadPlan) Summary() string { return reviewText(p.details) }

// Review checks the selection against the current scope without persisting it.
func (a ThreadAction) Review(ctx context.Context, open OpenStore) (ThreadPlan, error) {
	var p ThreadPlan
	prefs, err := config.ReadSettings("")
	if err != nil {
		return p, err
	}
	w, scope, err := threadProject(prefs)
	if err != nil {
		return p, err
	}
	if a.Project != w.Project {
		return p, errors.New("project changed, reopen the discussion")
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return p, err
	}
	defer db.DB.Close()
	p.store, err = db.StoreID(ctx)
	if err != nil || p.store == "" {
		return p, errors.New("open the private discussion store and review again")
	}
	p.checkout = scope.checkout
	db.ThreadCheckout = scope.checkout
	current, err := db.Thread(ctx, w.Project, a.ID)
	if err != nil {
		return p, err
	}
	if a.Revision != current.Revision {
		return p, errors.New("discussion changed, reopen the latest revision")
	}
	a.Turns = slices.Clone(a.Turns)
	p.request = a
	p.next = current
	p.next.Turns = slices.Clone(current.Turns)
	p.details = fmt.Sprintf("Project %s · %s · revision %d\n", w.Project, current.Title, current.Revision)
	p.Approval = digestJSON([]any{"thread", scope.access, scope.checkout, p.store, current, a})
	if err = p.prepare(w, prefs); err != nil {
		return ThreadPlan{}, err
	}
	if a.Action == threadPromote {
		if err = db.CheckThreadDecision(ctx, p.note.ID); err != nil {
			return ThreadPlan{}, err
		}
		if err = checkRetirement(prefs.Config.Root, p.note.ID); err != nil {
			return ThreadPlan{}, err
		}
		p.Approval = digestJSON([]any{p.Approval, p.note.ID})
	}
	return p, ctx.Err()
}

func (p *ThreadPlan) prepare(w Workspace, prefs config.Settings) error {
	a := p.request
	prev := 0
	for _, n := range a.Turns {
		if n <= prev || n > len(p.next.Turns) {
			return errors.New("choose distinct turn numbers in order")
		}
		prev = n
	}
	switch a.Action {
	case cmdDelete:
		p.details += fmt.Sprintf(
			"Delete all %d turns and remove the discussion from search. Pending approvals will stop working. %s",
			len(p.next.Turns),
			remainingCopies,
		)
		return nil
	case threadExport:
		return p.prepareExport(w, prefs)
	case threadPromote:
		return p.prepareDecision()
	case threadRename:
		if p.next.Title == a.Value {
			return errors.New("choose a different title")
		}
		p.next.Title = a.Value
		p.details += "Rename to " + a.Value
	case threadRedact, threadOpen, threadResolve:
		if err := p.markTurns(); err != nil {
			return err
		}
	default:
		return errors.New("unknown discussion action")
	}
	p.next.Revision++
	_, err := service.ExportThread(p.next)
	return err
}

func (p *ThreadPlan) markTurns() error {
	a := p.request
	if len(a.Turns) == 0 {
		return errors.New("select at least one turn")
	}
	for _, number := range a.Turns {
		turn := &p.next.Turns[number-1]
		if turn.Redacted {
			return errors.New("choose a visible turn")
		}
		switch a.Action {
		case threadRedact:
			turn.Redacted = true
			turn.Open = false
			turn.Text = models.RedactedTurn
		case threadOpen, threadResolve:
			if turn.Open == (a.Action == threadOpen) {
				return errors.New("choose turns whose question status will change")
			}
			turn.Open = a.Action == threadOpen
		}
	}
	p.details += fmt.Sprintf("%s turns %v", a.Action, a.Turns)
	if a.Action == threadRedact {
		p.details += "\nReplace their text with [redacted] and remove it from search. " + remainingCopies
	}
	return nil
}

func (p *ThreadPlan) prepareDecision() error {
	if len(p.request.Turns) != 1 {
		return errors.New("choose one decision to review")
	}
	t := p.next.Turns[p.request.Turns[0]-1]
	if t.Redacted || t.Open {
		return errors.New("choose a visible, resolved decision")
	}
	const version = 8
	id := uuid.NewHash(sha256.New(), uuid.NameSpaceURL, []byte("cairn-decision\x00"+p.next.Project+"\x00"+p.next.ID+"\x00"+t.ID), version).
		String()
	p.note = models.Memory{Entry: models.Entry{
		ID:       id,
		Kind:     models.Note,
		Scope:    models.Scope{Project: p.next.Project},
		Path:     "projects/" + p.next.Project + "/notes/" + id + ".md",
		Source:   models.Origin{Tool: agentName, Format: "markdown"},
		Revision: 1,
		Updated:  time.Now().UTC(),
	}, Content: t.Text}
	if err := p.note.Validate(); err != nil {
		return errors.New("this turn cannot become a project memory")
	}
	p.details += fmt.Sprintf(
		"Review project memory · turn %d · %s via %s\ncairn thread show %s --turns %d\n\n%s\n\nSaving creates a separate project memory. It can sync to .cairn and connected agents. Deleting the discussion will leave that memory in place.",
		t.Position,
		t.Speaker,
		t.Origin,
		p.next.ID,
		t.Position,
		t.Text,
	)
	return nil
}

func (p *ThreadPlan) prepareExport(w Workspace, prefs config.Settings) error {
	path := p.request.Value
	name := filepath.Base(path)
	if !models.ValidName(name) || !strings.HasSuffix(name, ".json") {
		return errors.New("choose a new .json file")
	}
	absolute, err := filepath.Abs(path)
	if err != nil || !outsideAgentProfiles(absolute, w.Root, w.Repo, prefs.PrivateDir) {
		return errors.New("export outside agent profiles, the library, checkout and private state directory")
	}
	dir, err := canonical(filepath.Dir(absolute))
	if err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if !outsideAgentProfiles(target, w.Root, w.Repo, prefs.PrivateDir) || profile().CheckPath(target) != nil {
		return errors.New("export outside agent profiles, the library, checkout and private state directory")
	}
	for parent := dir; parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		if _, e := os.Lstat(filepath.Join(parent, ".git")); !errors.Is(e, os.ErrNotExist) {
			return errors.New("save discussions outside Git checkouts")
		}
	}
	if _, err = os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		return errors.New("choose an unused export filename")
	}
	directory, identity, err := filesystem.DirectoryInfo(dir)
	if err != nil {
		return errors.New("choose an existing export folder")
	}
	p.directory = directory
	p.details += fmt.Sprintf("Save a private copy to %s\nThis file survives discussion deletion.\n", target)
	data, err := p.exportData()
	if err != nil {
		return err
	}
	p.Approval = digestJSON([]any{p.Approval, target, identity, data})
	p.files = filesystem.NewPlan(dir)
	if err = p.files.Add(models.File{Path: name, Data: data}, nil); err != nil || len(p.files.Paths()) != 1 {
		return errors.New("export destination changed")
	}
	return nil
}

func (p *ThreadPlan) exportData() ([]byte, error) {
	out := p.next
	out.Turns = nil
	var review strings.Builder
	selected := map[string]bool{}
	for _, t := range p.next.Turns {
		if len(p.request.Turns) > 0 && !slices.Contains(p.request.Turns, t.Position) {
			continue
		}
		if !selected[t.ParentID] {
			t.ParentID = ""
		}
		fmt.Fprintf(&review, "\n%d · %s via %s · %s\n", t.Position, t.Speaker, t.Origin, t.ID)
		if t.SourceID != "" || t.SourcePosition != 0 {
			fmt.Fprintf(&review, "Source %s · position %d\n", t.SourceID, t.SourcePosition)
		}
		if t.ParentID != "" {
			fmt.Fprintf(&review, "Reply to %s\n", t.ParentID)
		}
		if t.At != nil {
			fmt.Fprintln(&review, t.At.Format(time.RFC3339Nano))
		}
		if t.Open {
			review.WriteString("Open question\n")
		}
		fmt.Fprintln(&review, t.Text)
		selected[t.ID] = true
		t.Position = len(out.Turns) + 1
		out.Turns = append(out.Turns, t)
	}
	if len(out.Turns) != len(p.next.Turns) {
		const version = 8
		out.ID = uuid.NewHash(sha256.New(), uuid.NameSpaceURL, []byte("cairn-excerpt\x00"+out.ID+"\x00"+digestJSON(p.request.Turns)), version).
			String()
		out.Revision = 1
		p.details += fmt.Sprintf(
			"%d omitted. Restores as a separate excerpt without links to omitted parents.\n",
			len(p.next.Turns)-len(out.Turns),
		)
	}
	data, err := service.ExportThread(out)
	if err != nil {
		return nil, err
	}
	p.details += fmt.Sprintf(
		"%d turns · %d bytes · v1 JSON\n%s · revision %d\n",
		len(out.Turns),
		len(data),
		out.ID,
		out.Revision,
	)
	p.details += review.String()
	return data, nil
}

// Apply rechecks the active project, store, source data and destination before writing.
func (p *ThreadPlan) Apply(ctx context.Context, open OpenStore) error {
	fresh, err := p.request.Review(ctx, open)
	if err != nil {
		return err
	}
	if p.Approval == "" || fresh.Approval != p.Approval {
		return errors.New("discussion review changed, preview again")
	}
	if fresh.files != nil {
		return fresh.files.ApplyExisting("", fresh.directory)
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	db.ThreadCheckout = fresh.checkout
	if err = fresh.write(ctx, db); err != nil {
		return err
	}
	if fresh.request.Action == threadPromote {
		if err = SyncAfterSave(ctx, prefs.Config, db, fresh.note); err != nil {
			return fmt.Errorf("decision saved locally, retry cairn sync: %w", err)
		}
	}
	return nil
}

func (p *ThreadPlan) write(ctx context.Context, db *repository.Notes) error {
	id, err := db.StoreID(ctx)
	if err != nil || id != p.store {
		return errors.New("storage changed, review again")
	}
	a := p.request
	switch a.Action {
	case cmdDelete:
		return db.DeleteThread(ctx, p.next.Project, a.ID, a.Revision)
	case threadPromote:
		return db.SaveThreadDecision(ctx, p.next, a.Turns[0], p.note)
	default:
		return db.SaveThread(ctx, p.next, a.Revision)
	}
}
