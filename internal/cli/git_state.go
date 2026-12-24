package cli

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	gitFile        = "git-sync.json"
	gitConsentLock = "git-sync.lock"
)

// GitStatus describes the local opt-in without probing the repository or store.
type GitStatus struct {
	Enabled bool           `json:"enabled"`
	Paused  bool           `json:"paused"`
	Binding backup.Binding `json:"-"`
	Pending []string       `json:"pending,omitempty"`
	Retry   bool           `json:"retry,omitempty"`
}

type gitState struct {
	Binding    backup.Binding    `json:"binding"`
	Storage    string            `json:"storage"`
	Store      string            `json:"store"`
	DatabaseID string            `json:"database_id,omitempty"`
	RemoteID   string            `json:"remote_id,omitempty"`
	Paused     bool              `json:"paused,omitempty"`
	Head       string            `json:"head,omitempty"`
	Agreement  map[string]string `json:"agreement,omitempty"`
	Pending    []string          `json:"pending,omitempty"`
	Journal    *gitReceipt       `json:"journal,omitempty"`
}

// Record keys and fingerprints. A successful push may have been interrupted before acknowledgement.
type gitReceipt struct {
	Removals  map[string]string `json:"removals,omitempty"`
	Modules   bool              `json:"modules,omitempty"`
	Before    backup.Tips       `json:"before"`
	Remote    string            `json:"remote"`
	Commit    string            `json:"commit"`
	Local     string            `json:"local"`
	Outgoing  []string          `json:"outgoing,omitempty"`
	Agreement map[string]string `json:"agreement,omitempty"`
}

func readGitState(prefs config.Settings) (gitState, []byte, error) {
	var s gitState
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return s, nil, err
	}
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(gitFile)
	if err != nil || !found {
		return s, nil, err
	}
	if json.Unmarshal(data, &s) != nil ||
		s.Binding.Remote != "" && (s.Binding.Validate() != nil || s.Store == "" || s.Storage == "") {
		return gitState{}, data, errors.New("invalid Git sync settings, disconnect before reconnecting")
	}
	return s, data, nil
}

func (s *gitState) status() GitStatus {
	return GitStatus{
		Binding: s.Binding,
		Enabled: s.Binding.Remote != "",
		Paused:  s.Paused,
		Pending: s.Pending,
		Retry:   s.Journal != nil,
	}
}

// GitSyncStatus reads the separate two-way settings, including when the remote is unavailable.
func GitSyncStatus(prefs config.Settings) (GitStatus, error) {
	s, _, err := readGitState(prefs)
	return s.status(), err
}

func (s *gitState) bind(ctx context.Context, prefs config.Settings, db *repository.Notes, p *GitPlan) error {
	store, err := db.StoreID(ctx)
	if err != nil || store == "" {
		return errors.New("run cairn sync before connecting Git")
	}
	if !p.initial {
		if s.Binding.Remote == "" {
			return errors.New("enable Git sync first")
		}
		return s.check(prefs, store)
	}
	if s.Binding.Remote != "" {
		return errors.New("disconnect the current Git sync before changing destination")
	}
	b := p.Binding
	b.Published = ""
	b.Base = cmp.Or(b.Base, "main")
	b.Branch = cmp.Or(b.Branch, "cairn")
	b.Folder = cmp.Or(b.Folder, ".cairn")
	if err = b.Validate(); err != nil {
		return err
	}
	storage, err := syncStorage(prefs)
	if err != nil {
		return err
	}
	*s = gitState{Binding: b, Storage: storage, Store: store}
	if prefs.Config.Driver == config.SQLite {
		s.DatabaseID, err = filesystem.FileID(prefs.Config.Database)
		if err != nil {
			return err
		}
	}
	if filepath.IsAbs(b.Remote) {
		s.RemoteID, err = filesystem.DirectoryID(b.Remote)
		if err != nil {
			return errors.New("cannot verify local Git repository")
		}
	}
	return s.check(prefs, store)
}

func (s *gitState) verify(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	prior []byte,
	generation string,
	install gitInstall,
	installed bool,
) error {
	if err := install.Check(ctx, installed); err != nil {
		return err
	}
	current, err := config.ReadSettings("")
	if err != nil || current.Config != prefs.Config || current.PrivateDir != prefs.PrivateDir {
		return errors.New("git sync library changed")
	}
	store, err := db.StoreID(ctx)
	if err != nil {
		return err
	}
	_, raw, err := readGitState(prefs)
	if err != nil || !bytes.Equal(raw, prior) {
		return errors.New("git sync consent changed, review again")
	}
	access, _, err := readAccess(prefs)
	if err != nil || access.Generation != generation {
		return errors.New("local agent access changed, review again")
	}
	return s.check(current, store)
}

