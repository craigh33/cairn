package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	cmdMemory    = "memory"
	cmdDiff      = "diff"
	cmdScan      = "scan"
	cmdPull      = "pull"
	cmdPush      = "push"
	cmdInventory = "inventory"
	cmdInit      = "init"
	cmdAdd       = "add"
	cmdList      = "list"
	cmdSearch    = "search"
	cmdShow      = "show"
	cmdUpdate    = "update"
	cmdBackup    = "backup"
	cmdRestore   = "restore"
	cmdDelete    = "delete"
	cmdRetire    = "retire"
	cmdExpiry    = "expiry"
	cmdArchive   = "archive"
)

// OpenStore constructs the selected backend after parsing local flags.
type OpenStore func(context.Context, config.Config) (*repository.Notes, error)

type options struct {
	cfg           config.Config
	scope         models.Scope
	json, preview bool
	revision      int64
	args          []string
}

// Execute runs Cairn with lazily opened storage.
func Execute(ctx context.Context, args []string, version string, out, errOut io.Writer, open OpenStore) int {
	if len(args) == 0 {
		return Run(args, version, out, errOut)
	}
	switch args[0] {
	case cmdDiff, "apply", cmdInventory:
		return restoreCommand(ctx, args[0], args[1:], out, errOut)
	case cmdScan, "import":
		return transferCommand(ctx, args[0], args[1:], out, errOut, open)
	case cmdMemory:
		if len(args) > 1 && args[1] == "health" {
			return memoryHealth(ctx, args[2:], out, errOut, open)
		}
	case cmdInit:
	default:
		return Run(args, version, out, errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		return report(errOut, err)
	}
	opts := options{cfg: cfg}
	command := args[0]
	args = args[1:]
	if command == cmdMemory {
		if len(args) == 0 {
			return Run(nil, version, out, errOut)
		}
		command, args = args[0], args[1:]
	}
	actions := map[string]func(OpenStore) *cobra.Command{
		"history": historyCommand, cmdRetire: retireCommand,
		cmdExpiry: expiryCommand, cmdArchive: archiveCommand,
	}
	if action := actions[command]; action != nil {
		cmd := action(open)
		cmd.SetOut(out)
		cmd.SetErr(errOut)
		cmd.SetArgs(args)
		return ExitCode(cmd.ExecuteContext(ctx), errOut)
	}
	if err := opts.parse(command, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Run(nil, version, out, errOut)
		}
		return Run([]string{"invalid"}, version, out, errOut)
	}
	// A backup or preview must not migrate the database it is inspecting.
	switch command {
	case cmdList, cmdSearch, cmdShow, cmdBackup:
		opts.cfg.ReadOnly = true
	case cmdPush:
		opts.cfg.ReadOnly = opts.preview
	}
	db, err := open(ctx, opts.cfg)
	if err != nil {
		return report(errOut, err)
	}
	defer db.DB.Close()
	if err := opts.run(ctx, command, db, out); err != nil {
		return report(errOut, err)
	}
	return 0
}

func report(out io.Writer, err error) int {
	_, _ = fmt.Fprintln(out, "cairn:", err)
	return 1
}

func (o *options) parse(command string, args []string) error {
	originalDriver := o.cfg.Driver
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	if command == cmdPush {
		flags.BoolVar(&o.preview, "dry-run", false, "preview without writing")
	}
	if command == cmdBackup {
		flags.StringVar(&o.scope.Directory, "directory", "", "exact project directory")
	}
	if command == cmdInit || command == cmdPull || command == cmdPush {
		flags.StringVar(&o.cfg.Root, "root", o.cfg.Root, "portable checkout")
	}
	flags.StringVar(&o.cfg.Driver, "driver", o.cfg.Driver, "database driver")
	flags.StringVar(&o.cfg.Database, "database", o.cfg.Database, "database connection")
	flags.StringVar(&o.scope.Project, "project", "", "logical project")
	flags.BoolVar(&o.json, "json", false, "use JSON")
	flags.Int64Var(&o.revision, "revision", 0, "expected revision")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	var explicitDatabase bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "database" {
			explicitDatabase = true
		}
	})
	if o.cfg.Driver != originalDriver && !explicitDatabase {
		settings, err := config.LoadDriver(o.cfg.Driver)
		if err != nil {
			return err
		}
		o.cfg.Database = settings.Database
	}
	o.args = flags.Args()
	count, ok := map[string]int{cmdPull: 1, cmdPush: 1, cmdInit: 0, cmdAdd: 1, cmdList: 0, cmdSearch: 1, cmdShow: 1, cmdUpdate: 2, cmdBackup: 1, cmdRestore: 1, cmdDelete: 1}[command]
	if !ok || len(o.args) != count {
		return errors.New("unexpected arguments")
	}
	if (command == cmdUpdate || command == cmdDelete) && o.revision < 1 {
		return errors.New("missing revision")
	}
	if o.scope.Project != "" && command != cmdAdd && command != cmdList && command != cmdSearch &&
		command != cmdBackup {
		return errors.New("unexpected scope")
	}
	return nil
}

