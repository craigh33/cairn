package service

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
)

// BranchHandoffPrefix separates versioned branch records from legacy plain text.
const BranchHandoffPrefix = "branch-v1/"

// Handoff is the latest short progress summary for one local binding.
// Clearing the text preserves the revision so a stale session cannot recreate it.
type Handoff struct {
	HandoffState

	Revision int64  `json:"revision"`
	Text     string `json:"text,omitempty"`
}

// HandoffState records the reviewed commit and optional branch and worktree digests.
type HandoffState struct {
	Base   string `json:"base,omitempty"`
	Branch string `json:"branch,omitempty"`
	Tree   string `json:"tree,omitempty"`
}

// HandoffStore replaces one summary only if its previous revision still matches.
type HandoffStore interface {
	Handoff(context.Context, string) (Handoff, error)
	SaveHandoff(context.Context, string, Handoff) error
}

// Check rejects unsafe summaries, including malformed records read from storage.
func (h Handoff) Check() error {
	const limit = 2048
	if h.Revision < 0 || (h.Revision == 0 && h.Text != "") || len(h.Text) > limit ||
		!utf8.ValidString(h.Text) || strings.IndexFunc(h.Text, unicode.IsControl) >= 0 ||
		Sensitive(models.File{Data: []byte(h.Text)}) {
		return errors.New("use one line of up to 2048 bytes without sensitive information")
	}
	if h.HandoffState != (HandoffState{}) {
		const sha1Size, sha256Size = 20, 32
		base, baseErr := hex.DecodeString(h.Base)
		if h.Text == "" || baseErr != nil || len(base) != sha1Size && len(base) != sha256Size {
			return errors.New("invalid handoff evidence")
		}
		for _, digest := range []string{h.Branch, h.Tree} {
			if decoded, err := hex.DecodeString(digest); err != nil || digest != "" && len(decoded) != sha256Size {
				return errors.New("invalid handoff evidence")
			}
		}
	}
	return nil
}

// ReplaceHandoff compares the caller's last seen revision, including on clear.
// A nil summary clears the handoff. Replaying unchanged text is a no-op.
func ReplaceHandoff(
	ctx context.Context,
	store HandoffStore,
	key string,
	expected int64,
	summary *string,
) (Handoff, error) {
	return (HandoffState{}).Replace(ctx, store, key, expected, summary)
}

// Replace saves the branch evidence and summary in a single revision.
func (s HandoffState) Replace(
	ctx context.Context,
	store HandoffStore,
	key string,
	expected int64,
	summary *string,
) (Handoff, error) {
	current, err := store.Handoff(ctx, key)
	if err != nil {
		return Handoff{}, err
	}
	if current.Revision != expected || expected == math.MaxInt64 {
		return Handoff{}, errors.New("handoff changed, review the latest version")
	}
	next := Handoff{Revision: expected + 1}
	if summary != nil {
		next.HandoffState = s
		next.Text = strings.TrimSpace(*summary)
		if next.Text == "" {
			return Handoff{}, errors.New("provide a short project handoff")
		}
	}
	if err = next.Check(); err != nil {
		return Handoff{}, err
	}
	if next.Text == current.Text && next.HandoffState == current.HandoffState {
		return current, nil
	}
	if err = store.SaveHandoff(ctx, key, next); err != nil {
		return Handoff{}, err
	}
	return next, nil
}
