package models

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// MaxThreadTurns limits the number of visible messages in a discussion.
	MaxThreadTurns = 256
	// MaxThreadBytes limits the complete versioned JSON record.
	MaxThreadBytes = 1 << 20
	// MaxTurnBytes limits one UTF-8 message without truncating code blocks.
	MaxTurnBytes = 64 << 10
	// MaxThreadTitleBytes limits the single-line title.
	MaxThreadTitleBytes = 160
	// RedactedTurn replaces an erased message while preserving its place and links.
	RedactedTurn = "[redacted]"
)

// Thread is a private, revisioned project discussion.
type Thread struct {
	ID       string `json:"id"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
	Turns    []Turn `json:"turns"`
}

// ThreadSummary contains no messages.
type ThreadSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
	Count    int    `json:"count"`
}

// Turn is a visible user or agent message. SourceID identifies the original
// stream. SourcePosition and At are optional and never inferred from local time.
type Turn struct {
	ID             string     `json:"id"`
	Position       int        `json:"position"`
	ParentID       string     `json:"parent_id,omitempty"`
	Speaker        string     `json:"speaker"`
	Origin         string     `json:"origin"`
	SourceID       string     `json:"source_id,omitempty"`
	SourcePosition int        `json:"source_position,omitempty"`
	At             *time.Time `json:"at,omitempty"`
	Text           string     `json:"text"`
	Redacted       bool       `json:"redacted,omitempty"`
	Open           bool       `json:"open,omitempty"`
}

// Validate checks message order, provenance and branch links inside this project.
func (t Thread) Validate() error {
	id, err := uuid.Parse(t.ID)
	if err != nil || id == uuid.Nil || id.String() != t.ID || !ValidName(t.Project) || t.Revision < 1 ||
		len(t.Turns) < 1 || len(t.Turns) > MaxThreadTurns {
		return errors.New("invalid project, thread identity, revision or turn count")
	}
	if len(t.Title) > MaxThreadTitleBytes || strings.ContainsAny(t.Title, "\u2028\u2029") ||
		strings.IndexFunc(t.Title, unicode.IsControl) >= 0 || ValidateTurnText(t.Title) != nil {
		return errors.New("choose a short, single-line discussion title")
	}
	seen := make(map[string]bool, len(t.Turns))
	last := map[[2]string]int{}
	for i, turn := range t.Turns {
		if err = turn.Validate(); err != nil {
			return err
		}
		if turn.Position != i+1 || seen[turn.ID] || turn.ParentID != "" && !seen[turn.ParentID] {
			return errors.New("turns need unique IDs, ordered positions and earlier parents")
		}
		seen[turn.ID] = true
		if turn.SourcePosition != 0 {
			source := [2]string{turn.Origin, turn.SourceID}
			if last[source] >= turn.SourcePosition {
				return errors.New("source positions must increase in their original stream")
			}
			last[source] = turn.SourcePosition
		}
	}
	return nil
}

// Validate checks one visible message before storage.
func (t Turn) Validate() error {
	id, err := uuid.Parse(t.ID)
	if err != nil || id == uuid.Nil || id.String() != t.ID || t.Position < 1 || t.SourcePosition < 0 ||
		!ValidName(t.Origin) || t.SourceID != "" && !ValidName(t.SourceID) || t.At != nil && t.At.IsZero() {
		return errors.New("invalid turn identity, origin, position or time")
	}
	if t.Speaker != "user" && t.Speaker != "agent" {
		return errors.New("choose visible user or agent messages only")
	}
	if t.Redacted && (t.Text != RedactedTurn || t.Open) {
		return errors.New("a redacted turn may contain only the placeholder")
	}
	return ValidateTurnText(t.Text)
}

// ValidateTurnText checks the size and safety of a message before it gets an identity.
func ValidateTurnText(text string) error {
	if len(text) > MaxTurnBytes || !utf8.ValidString(text) || strings.TrimSpace(text) == "" {
		return errors.New("each turn must contain up to 64 KiB of UTF-8 text")
	}
	for _, r := range text {
		if (unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t') || unicode.Is(unicode.Bidi_Control, r) {
			return errors.New("remove control characters from the message")
		}
	}
	return nil
}
