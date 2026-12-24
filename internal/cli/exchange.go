package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (o *options) exchange(ctx context.Context, command string, db *repository.Notes, out io.Writer) error {
	id := o.args[0]
	if err := profile().CheckPath(o.cfg.Root); err != nil {
		return err
	}
	baseline, err := db.Baseline(ctx, o.cfg.Root, id)
	if err != nil {
		return err
	}
	plan := filesystem.NewPlan(o.cfg.Root)
	if command == cmdPull {
		markers, readErr := KnownRetirements(ctx, db, "")
		if readErr != nil {
			return readErr
		}
		if _, retired := markers[id]; retired {
			return errors.New("memory retired from this library, review it before importing")
		}
		note, err := dotfiles.SelectedNote(plan, id)
		if err != nil {
			return err
		}
		if err := db.PullPortable(ctx, o.cfg.Root, note, baseline); err != nil {
			return err
		}
		return o.message(out, "pulled")
	}
	note, err := db.Get(ctx, id)
	if err != nil {
		return err
	}
	if service.Sensitive(models.File{Path: filepath.Base(note.Path), Data: []byte(note.Content)}) {
		return errors.New("redact potentially private content before sharing")
	}
	if err := dotfiles.Push(plan, note, baseline); err != nil {
		return err
	}
	if err := showPlan(out, plan, transfer{json: o.json, preview: o.preview}); err != nil {
		return err
	}
	if o.preview {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("missing home")
	}
	if err := plan.Apply(filepath.Join(home, ".local", "state", "cairn", "backups")); err != nil {
		return err
	}
	return db.ConfirmPortable(ctx, o.cfg.Root, note)
}