func (o *options) run(ctx context.Context, command string, db *repository.Notes, out io.Writer) error {
	switch command {
	case cmdPull, cmdPush:
		return o.exchange(ctx, command, db, out)
	case cmdInit:
		if err := initialise(ctx, o.cfg.Root, db); err != nil {
			return err
		}
		return o.message(out, "initialised")
	case cmdRestore:
		return o.restore(ctx, db, out)
	case cmdBackup:
		return o.backup(ctx, db, out)
	case cmdSearch, cmdList:
		return o.list(ctx, command, db, out)
	case cmdShow:
		if strings.Contains(o.args[0], "/") {
			return o.showModule(ctx, db, out)
		}
		note, err := service.NewMemories(db).Get(ctx, o.args[0])
		if err != nil {
			return err
		}
		return o.print(out, note)
	}
	var note models.Memory
	if command == cmdAdd {
		note.Scope, note.Content = o.scope, o.args[0]
	} else {
		note.ID, note.Revision = o.args[0], o.revision
		if command == cmdUpdate {
			note.Content = o.args[1]
		}
	}
	saved, err := (MemorySharing{}).Save(ctx, o.cfg, db, note, command == cmdDelete)
	if err != nil {
		return err
	}
	if command == cmdDelete {
		if saved.SyncErr != nil {
			return fmt.Errorf("deleted locally, retry cairn sync: %w", saved.SyncErr)
		}
		return o.message(out, "deleted")
	}
	if saved.SyncErr != nil {
		return fmt.Errorf("saved locally, retry cairn sync: %w", saved.SyncErr)
	}
	return o.print(out, saved.Note)
}

// SavedMemory records a committed change. On SyncErr retry sync only, never the write.
type SavedMemory struct {
	Note    models.Memory // Empty after deletion.
	SyncErr error
}

// Save commits an owned note under any reviewed sharing policy, then updates approved copies.
// Only an uncommitted write returns an error.
func (s MemorySharing) Save(
	ctx context.Context, cfg config.Config, db *repository.Notes, note models.Memory, remove bool,
) (SavedMemory, error) {
	writer := *db
	s.guard(&writer, cfg)
	svc := service.NewMemories(&writer)
	var saved SavedMemory
	var err error
	switch {
	case remove:
		err = writer.Delete(ctx, note.ID, note.Revision)
	case note.ID == "" && note.Revision == 0:
		saved.Note, err = svc.Add(ctx, note.Scope, note.Content)
	default:
		saved.Note, err = svc.Update(ctx, note.ID, note.Revision, note.Content)
	}
	if err != nil {
		return SavedMemory{}, err
	}
	saved.SyncErr = s.SyncAfterSave(ctx, cfg, db)
	return saved, nil
}

