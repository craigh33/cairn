package service

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
)

type threadExport struct {
	Version int           `json:"version"`
	Thread  models.Thread `json:"thread"`
}

// AppendTurns accepts a reviewed batch in source order. Existing IDs are
// immutable and cannot bring back a turn's discarded text on replay.
func AppendTurns(before models.Thread, turns []models.Turn) (models.Thread, error) {
	if len(turns) == 0 || len(turns) > models.MaxThreadTurns || before.Revision == math.MaxInt64 {
		return models.Thread{}, errors.New("choose a nonempty batch within the thread limits")
	}
	if (before.Revision != 0 || len(before.Turns) != 0) && before.Validate() != nil {
		return models.Thread{}, errors.New("invalid original discussion")
	}
	next := before
	next.Turns = slices.Clone(before.Turns)
	known := make(map[string]int, len(next.Turns))
	for _, t := range next.Turns {
		known[t.ID] = t.Position
	}
	last := 0
	for _, incoming := range turns {
		position := cmp.Or(known[incoming.ID], len(next.Turns)+1)
		if position <= last || incoming.Position != 0 && incoming.Position != position {
			return models.Thread{}, errors.New("turns have changed order, review the source")
		}
		last = position
		incoming.Position = position
		if position > len(next.Turns) {
			known[incoming.ID] = position
			next.Turns = append(next.Turns, incoming)
			continue
		}
		saved := next.Turns[position-1]
		incoming.Open = saved.Open
		if saved.Redacted {
			incoming.Redacted, incoming.Text = true, models.RedactedTurn
		}
		if !sameTurn(saved, incoming) {
			return models.Thread{}, errors.New("turn changed, review the source or branch from an earlier message")
		}
	}
	if len(next.Turns) > len(before.Turns) {
		next.Revision++
	}
	if _, err := ExportThread(next); err != nil {
		return models.Thread{}, err
	}
	return next, nil
}

func sameTurn(left, right models.Turn) bool {
	if left.At != nil && right.At != nil && left.At.Equal(*right.At) {
		left.At = right.At
	}
	return left == right
}

// CheckThreadChange permits corrections to the title and open questions,
// explicit redaction and additional turns. It never rewrites attribution.
func CheckThreadChange(before, next models.Thread) error {
	if before.Project != next.Project || before.ID != next.ID || next.Revision != before.Revision+1 ||
		len(next.Turns) < len(before.Turns) {
		return errors.New("discussion changed, review the current revision")
	}
	for i, old := range before.Turns {
		t := next.Turns[i]
		old.Open = t.Open
		if t.Redacted {
			old.Text, old.Redacted = models.RedactedTurn, true
		}
		if !sameTurn(old, t) {
			return errors.New("saved turns can only be redacted or marked open or resolved")
		}
	}
	return nil
}

// ExportThread encodes one complete v1 discussion for private storage or an
// explicitly reviewed export. It includes no permissions or transfer state.
func ExportThread(t models.Thread) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	visible := newMessageValidator()
	if !visible(t.Title) || !visible(t.Project) {
		return nil, errors.New("remove private details from the title or project label")
	}
	for _, turn := range t.Turns {
		if !visible(turn.Text) || !visible(turn.Origin) || turn.SourceID != "" && !visible(turn.SourceID) {
			return nil, errors.New("use only visible messages without sensitive content")
		}
	}
	raw, err := json.Marshal(threadExport{Version: 1, Thread: t})
	if err != nil || len(raw) > models.MaxThreadBytes {
		return nil, errors.New("discussion must fit in a 1 MiB export")
	}
	return raw, nil
}

// DecodeThread checks a complete reviewed v1 export without changing its contents.
func DecodeThread(raw []byte) (models.Thread, error) {
	invalid := errors.New("invalid or unsupported discussion export")
	if len(raw) > models.MaxThreadBytes || !utf8.Valid(raw) || !json.Valid(raw) ||
		!threadFields(json.NewDecoder(bytes.NewReader(raw)), 0) {
		return models.Thread{}, invalid
	}
	var file threadExport
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&file) != nil || file.Version != 1 {
		return models.Thread{}, invalid
	}
	if _, err := ExportThread(file.Thread); err != nil {
		return models.Thread{}, err
	}
	return file.Thread, nil
}

// encoding/json accepts duplicate keys and case-insensitive field names.
func threadFields(d *json.Decoder, depth int) bool {
	const maxDepth = 4
	token, err := d.Token()
	if err != nil || token == nil || depth > maxDepth {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	names := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, readErr := d.Token()
			name, isString := key.(string)
			if readErr != nil || !isString || names[name] || !models.ValidName(name) || name != strings.ToLower(name) {
				return false
			}
			names[name] = true
		}
		if !threadFields(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}
