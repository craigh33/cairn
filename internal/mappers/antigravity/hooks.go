package antigravity

import (
	"fmt"

	native "github.com/craigh33/cairn/internal/models/antigravity"
	"github.com/craigh33/cairn/pkg/models"
)

// HookPath is shared by Antigravity clients opening this workspace.
const HookPath = ".agents/hooks.json"

// HookFile uses named hook groups and direct command handlers.
func HookFile(capture bool) models.File {
	extra := ""
	if capture {
		extra = `,
    "PreInvocation": [
      {"type": "command", "command": "cairn agent capture antigravity", "timeout": 3}
    ]`
	}
	data := fmt.Sprintf(`{
  "cairn": {
    "SessionStart": [
      {"type": "command", "command": "cairn agent session-start antigravity", "timeout": 3}
    ]%s
  }
}
`, extra)
	return models.File{Path: HookPath, Data: []byte(data)}
}

// Startup supplies reviewed wording as user context, never a system instruction.
func Startup(message string, incomplete bool) native.Response {
	if incomplete {
		if message != "" {
			message += "\n\n"
		}
		message += "Cairn refresh incomplete. Some project memories may be missing."
	}
	if message == "" {
		return native.Response{}
	}
	return native.Response{Steps: []native.Step{{Message: message}}}
}
