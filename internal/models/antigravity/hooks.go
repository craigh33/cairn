package antigravity

// Event contains only fields used to identify a top-level workspace event.
// Deliberately omit transcript, artifact and model details.
type Event struct {
	Name         string   `json:"hookEventName"`
	CWD          string   `json:"cwd"`
	Workspaces   []string `json:"workspacePaths"`
	Conversation string   `json:"conversationId"`
	Root         string   `json:"rootConversationId"`
	Invocation   *int     `json:"invocationNum"`
	Prompt       string   `json:"lastUserInput"`
}

// Response inserts a user-level reminder once at session start.
type Response struct {
	Steps []Step `json:"injectSteps,omitempty"`
}

// Step is an Antigravity user message.
type Step struct {
	Message string `json:"userMessage"`
}
