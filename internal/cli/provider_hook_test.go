package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestProviderHook(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		tool, path, before, added string
	}{
		{"claude", ".claude/settings.json",
			`"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"other"}]}%s],"Stop":[]}`,
			`{"matcher":"startup","hooks":[{"type":"command","command":"cairn agent portable claude"}]}`},
		{"codex", ".codex/hooks.json",
			`"hooks":{"SessionStart":[{"matcher":"resume","hooks":[{"type":"command","command":"other"}]}%s]}`,
			`{"matcher":"startup","hooks":[{"type":"command","command":"cairn agent portable codex"}]}`},
		{"cursor", ".cursor/hooks.json",
			`"version":1,"hooks":{"sessionStart":[{"command":"other"}%s],"sessionEnd":[]}`,
			`{"command":"cairn agent portable cursor"}`},
		{"kiro", ".kiro/hooks/cairn.json",
			`"version":"v1","hooks":[{"name":"other","trigger":"Stop","action":{"type":"agent","prompt":"other"}}%s]`,
			`{"name":"cairn","trigger":"SessionStart","action":{"type":"command","command":"cairn agent portable kiro"}}`},
		{"antigravity", ".gemini/config/hooks.json",
			`"other":{"Stop":[]},"cairn":{"SessionStart":[{"type":"command","command":"other"}%s]}`,
			`{"type":"command","command":"cairn agent portable antigravity"}`},
	} {
		t.Run(test.tool, func(t *testing.T) {
			t.Parallel()
			path, err := cli.ProviderHookPath(test.tool)
			if err != nil || path != test.path {
				t.Fatalf("path %q: %v", path, err)
			}
			fresh, err := cli.ProviderHook(test.tool, nil)
			if err != nil || !json.Valid(fresh) || bytes.Count(fresh, []byte("cairn agent portable "+test.tool)) != 1 {
				t.Fatalf("new file %s: %v", fresh, err)
			}
			settings := func(insert string) []byte {
				return []byte(`{"extra":9007199254740993,` + strings.ReplaceAll(test.before, "%s", insert) + "}")
			}
			got, err := cli.ProviderHook(test.tool, settings(""))
			if err != nil {
				t.Fatal(err)
			}
			want := settings("," + test.added)
			if !bytes.Contains(got, []byte("9007199254740993")) || !sameHookJSON(t, got, want) {
				t.Fatalf("merged %s, want %s", got, want)
			}
			checkHookRepeat(t, test.tool, fresh, got, want)
			if _, err := cli.ProviderHook(test.tool, settings(","+test.added+","+test.added)); err == nil {
				t.Fatal("accepted duplicate startup commands")
			}
		})
	}
}

func checkHookRepeat(t *testing.T, tool string, inputs ...[]byte) {
	t.Helper()
	for _, original := range inputs {
		again, repeatErr := cli.ProviderHook(tool, original)
		if repeatErr != nil || !bytes.Equal(original, again) {
			t.Fatalf("repeat changed file %s: %v", again, repeatErr)
		}
	}
}

func sameHookJSON(t *testing.T, got, want []byte) bool {
	t.Helper()
	var result, expected any
	if err := json.Unmarshal(got, &result); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &expected); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(result, expected)
}

func TestProviderHookConflicts(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ tool, input string }{
		{"unknown", "{}"}, {"claude", ""}, {"claude", "null"}, {"codex", "[]"}, {"cursor", "{}{}"},
		{"codex", `{"hooks":null}`},
		{"claude", `{"disableAllHooks":true}`},
		{"claude", `{"hooks":{"SessionStart":[{"hooks":[{"type":"http"}]}]}}`},
		{"codex", `{"hooks":{"SessionStart":[{"matcher":false,"hooks":[{"type":"command","command":"other"}]}]}}`},
		{"claude", `{"hooks":{"SessionStart":{}}}`},
		{"claude", `{"hooks":{"SessionStart":[{"hooks":[null]}]}}`},
		{"claude", `{"hooks":{"SessionStart":[{"command":"other"}]}}`},
		{"claude", `{"env":{"x":1,"\u0078":2}}`},
		{"codex", `{"hooks":{},"hooks":{}}`},
		{"codex", `{"hooks":{"Stop":[{"hooks":[{"command":"cairn agent portable codex"}]}]}}`},
		{"cursor", `{"hooks":{}}`},
		{"cursor", `{"version":1,"hooks":{"SessionStart":[]}}`},
		{"cursor", `{"version":"1","hooks":{}}`},
		{"cursor", `{"version":1,"hooks":{"sessionStart":[{"command":"cairn agent portable claude"}]}}`},
		{"cursor", `{"version":1,"hooks":{"sessionStart":[{"command":"cairn agent portable cursor --changed"}]}}`},
		{"kiro", `{"version":"v2","hooks":[]}`},
		{"kiro", `{"version":"v1","hooks":[{"name":"cairn","trigger":"Stop","action":{"type":"command","command":"other"}}]}`},
		{"antigravity", `{"cairn":{"enabled":false}}`},
		{"antigravity", `{"other":{"SessionStart":[{"type":"command","command":"cairn agent portable antigravity"}]}}`},
	} {
		got, err := cli.ProviderHook(test.tool, []byte(test.input))
		if err == nil || got != nil {
			t.Errorf("should reject %s %q", test.tool, test.input)
		}
	}
}

func TestWriteProviderContext(t *testing.T) {
	t.Parallel()
	const common = `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"one\ntwo"}}`
	for tool, want := range map[string]string{
		"codex": common, "claude": common, "kiro": "one\ntwo",
		"cursor":      `{"additional_context":"one\ntwo"}`,
		"antigravity": `{"injectSteps":[{"userMessage":"one\ntwo"}]}`,
	} {
		var out bytes.Buffer
		if err := cli.WriteProviderContext(&out, tool, "one\ntwo"); err != nil {
			t.Fatal(err)
		}
		if tool == "kiro" && out.String() != want || tool != "kiro" && !sameHookJSON(t, out.Bytes(), []byte(want)) {
			t.Errorf("%s returned %q", tool, out.String())
		}
		out.Reset()
		if err := cli.WriteProviderContext(&out, tool, ""); err != nil {
			t.Fatal(err)
		}
		if tool == "kiro" && out.Len() != 0 || tool != "kiro" && strings.TrimSpace(out.String()) != "{}" {
			t.Errorf("unexpected empty context for %s: %q", tool, out.String())
		}
		if err := cli.WriteProviderContext(failingHookWriter{}, tool, "one"); err == nil {
			t.Errorf("%s ignored output error", tool)
		}
	}
	if err := cli.WriteProviderContext(io.Discard, "unknown", "one"); err == nil {
		t.Fatal("accepted an unknown provider")
	}
}

type failingHookWriter struct{}

func (failingHookWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
