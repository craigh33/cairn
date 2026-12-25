package service

import (
	"crypto/sha256"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

// ParseTranscript reads a numbered, explicitly attributed paste. Apply redactions
// and validate with ExportThread before displaying or storing its contents.
func ParseTranscript(raw []byte, project, origin, stream string) (models.Thread, error) {
	if !models.ValidName(project) || !models.ValidName(origin) || !models.ValidName(stream) {
		return models.Thread{}, errors.New("choose a project, source and stable stream name")
	}
	if len(raw) > models.MaxThreadBytes || !utf8.Valid(raw) {
		return models.Thread{}, errors.New("paste up to 1 MiB of UTF-8 text")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	heading, body, ok := strings.Cut(text, "\n")
	title, labelled := strings.CutPrefix(heading, "Title: ")
	if !labelled || !ok || strings.ContainsRune(text, '\r') {
		return models.Thread{}, errors.New("start with Title: and a short, single-line discussion title")
	}
	const version = 8
	key := strings.Join([]string{"cairn-discussion", project, origin, stream}, "\x00")
	id := uuid.NewHash(sha256.New(), uuid.NameSpaceURL, []byte(key), version)
	thread := models.Thread{ID: id.String(), Project: project, Title: title, Revision: 1}
	var message strings.Builder
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		if rest, more := strings.CutPrefix(line, "| "); more && len(thread.Turns) > 0 {
			message.WriteByte('\n')
			message.WriteString(rest)
			continue
		}
		if len(thread.Turns) > 0 {
			thread.Turns[len(thread.Turns)-1].Text = message.String()
			message.Reset()
		}
		number, entry, numbered := strings.Cut(line, " ")
		role, words, speaker := strings.Cut(entry, ": ")
		pos := len(thread.Turns) + 1
		if !numbered || !speaker || number != strconv.Itoa(pos) || role != "user" && role != "agent" {
			return models.Thread{}, errors.New(
				"number each visible user or agent message in order, e.g. 1 user: text, and prefix continuations with | and a space",
			)
		}
		if pos > models.MaxThreadTurns {
			return models.Thread{}, errors.New("choose at most 256 messages")
		}
		thread.Turns = append(thread.Turns, models.Turn{
			ID: uuid.NewHash(sha256.New(), id, []byte(number), version).String(), Position: pos,
			Speaker: role, Origin: origin, SourceID: stream, SourcePosition: pos,
		})
		message.WriteString(words)
	}
	thread.Turns[len(thread.Turns)-1].Text = message.String()
	if err := thread.Validate(); err != nil {
		return models.Thread{}, err
	}
	return thread, nil
}

// TurnPositions expands one-based, inclusive ranges in source order. An
// unspecified selection means every turn in this particular document.
func TurnPositions(spec string, count int) ([]int, error) {
	if count < 1 || count > models.MaxThreadTurns {
		return nil, errors.New("choose a discussion with 1 to 256 messages")
	}
	if spec == "" {
		spec = "1-" + strconv.Itoa(count)
	}
	var positions []int
	last := 0
	for token := range strings.SplitSeq(spec, ",") {
		start, end, ok := turnRange(token, count)
		if !ok || start <= last {
			return nil, errors.New("choose ascending, non-overlapping turn numbers within the discussion")
		}
		for i := start; i <= end; i++ {
			positions = append(positions, i)
		}
		last = end
	}
	return positions, nil
}

func turnRange(token string, limit int) (int, int, bool) {
	left, right, pair := strings.Cut(token, "-")
	if !pair {
		right = left
	}
	start, e1 := strconv.Atoi(left)
	end, e2 := strconv.Atoi(right)
	return start, end, e1 == nil && e2 == nil && left == strconv.Itoa(start) && right == strconv.Itoa(end) &&
		start >= 1 && end >= start && end <= limit
}

type turnSpan struct{ start, end int }

// SelectTurns keeps the original positions and applies redactions to the
// original, one-based Unicode code points before returning a reviewable copy.
func SelectTurns(thread models.Thread, spec string, redactions []string) ([]models.Turn, error) {
	if err := thread.Validate(); err != nil {
		return nil, err
	}
	positions, err := TurnPositions(spec, len(thread.Turns))
	if err != nil {
		return nil, err
	}
	if len(redactions) > models.MaxThreadTurns {
		return nil, errors.New("use at most 256 redactions")
	}
	spans := make(map[int][]turnSpan, len(positions))
	for _, n := range positions {
		spans[n] = nil
	}
	for _, redaction := range redactions {
		label, part, partial := strings.Cut(redaction, ":")
		n, e := strconv.Atoi(label)
		prior, selected := spans[n]
		if e != nil || !selected || label != strconv.Itoa(n) || thread.Turns[n-1].Redacted {
			return nil, errors.New("choose a visible, selected turn to redact")
		}
		size := utf8.RuneCountInString(thread.Turns[n-1].Text)
		if !partial {
			part = "1-" + strconv.Itoa(size)
		}
		start, end, ok := turnRange(part, size)
		if !ok || len(prior) > 0 && start <= prior[len(prior)-1].end {
			return nil, errors.New("choose ascending character ranges within one turn, e.g. 2:4-8")
		}
		spans[n] = append(prior, turnSpan{start, end})
	}
	visible := newMessageValidator()
	selected := make([]models.Turn, 0, len(positions))
	for _, n := range positions {
		turn := thread.Turns[n-1]
		if len(spans[n]) > 0 {
			turn = redactSpans(turn, spans[n])
		}
		if !visible(turn.Text) {
			return nil, errors.New("remove hidden messages, raw tool output or sensitive content before import")
		}
		selected = append(selected, turn)
	}
	return selected, nil
}

func newMessageValidator() func(string) bool {
	sensitive := sensitiveContent()
	hidden := regexp.MustCompile(
		`(?im)^\s*(?:\d+\s+)?(?:system|developer|tool(?:[_ ](?:output|result|call))?|analysis|reasoning|thinking|assistant|user|agent|attachment)\s*:` +
			`|</?(?:think|thinking|analysis|reasoning|system|developer|tool(?:_result|_call)?)(?:\s|>)` +
			`|"(?:role|tool_calls|tool_result|reasoning_content)"\s*:` +
			`|["'](?:api[_-]?key|password|(?:(?:access|refresh|id)[_-]?)?token|secret)["']\s*[:=]\s*\S` +
			`|\bgithub_pat_[a-z0-9_]{20,}|\bglpat-[a-z0-9_-]{20,}` +
			`|\b(?:aws[_-]?)?secret[_-]?access[_-]?key["']?\s*[:=]\s*["']?[a-z0-9+/=]{40}` +
			`|\bauthorization["']?\s*:\s*["']?(?:bearer|basic)\s+\S|\bsk-[a-z0-9_-]{12,}|\bdata:[^,\s]*;base64,`,
	)
	return func(text string) bool {
		return models.ValidateTurnText(text) == nil &&
			!strings.ContainsRune(strings.ReplaceAll(text, "\r\n", "\n"), '\r') &&
			!sensitive.MatchString(text) && !hidden.MatchString(text)
	}
}

func redactSpans(turn models.Turn, spans []turnSpan) models.Turn {
	text := []rune(turn.Text)
	var b strings.Builder
	last := 0
	for _, span := range spans {
		if last == 0 || last < span.start-1 {
			b.WriteString(string(text[last : span.start-1]))
			b.WriteString(models.RedactedTurn)
		}
		last = span.end
	}
	b.WriteString(string(text[last:]))
	turn.Text = b.String()
	if turn.Text == models.RedactedTurn {
		turn.Redacted = true
		turn.Open = false
	}
	return turn
}
