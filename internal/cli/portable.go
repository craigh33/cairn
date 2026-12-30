package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

// PortableSync includes complete eligible notes, both current copies and proposed writes.
type PortableSync struct {
	Notes            []models.Memory
	Changed, Skipped int
	withheld         map[string]error

	incoming   []models.Memory
	root       string
	directory  os.FileInfo
	plan       *filesystem.Plan
	batch      *dotfiles.NoteBatch
	selected   []portableSelection
	retired    []models.Retirement
	collisions []string
}

type portableSelection struct {
	id, digest, baseline string
}

// PreparePortableSync stages safe private revisions against one portable manifest.
// Conflicts are the IDs excluded by the preceding private refresh.
// Incoming notes reserve their destinations during preview without staging writes.
func PreparePortableSync(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	conflicts []string,
	incoming ...models.Memory,
) (PortableSync, error) {
	root := prefs.Config.Root
	if err := profile().CheckPath(root); err != nil {
		return PortableSync{}, err
	}
	dir, err := os.Stat(root)
	if err != nil && !os.IsNotExist(err) {
		return PortableSync{}, errors.New("cannot inspect portable checkout")
	}
	p := PortableSync{
		root:      root,
		directory: dir,
		plan:      filesystem.NewPlan(root),
		withheld:  make(map[string]error),
	}
	if p.batch, err = dotfiles.NewNoteBatch(p.plan); err != nil {
		return PortableSync{}, err
	}
	notes, err := db.ListAll(ctx)
	if err != nil {
		return PortableSync{}, err
	}
	blocked := portableExclusions(&p, notes, incoming, conflicts)
	for _, n := range notes {
		if blocked[n.ID] || !portableCandidate(n) {
			continue
		}
		digest, err := service.Fingerprint(n)
		if err != nil {
			continue
		}
		baseline, err := db.Baseline(ctx, root, n.ID)
		if err != nil {
			return PortableSync{}, err
		}
		changed, err := p.batch.Add(n, baseline)
		if err != nil {
			// An unsafe destination should not prevent independent copies.
			p.withheld[n.ID] = err
			continue
		}
		if changed {
			p.Changed++
		}
		p.Notes = append(p.Notes, n)
		p.selected = append(p.selected, portableSelection{n.ID, digest, baseline})
	}
	p.Skipped += len(notes) - len(p.Notes)
	if p.retired, err = p.reviewRetirements(ctx, db, false); err != nil {
		return PortableSync{}, err
	}
	if err = p.batch.StageManifest(); err != nil {
		return PortableSync{}, err
	}
	return p, ctx.Err()
}

func (p PortableSync) reviewRetirements(
	ctx context.Context,
	db *repository.Notes,
	recheck bool,
) ([]models.Retirement, error) {
	if recheck && len(p.retired) == 0 {
		return nil, nil
	}
	retired, err := db.Retirements(ctx)
	if err != nil {
		return nil, err
	}
	if recheck {
		for _, marker := range p.retired {
			current := retired[marker.ID]
			if current.Pending != "" || !reflect.DeepEqual(current.Marker, marker) {
				return nil, errors.New("memory retirement changed since preview")
			}
		}
		return p.retired, nil
	}
	for _, id := range slices.Sorted(maps.Keys(retired)) {
		r := retired[id]
		if r.Pending == "" && p.batch.AddRetirement(r.Marker) {
			p.retired = append(p.retired, r.Marker)
		}
	}
	return p.retired, nil
}

func portableExclusions(p *PortableSync, notes, incoming []models.Memory, conflicts []string) map[string]bool {
	blocked := make(map[string]bool, len(conflicts))
	for _, id := range conflicts {
		blocked[id] = true
	}
	paths := make(map[string]string, len(notes))
	counted := make(map[string]bool, len(notes))
	for i, group := range [][]models.Memory{notes, incoming} {
		for _, n := range group {
			if _, seen := counted[n.ID]; seen {
				continue
			}
			counted[n.ID] = i == 0
			key := filesystem.PortablePathKey(n.Path)
			if other, ok := paths[key]; ok {
				blocked[n.ID], blocked[other] = true, true
				p.collisions = append(p.collisions, other+" and "+n.ID)
			}
			paths[key] = n.ID
		}
	}
	for _, n := range incoming {
		if !blocked[n.ID] {
			p.incoming = append(p.incoming, n)
		} else if !counted[n.ID] {
			p.Skipped++
			counted[n.ID] = true
		}
	}
	return blocked
}

func portableCandidate(n models.Memory) bool {
	if n.Source.Tool == obsidian.Tool || n.Activation != "" || strings.ContainsRune(n.Content, 0) ||
		!eligibleMemory(n, models.Scope{Project: n.Scope.Project}) {
		return false
	}
	// The manifest includes origin metadata and tags as well as the note path.
	metadata := append([]string{n.Path}, n.Tags...)
	for key, value := range n.Extensions {
		metadata = append(metadata, key+"="+value)
	}
	return !service.Sensitive(models.File{Path: n.Extensions[nativePath], Data: []byte(strings.Join(metadata, "\n"))})
}