func (s *gitState) check(prefs config.Settings, store string) error {
	storage, err := syncStorage(prefs)
	if err != nil || s.Storage != storage || s.Store != store || store == "" {
		return errors.New("git sync storage changed, disconnect and review the library again")
	}
	if prefs.Config.Driver == config.SQLite {
		id, e := filesystem.FileID(prefs.Config.Database)
		if e != nil || s.DatabaseID != id {
			return errors.New("local database changed, review Git sync again")
		}
	}
	if filepath.IsAbs(s.Binding.Remote) {
		key, e := filesystem.DirectoryID(s.Binding.Remote)
		if e != nil || s.RemoteID != key {
			return errors.New("git sync repository unavailable or replaced")
		}
	}
	return nil
}

func (s *gitState) save(ctx context.Context, prefs config.Settings, prior []byte) ([]byte, error) {
	next, err := json.Marshal(s)
	if err != nil {
		return nil, errors.New("cannot encode private Git sync state")
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, gitConsentLock)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	actual, _, err := filesystem.NewPlan(prefs.PrivateDir).Read(gitFile)
	if err != nil || !bytes.Equal(actual, prior) {
		return nil, errors.New("git sync consent changed, review again")
	}
	if bytes.Equal(next, actual) {
		return actual, nil
	}
	return next, filesystem.ReplacePrivate(prefs.PrivateDir, gitFile, next, actual)
}

// PauseGitSync prevents further cycles while retaining the agreement.
func PauseGitSync(ctx context.Context, prefs config.Settings) error {
	return stopGitSync(ctx, prefs, true)
}

// DisconnectGitSync revokes only two-way sync and forgets the local agreement.
func DisconnectGitSync(ctx context.Context, prefs config.Settings) error {
	return stopGitSync(ctx, prefs, false)
}

func stopGitSync(ctx context.Context, prefs config.Settings, pause bool) error {
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, gitConsentLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A push can advance the agreement while we wait. Pause the latest copy.
	s, raw, err := readGitState(prefs)
	if raw == nil || pause && (err != nil || s.Binding.Remote == "") {
		return err
	}
	if pause {
		s.Paused = true
	} else {
		s = gitState{}
	}
	next, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return filesystem.ReplacePrivate(prefs.PrivateDir, gitFile, next, raw)
}

func (s *gitState) reconcile(
	ctx context.Context,
	db *repository.Notes,
	local backup.Inventory,
	x *backup.Exchange,
	p *GitPlan,
) (backup.Merge, error) {
	j := s.Journal
	if j != nil {
		local = j.installed(local)
		published := j.Commit != j.Before.Head
		switch {
		case x.Tips.Head == j.Commit && j.Remote == x.Remote.Digest() && (published || j.Local == local.Digest()):
			s.Agreement = j.Agreement
		case published && x.Tips.Head != j.Commit && x.Tips.Head != j.Before.Head && x.Includes(ctx, j.Commit):
			// The exact commit binds the published tree, even when a later edit changed the inventory.
			s.Agreement = j.Agreement
		case s.Head == "" && !p.review && x.Tips != j.Before:
			return backup.Merge{}, errors.New("repository changed before first publication, run cairn repo sync review")
		}
	}
	retired, err := db.Retirements(ctx)
	if err != nil {
		return backup.Merge{}, err
	}
	if s.Agreement == nil {
		s.Agreement = make(map[string]string)
	}
	for id := range retired {
		key := "entry/" + id
		if !strings.HasPrefix(s.Agreement[key], "retired/") {
			s.Agreement[key] = "retired/local"
		}
	}
	// Replay a rejected publication only if both resulting inventories exactly match the approved transaction.
	if !p.review && j != nil && j.Before == x.Tips && j.Local == local.Digest() {
		retry := backup.Merge{
			Local:     local,
			Remote:    x.Remote,
			Agreement: j.Agreement,
			Outgoing:  j.Outgoing,
			Pending:   s.Pending,
		}
		if retry.Replay(s.Agreement) == nil && retry.Remote.Digest() == j.Remote {
			return retry, nil
		}
	}
	m, err := backup.Reconcile(local, x.Remote, s.Agreement, p.review, p.choices)
	if err != nil {
		return backup.Merge{}, err
	}
	if len(m.Remote.Files) == 0 && len(m.Pending) == 0 {
		m.Remote = m.Local
	}
	return m, nil
}

// A bundle scan still sees assets left by an interrupted removal. Reconcile the
// reviewed result only when all remaining files match the recorded installation.
func (j *gitReceipt) installed(local backup.Inventory) backup.Inventory {
	if len(j.Removals) == 0 {
		return local
	}
	candidate := local
	candidate.Files = slices.DeleteFunc(slices.Clone(local.Files), func(f models.File) bool {
		hash, ok := j.Removals[f.Path]
		return ok && hash == fmt.Sprintf("%x", sha256.Sum256(f.Data))
	})
	if candidate.Digest() == j.Local {
		return candidate
	}
	return local
}
