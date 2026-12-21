package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	google "github.com/craigh33/cairn/internal/mappers/antigravity"
)

const (
	sessionEvent    = "SessionStart"
	hookCommand     = "command"
	cursorEvent     = "sessionStart"
	portableCommand = "cairn agent portable"
)

// ProviderHookPath returns the default user hook file relative to the home directory.
func ProviderHookPath(tool string) (string, error) {
	switch tool {
	case claudeTool:
		return ".claude/settings.json", nil
	case codexTool:
		return ".codex/hooks.json", nil
	case cursorTool:
		return ".cursor/hooks.json", nil
	case antigravityTool:
		return ".gemini/config/hooks.json", nil
	case kiroTool:
		return ".kiro/hooks/cairn.json", nil
	default:
		return "", errors.New("unsupported hook provider")
	}
}

// ProviderHook appends a portable startup command without replacing existing hooks.
// A nil input means the file does not exist. An installed hook keeps its original bytes.
func ProviderHook(tool string, current []byte) ([]byte, error) {
	if _, err := ProviderHookPath(tool); err != nil {
		return nil, err
	}
	if current == nil {
		current = []byte("{}")
	}
	if !utf8.Valid(current) || !json.Valid(current) {
		return nil, errors.New("invalid hook JSON")
	}
	decoder := hookDecoder{Decoder: json.NewDecoder(bytes.NewReader(current))}
	decoder.UseNumber()
	value, err := decoder.value()
	config, ok := value.(hookObject)
	if err != nil || !ok {
		return nil, errors.New("invalid hook JSON or duplicate key")
	}

	group, event, handler, err := startupHandler(tool, config)
	if err != nil {
		return nil, err
	}
	entries, array := group[event].([]any)
	if _, exists := group[event]; exists && !array {
		return nil, errors.New("expected a list of startup hooks")
	}
	installed := false
	for _, item := range entries {
		entry, _ := item.(hookObject)
		if !validStartupEntry(tool, entry) {
			return nil, errors.New("invalid or conflicting startup hook")
		}
		if reflect.DeepEqual(entry, handler) {
			installed = true
		} else if tool == kiroTool && entry["name"] == handler["name"] {
			return nil, errors.New("the Kiro hook name is already in use")
		}
	}
	if installed && decoder.commands == 1 {
		return current, nil
	}
	if decoder.commands != 0 {
		return nil, errors.New("existing portable command differs or is registered more than once")
	}
	group[event] = append(entries, handler)
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

type hookObject = map[string]any

func startupHandler(tool string, config hookObject) (hookObject, string, hookObject, error) {
	command := portableCommand + " " + tool
	handler := hookObject{"type": hookCommand, hookCommand: command}
	key, event := "hooks", sessionEvent
	switch tool {
	case kiroTool:
		if len(config) > 0 && config["version"] != "v1" {
			return nil, "", nil, errors.New("unsupported Kiro hook version")
		}
		config["version"] = "v1"
		return config, key, hookObject{"name": agentName, "trigger": event, "action": handler}, nil
	case cursorTool:
		if len(config) > 0 && config["version"] != json.Number("1") {
			return nil, "", nil, errors.New("unsupported Cursor hook version")
		}
		config["version"] = json.Number("1")
		event = cursorEvent
		handler = hookObject{hookCommand: command}
	case antigravityTool:
		key = agentName
	default:
		if disabled, set := config["disableAllHooks"]; set && disabled != false {
			return nil, "", nil, errors.New("hooks disabled in provider settings")
		}
		handler = hookObject{"matcher": "startup", "hooks": []any{handler}}
	}
	group, ok := config[key].(hookObject)
	if _, exists := config[key]; exists && !ok {
		return nil, "", nil, errors.New("expected a hook group")
	}
	if group == nil {
		group = hookObject{}
		config[key] = group
	}
	for name := range group {
		if strings.EqualFold(name, event) && name != event {
			return nil, "", nil, errors.New("wrong case for startup event")
		}
	}
	if enabled, set := group["enabled"]; set && enabled != true {
		return nil, "", nil, errors.New("hook group disabled")
	}
	return group, event, handler, nil
}

func validStartupEntry(tool string, entry hookObject) bool {
	switch tool {
	case kiroTool:
		name, _ := entry["name"].(string)
		trigger, _ := entry["trigger"].(string)
		action, _ := entry["action"].(hookObject)
		return name != "" && trigger != "" && action != nil && validHandler(tool, action)
	case cursorTool, antigravityTool:
		return validHandler(tool, entry)
	default:
		if _, ok := entry["matcher"].(string); !ok && entry["matcher"] != nil {
			return false
		}
		handlers, _ := entry["hooks"].([]any)
		for _, handler := range handlers {
			item, _ := handler.(hookObject)
			if !validHandler(tool, item) {
				return false
			}
		}
		return len(handlers) != 0
	}
}

func validHandler(tool string, item hookObject) bool {
	has := func(key string) bool {
		text, _ := item[key].(string)
		return strings.TrimSpace(text) != ""
	}
	kind, set := item["type"]
	if !set {
		return (tool == cursorTool || tool == antigravityTool) && has(hookCommand)
	}
	switch kind {
	case hookCommand:
		return has(hookCommand)
	case "prompt", "agent":
		return has("prompt")
	case "http":
		return has("url")
	case "mcp_tool":
		return has("server") && has("tool")
	default:
		return false
	}
}

// User settings can contain unrelated commands and large numeric IDs. Decode
// without rounding numbers or letting a repeated key silently discard a setting.
type hookDecoder struct {
	*json.Decoder

	commands int
}

func (d *hookDecoder) value() (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		return d.object()
	case json.Delim('['):
		items := []any{}
		for d.More() {
			item, itemErr := d.value()
			if itemErr != nil {
				return nil, itemErr
			}
			items = append(items, item)
		}
		_, err = d.Token()
		return items, err
	default:
		return token, nil
	}
}

func (d *hookDecoder) object() (hookObject, error) {
	fields := hookObject{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if _, found := fields[name]; found || !ok || err != nil {
			return nil, errors.New("invalid or repeated key")
		}
		if fields[name], err = d.value(); err != nil {
			return nil, err
		}
		cmd, _ := fields[name].(string)
		if name == hookCommand && strings.Contains(strings.Join(strings.Fields(cmd), " "), portableCommand) {
			d.commands++
		}
	}
	_, err := d.Token()
	return fields, err
}

// WriteProviderContext emits the receiving client's native session-start response.
func WriteProviderContext(out io.Writer, tool string, message string) error {
	if _, err := ProviderHookPath(tool); err != nil {
		return err
	}
	if tool == kiroTool {
		_, err := io.WriteString(out, message)
		return err
	}
	if message == "" {
		return writeJSON(out, struct{}{})
	}
	switch tool {
	case antigravityTool:
		return writeJSON(out, google.Startup(message, false))
	case cursorTool:
		return writeJSON(out, map[string]string{"additional_context": message})
	default:
		return writeJSON(out, hookObject{"hookSpecificOutput": hookObject{
			"hookEventName": sessionEvent, "additionalContext": message,
		}})
	}
}
