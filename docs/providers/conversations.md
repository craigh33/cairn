# Moving a conversation between agents

Checked 24 December 2026. Cairn can [save the selected exchange](../guides/thread-import.md), [search discussions in this project](../guides/discussions.md#private-project-discussions) and [prepare a fresh session](../guides/thread-resume.md). It never scans a client’s history in the background.

- **Export** saves a copy. It may include files, tools, internal instructions and private text.
- **Resume or fork** keeps history in the original client. A fork can carry sensitive material even if you omit it from a later prompt.
- **Start fresh** to change agents. Copy just the question and visible final answer you need. Label each message with its author and source agent, remove sensitive details and add your new question. Paste it into a new chat after checking the recipient's settings and permissions. The client may supply its own instructions or memories.

For example, a reviewed excerpt could look like this.

```text
Historical context from Codex
User in Codex — How should we rename a field without breaking readers?
Codex answer — Accept both names first. Remove the old name in a later release.

New question — Which readers should we check first?
```

## Client capabilities

The table describes documented interfaces. Only the [isolated check](#isolated-check) below used installed clients. Assume manual redaction unless an option is listed. Review even sanitised files. An event ID, a message ID and a stable turn ID have different meanings.

| Client | Local copy or read | Roles, identity and time | Continue there or start fresh |
| --- | --- | --- | --- |
| Codex | [`/export`](https://developers.openai.com/codex/cli/slash-commands/) saves Markdown. [App-server](https://developers.openai.com/codex/app-server/) exposes `thread/read` and paged `thread/turns/list`. | In 0.179.0, turn IDs matched on reread. [Turn times](https://raw.githubusercontent.com/openai/codex/main/codex-rs/app-server-protocol/schema/typescript/v2/Turn.ts) can be absent. Select plain `userMessage` text and explicit `agentMessage` final answers only. | Resume or fork a thread. For a new conversation use `thread/start` then `turn/start`. |
| Claude Code | [`/export`](https://code.claude.com/docs/en/commands) saves plain text. The [Agent SDK](https://code.claude.com/docs/en/agent-sdk/typescript) lists sessions and pages `getSessionMessages` by directory and ID. | Message UUIDs, user and assistant labels, optional system messages. Raw content can include tools. No turn ID or message time promised by this return type. | Resume or branch locally. A new [print session](https://code.claude.com/docs/en/cli-reference) can take reviewed text with `-p --no-session-persistence`. |
| Antigravity | [`/copy`](https://antigravity.google/docs/cli/reference/) copies a response. [SDK history](https://antigravity.google/docs/sdk/sessions/) covers SDK conversations. No verified general CLI archive reader. | User, model and system steps have a type, target and index. Step IDs can be empty. No verified stable turn ID or turn time. | Resume or [fork a local session](https://antigravity.google/docs/fork/). Forks may include reasoning and tools. Use `/new` for a fresh prompt. |
| Cursor | [Export chat as Markdown](https://cursor.com/changelog/0-50). [Hooks](https://cursor.com/docs/hooks) describe live events. | Conversation and generation IDs on hooks. No verified historical role, turn ID or timestamp schema for exported text. | [Fork Chat](https://cursor.com/changelog/2-5) to branch. Paste reviewed text into a new chat to start fresh. |
| Kiro | [IDE 1.x exports](https://kiro.dev/docs/ide/chat/chat-export/) include metadata and JSONL with tool calls. Local [CLI](https://kiro.dev/docs/cli/chat/session-management/) `/chat save` uses ZIP in V3 and JSON in 2.x. | IDE metadata includes session times. The CLI identifies sessions by UUID. No verified per-turn role, ID or timestamp contract across exports. | Resume by ID or use `/chat load` for a separate copy. Start fresh with `/chat new`. |
| GitHub Copilot | [CLI](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference) `/share file session PATH` writes local Markdown. Avoid link and Gist uploads. [VS Code JSON](https://code.visualstudio.com/docs/agents/run/sessions/manage-sessions) is separate. | [SDK events](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/streaming-events) have IDs, timestamps, user and assistant messages, and turn IDs on assistant turn events. No equivalent Markdown guarantee. | Fork or [resume](https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/session-persistence) only to continue work. Resume can restart pending activity. Paste into a new session for a fresh prompt. |
| [OpenCode](https://opencode.ai/) (open source) | [`opencode session export ID --sanitize`](https://opencode.ai/docs/cli/commands) exports redacted JSON. The [session API](https://opencode.ai/docs/build/api) lists messages. | User and assistant messages have IDs and time fields. Separate text from reasoning and tool content. Stable turn IDs across exports are unverified. | Import, resume by session ID or fork locally. Use a new `opencode run` without a session ID to start fresh. |

Prefer **Codex as the first source** and **Claude Code as the first recipient**. The check verified both ends without reading a private cache or resuming a destination session. For the reverse direction, first verify Claude's SDK against explicitly selected older sessions. Until then use a reviewed excerpt. Never edit a client’s native history.

## Try it without accounts

From the repository root, build Cairn and run the [private discussion walkthrough](check_threads.py). It uses new homes, a temporary Git checkout and the built CLI. The PostgreSQL option needs local server tools on the path. It creates and stops a private socket-only cluster.

```sh
make build
python3 -B docs/providers/check_threads.py
python3 -B docs/providers/check_threads.py --postgres
```

The walkthrough reviews a migration debate, omits a credential, holds back misleading text, checks the approved copy and appends the next question and reply. It tries a stale approval after revocation, retries a reply, branches an answer and restores an excerpt and a full copy in a second home. It promotes one decision, deletes the discussion and checks that neither a saved memory nor a handoff was lost.

## Isolated check

Linux ARM64, Codex CLI 0.179.0 and Claude Code 2.1.352. A [standalone probe](check_conversations.py) creates two temporary homes and serves fixed replies over loopback. It uses no accounts, hosted inference or user profiles.

1. Start Codex and resume it with a second question. Check that the resumed request retains the first question.
2. Check the installed app-server schema. Read two one-turn pages, then compare both with a two-turn read. Both completed turns had start and completion times. Reading made no model request.
3. Select the first question and final answer. Send them as attributed data with a new question to a fresh Claude print session with tools disabled.
4. Match the exact user message and visible reply. Check the whole request for the omitted question and answer, tool-like commentary and source IDs. Claude still supplies its own system context.

The [fixtures](testdata/conversations/) retain only the fields used by the check, with replacement IDs, times and cursor. They describe this experiment only. The [fixture checks](test_check_conversations.py) reject incomplete pages, ambiguous delivery and edited text, and exclude non-final messages and tool content.

To reproduce, prepare an empty directory `$KIT` containing only the verified Linux ARM64 binaries named `codex` and `claude`, the two Python files above and `testdata/conversations/` from this directory. Use a local image and a read-only mount.

```sh
container run --rm --network none --user 65534:65534 -m 4G \
  --volume "$KIT:/tools:ro" ghcr.io/astral-sh/uv:0.14.0-python3.13-trixie \
  /bin/sh -ec '
    test "$(ls /sys/class/net)" = lo
    cd /tmp
    export HOME=/tmp
    python3 -B -m unittest discover -s /tools -p test_check_conversations.py
    python3 -B /tools/check_conversations.py
  '
```

To check both directions with Cairn, add the [continuation check](check_continuation.py) and a Linux ARM64 build named `cairn` to the same kit. In the same container add `python3 -B /tools/check_continuation.py` after the standalone probe.

The approved exchange reached Claude Code, then Codex received that exchange plus Claude's visible question and reply. Both actual requests excluded the withheld turns, control project, approval codes and private identifiers. Repeating either reply added zero turns. The receiving clients also supplied their own system or environment context.

The endpoint returned fixed answers. This verifies delivery. Hosted model behaviour, macOS clients, existing profiles and cross-version history remain unverified.

### Check the answer separately

On 30 December 2026, both transfers and reply retries passed in the isolated Linux ARM64 setup above. We also gave the exact two synthetic excerpts to separate, tool-free sessions of the on-device Apple model on macOS 27.3. The first answer did not identify which readers to check. The second recalled the two-release compatibility window but did not give a rollout order.

For a real handoff, select the messages that establish the decision, the affected readers and any agreed rollout steps. Mark unresolved questions as open. Ask the recipient to distinguish the agreed plan from its own recommendation. If the excerpt is insufficient, review more evidence before acting. A successful copy alone cannot establish that the next agent understood the plan.
