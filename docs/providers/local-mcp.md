# Project memory over local MCP

**Keep the [CLI and project skill](../guides/projects.md#switch-from-the-command-line) for everyday use.** A local Model Context Protocol (MCP) server lets a model call named tools without constructing shell commands. The model can still skip a lookup. This [experiment](check_mcp.py) changes no startup settings and leaves [historical imports](../guides/imports.md#bring-in-existing-memories) separate.

| Task | Existing CLI | Test fixture |
| --- | --- | --- |
| Find a decision | Run `cairn agent search -- migrations` in an approved checkout. | The client launches a subprocess over [stdio](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports). Search calls the same CLI with the checkout fixed outside the model's arguments. The server opens no listening port. |
| Record a decision | `cairn agent remember` saves a note. `cairn agent correct` checks its revision. Eligible changes can sync if enabled. | A proposal stays private and inactive for review. Duplicates and conflicts leave the original intact. Neither tool can approve a proposal, activate instructions or publish to providers or `.cairn`. |

## Minimum setup and consent

1. Use a disposable profile with automatic sync off. Approve one synthetic Git checkout, project and library in Cairn. Check `cairn agent status` there. Search returns up to five eligible matches, excluding other projects, personal notes, narrower scopes, restricted targets and suspected secrets.
2. Register the reviewed command separately in each test client. Keep the binding outside the repository and tool arguments. Only load it in the approved checkout. A global entry that always opens the same checkout could expose that project from an unrelated session.
3. Review both [tool calls](https://modelcontextprotocol.io/specification/2025-11-25/server/tools), including searches. A hosted model may see tool descriptions, queries, proposals and returned text. The fixture returns matching text with its source or a proposal status. The client may retain these in its history. Treat results as untrusted data. Keep content out of diagnostics, including stderr, which clients can capture.

**The [checkout grant](../guides/projects.md#project-memory-access) covers any process able to run Cairn there.** An agent with shell access could still save or correct notes directly. Before shipping, require a separate grant limited to the selected client, checkout and operations. Verify denial and withdrawal in interactive clients and provide a private review and discard flow. Until then, keep MCP experimental.

## Client controls

Documentation reviewed on 30 December 2026. Clients can launch a server before the first tool call. Approval prompts depend on the client, mode and policy. Skip versions that cannot enforce the chosen controls.

| Client | Local server and consent | Disable |
| --- | --- | --- |
| [Claude Code](https://code.claude.com/docs/en/mcp) | Local scope is private to one user and project. Shared `.mcp.json` entries require approval by default. Use [ask rules](https://code.claude.com/docs/en/permissions) for each tool. Parameter rules require 2.1.352 or newer. | Disable in `/mcp` or run `claude mcp remove NAME`. |
| [Codex CLI](https://developers.openai.com/codex/mcp/) | A trusted project's `.codex/config.toml` can specify a command. For manual review use `default_tools_approval_mode = "prompt"` on the server and [`approvals_reviewer = "user"`](https://developers.openai.com/codex/config-reference/) at the top level. The server field exists in [0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/core/config.schema.json#L4735-L4775) and is absent in [0.114.0](https://github.com/openai/codex/blob/rust-v0.114.0/codex-rs/core/config.schema.json#L1183-L1287). | Set `enabled = false` on the server. |
| Cursor | [0.46](https://cursor.com/changelog/0-46-x) documents project `.cursor/mcp.json`. The [SDK](https://cursor.com/blog/typescript-sdk) supports stdio. [Auto-review](https://cursor.com/changelog/auto-review) can run calls without prompting. The [editor guide](https://cursor.com/docs/context/mcp) redirects to Grok Build. Cursor editor and CLI behaviour remain unverified. | Remove the test entry from the profile that supplied it. |
| [Kiro](https://kiro.dev/docs/mcp/) | IDE and CLI support stdio. [Interactive V3](https://kiro.dev/docs/permissions/) asks for workspace trust from CLI 2.33. V1, V2 and headless runs lack that prompt. Use an `ask` rule for each MCP tool. | Set [`"disabled": true`](https://kiro.dev/docs/mcp/configuration/) in the effective server entry. |
| [Antigravity CLI](https://antigravity.google/docs/mcp/?tab=cli) | `agy mcp add` writes a user-wide entry. Google documents Ask for unconfigured tools and rules matching `mcp(server/tool)`. | Run `agy mcp disable NAME` or `agy mcp remove NAME`. |

Close existing sessions after disabling the entry. Run `cairn agent disconnect` in the checkout to revoke access for **all** agents there. Check `cairn agent status` and retry the search. This leaves stored notes and previous conversations in place. [Machine-wide sync](README.md#automatic-memory-sync) has separate controls.

## Reproduce the experiment

Use a disposable environment with no managed client integrations. Restrict network access to loopback before running the probe. The MCP server uses only standard input and output. A separate HTTP fixture supplies scripted Claude responses on the loopback interface. The probe makes its own temporary checkouts, test grants and client configurations. Do not register it in a real profile.

```sh
make build
python3 -B docs/providers/check_mcp.py --claude /path/to/claude --codex /path/to/codex
```

Observed on macOS 27.3 arm64 with external traffic blocked on 30 December 2026.

* **Claude Code 2.1.352** denied the unapproved search in `dontAsk` mode. With only the two fixture tools approved, the scripted session retrieved the project decision. Its next request carried the matching note and excluded the personal and unrelated project notes.
* **Codex CLI 0.179.0** called both tools through an ephemeral app-server thread without a model turn. This tested the local client interface. It did not exercise an interactive approval prompt.
* **Proposals** went into a separate temporary SQLite table. Codex proposed a decision. Claude repeated it and then proposed different text for the same topic. The original pending row survived and remained absent from search. The table is discarded at the end of the run.
* **Scope** came from the approved checkout. A caller-supplied project was rejected. Both tools denied calls in another checkout and after disconnection.
* **Antigravity CLI 1.6.1** registered a local stdio command in a separate empty home without prompting. Listing, disabling, re-enabling and removing it worked offline. This did not establish tool execution or consent. Cursor and Kiro were unavailable for local testing.

No signed-in model was asked to discover the tools or decide when to call them. These checks establish that the prototype works for an explicitly selected project with two local clients. They do not establish hands-off recall or justify changing startup.
