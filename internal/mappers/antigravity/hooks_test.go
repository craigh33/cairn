package antigravity_test

import (
	"encoding/json"
	"testing"

	mapper "github.com/craigh33/cairn/internal/mappers/antigravity"
)

func TestWorkspaceHooks(t *testing.T) {
	t.Parallel()
	for _, capture := range []bool{true, false} {
		file := mapper.HookFile(capture)
		var groups map[string]map[string][]handler
		if file.Path != ".agents/hooks.json" || json.Unmarshal(file.Data, &groups) != nil || len(groups) != 1 {
			t.Fatal("invalid hook template")
		}
		want := map[string]string{"SessionStart": "cairn agent session-start antigravity"}
		if capture {
			want["PreInvocation"] = "cairn agent capture antigravity"
		}
		if len(groups["cairn"]) != len(want) {
			t.Fatal(groups)
		}
		for event, cmd := range want {
			checkCommand(t, groups["cairn"][event], cmd)
		}
	}
}

type handler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

func checkCommand(t *testing.T, handlers []handler, cmd string) {
	t.Helper()
	if len(handlers) != 1 || handlers[0].Type != "command" || handlers[0].Command != cmd || handlers[0].Timeout != 3 {
		t.Fatal(cmd, handlers)
	}
}