func (o *options) restore(ctx context.Context, db *repository.Notes, out io.Writer) error {
	prefs, err := deliverySettings(o.cfg)
	if err != nil {
		return err
	}
	var access providerAccess
	if prefs.PrivateDir != "" {
		access, _, err = readAccess(prefs)
	}
	active := prefs.Config == o.cfg
	if !active && access.Store != "" {
		active, err = access.coversStore(ctx, prefs.Config, o.cfg, db)
	}
	if err != nil {
		return err
	}
	if active {
		lock, lockErr := filesystem.Lock(ctx, prefs.PrivateDir, "refresh.lock")
		if lockErr != nil {
			return lockErr
		}
		defer lock.Close()
	}
	known, err := KnownRetirements(ctx, db, o.cfg.Root)
	if err != nil {
		return err
	}
	markers, err := dotfiles.RestoreWithRetirements(ctx, o.args[0], db, known)
	if err != nil {
		if errors.Is(err, repository.ErrDeletedMemory) || errors.Is(err, repository.ErrRestorePath) {
			return fmt.Errorf(
				"%w. Inspect it separately with cairn memory restore --driver sqlite --database NEW.sqlite DIRECTORY",
				err,
			)
		}
		return err
	}
	if !active || len(markers) == 0 {
		return o.message(out, "restored")
	}
	stored, err := db.Retirements(ctx)
	if err != nil {
		return fmt.Errorf("restored locally, retry cairn sync: %w", err)
	}
	retired := make(map[string]repository.Retirement, len(markers))
	for _, marker := range markers {
		retired[marker.ID] = stored[marker.ID]
	}
	manifest, _, readErr := dotfiles.Load(filesystem.NewPlan(o.cfg.Root))
	if readErr != nil {
		return fmt.Errorf("restored locally, retry cairn sync: %w", readErr)
	}
	approved := access.Local || len(access.Providers) > 0
	if err = reconcileRetirements(ctx, prefs, db, manifest, retired, approved); err != nil {
		return fmt.Errorf("restored locally, retry cairn sync: %w", err)
	}
	return o.message(out, "restored")
}

func (o *options) backup(ctx context.Context, db *repository.Notes, out io.Writer) error {
	notes, err := service.NewMemories(db).Search(ctx, o.scope, "")
	if err != nil {
		return err
	}
	retired, readErr := db.Retirements(ctx)
	if readErr != nil {
		return readErr
	}
	var markers []models.Retirement
	for _, r := range retired {
		if r.Marker.ScopeID == models.StableID("retired", o.scope, "") {
			markers = append(markers, r.Marker)
		}
	}
	slices.SortFunc(markers, func(a, b models.Retirement) int { return strings.Compare(a.ID, b.ID) })
	if err := dotfiles.Backup(o.args[0], notes, markers...); err != nil {
		return err
	}
	if o.json {
		return writeJSON(out, map[string]any{cmdStatus: "backed up", "notes": len(notes), "retirements": len(markers)})
	}
	return o.message(out, fmt.Sprintf("backed up · notes %d · retirements %d", len(notes), len(markers)))
}

func (o *options) list(ctx context.Context, command string, db *repository.Notes, out io.Writer) error {
	var query string
	if command == cmdSearch {
		query = o.args[0]
	}
	notes, err := service.NewMemories(db).Search(ctx, o.scope, query)
	if err != nil {
		return err
	}
	prefs, err := deliverySettings(o.cfg)
	if err != nil {
		return err
	}
	var external []ModuleMemory
	if prefs.PrivateDir == "" {
		prefs, err = config.LocalProfile()
		prefs.Config = o.cfg
	} else {
		external, err = LibraryModules(ctx, prefs, db)
	}
	if err != nil {
		return err
	}
	notes = activeMemories(ctx, prefs, notes)
	for _, item := range external {
		if item.Note.Expiry == nil && item.Note.Scope == o.scope &&
			strings.Contains(strings.ToLower(item.Note.Content), strings.ToLower(query)) {
			notes = append(notes, item.Qualified())
		}
	}
	if o.json {
		return writeJSON(out, notes)
	}
	for _, note := range notes {
		if err := o.print(out, note); err != nil {
			return err
		}
	}
	return nil
}

func (o *options) print(out io.Writer, note models.Memory) error {
	if o.json {
		return writeJSON(out, note)
	}
	if _, err := fmt.Fprintf(out, "%s  r%d  %s\n", note.ID, note.Revision, note.Content); err != nil {
		return errors.New("cannot write note")
	}
	return nil
}

func (o *options) message(out io.Writer, message string) error {
	if o.json {
		return writeJSON(out, map[string]string{"status": message})
	}
	if _, err := fmt.Fprintln(out, message); err != nil {
		return errors.New("cannot write status")
	}
	return nil
}

func writeJSON(out io.Writer, value any) error {
	if err := json.NewEncoder(out).Encode(value); err != nil {
		return errors.New("cannot write JSON")
	}
	return nil
}

func (o *options) showModule(ctx context.Context, db *repository.Notes, out io.Writer) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	items, err := LibraryModules(ctx, prefs, db)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.key() == o.args[0] {
			return o.print(out, item.Qualified())
		}
	}
	return errors.New("no such enabled module memory")
}