// Apply rechecks the entire selection before writing any files or confirming baselines.
func (p PortableSync) Apply(ctx context.Context, db *repository.Notes) error {
	if len(p.Notes) != len(p.selected) || p.plan == nil {
		return errors.New("invalid portable selection")
	}
	if len(p.selected)+len(p.retired) == 0 {
		return ctx.Err()
	}
	if err := profile().CheckPath(p.root); err != nil {
		return err
	}
	dir, err := os.Stat(p.root)
	if (p.directory == nil && !os.IsNotExist(err)) ||
		(p.directory != nil && (err != nil || !os.SameFile(dir, p.directory))) {
		return errors.New("portable checkout changed since preview")
	}
	for i, s := range p.selected {
		if err = s.check(ctx, db, p.root, p.Notes[i]); err != nil {
			return err
		}
	}
	if _, err = p.reviewRetirements(ctx, db, true); err != nil {
		return err
	}
	if err = p.batch.Check(ctx); err != nil {
		return err
	}
	if err = applyPlan(p.plan); err != nil {
		return err
	}
	for i, s := range p.selected {
		if s.baseline == s.digest {
			continue
		}
		if err = db.ConfirmPortable(ctx, p.root, p.Notes[i]); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (s portableSelection) check(ctx context.Context, db *repository.Notes, root string, n models.Memory) error {
	current, err := db.Get(ctx, s.id)
	if err != nil {
		return err
	}
	digest, err := service.Fingerprint(current)
	if err != nil || digest != s.digest || !reflect.DeepEqual(current, n) {
		return errors.New("private memory changed since preview")
	}
	baseline, err := db.Baseline(ctx, root, s.id)
	if err != nil {
		return err
	}
	if baseline != s.baseline {
		return errors.New("portable agreement changed since preview")
	}
	return nil
}

// PreparePortable previews sharing a selected note without activating it.
func (w Workspace) PreparePortable(ctx context.Context, db *repository.Notes, note models.Memory) (Review, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return Review{}, err
	}
	if service.Sensitive(models.File{Path: note.Path, Data: []byte(note.Content)}) {
		return Review{}, errors.New("redact potentially sensitive content before sharing")
	}
	baseline, err := db.Baseline(ctx, w.Root, note.ID)
	if err != nil {
		return Review{}, err
	}
	plan := filesystem.NewPlan(w.Root)
	if err = dotfiles.Push(plan, note, baseline); err != nil {
		return Review{}, err
	}
	return Review{Destination: w.Root, plan: plan}, nil
}

// CopyStatus describes one memory's entry in the current portable library.
type CopyStatus uint8

const (
	// CopyUnknown means that the manifest or note could not be verified.
	CopyUnknown CopyStatus = iota
	// CopyAbsent means there is no manifest entry for this ID.
	CopyAbsent
	// CopyCurrent means the complete record matches the private memory.
	CopyCurrent
	// CopyDifferent means the records differ, without implying which is newer.
	CopyDifferent
)

// PortableCopies reads one manifest and only the requested note files.
// A broken checkout must not prevent reading private memories.
func (w Workspace) PortableCopies(ctx context.Context, notes []models.Memory) map[string]CopyStatus {
	return w.portableCopies(ctx, notes, nil)
}

func (w Workspace) portableCopies(
	ctx context.Context,
	notes []models.Memory,
	lib *moduleLibrary,
) map[string]CopyStatus {
	if len(notes) == 0 || ctx.Err() != nil || w.Root == "" || profile().CheckPath(w.Root) != nil {
		return nil
	}
	plan := filesystem.NewPlan(w.Root)
	if lib == nil {
		lib = &moduleLibrary{}
		var err error
		lib.manifest, lib.baseline, err = dotfiles.Load(plan)
		if err != nil {
			return nil
		}
	}
	if lib.baseline == nil {
		return nil
	}
	selected := make(map[string]models.Memory, len(notes))
	status := make(map[string]CopyStatus, len(notes))
	for _, n := range notes {
		selected[n.ID] = n
		status[n.ID] = CopyAbsent
	}
	for _, entry := range lib.manifest.Entries {
		if ctx.Err() != nil {
			return nil
		}
		if n, ok := selected[entry.ID]; ok {
			status[n.ID] = compareCopy(plan, entry, n)
		}
	}
	return status
}

func compareCopy(plan *filesystem.Plan, entry models.Entry, note models.Memory) CopyStatus {
	if entry.Kind != models.Note {
		return CopyUnknown
	}
	copyNote, err := dotfiles.ReadNote(plan, entry)
	if err != nil {
		return CopyUnknown
	}
	stored, err := service.Fingerprint(copyNote)
	if err != nil {
		return CopyUnknown
	}
	local, err := service.Fingerprint(note)
	if err != nil {
		return CopyUnknown
	}
	if stored != local {
		return CopyDifferent
	}
	return CopyCurrent
}
