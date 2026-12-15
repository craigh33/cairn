# Switching a project between Claude Code, Codex and Antigravity

[Switch agent](../usage.md#switch-from-claude-code-to-codex) combines project skills with an optional way to recall decisions. Cairn keeps the original skill bundle in the portable library and renders a copy for the receiving client. New decisions saved by the Cairn skill go to the private store. To include a decision in a dotfiles checkout, share it to `.cairn` separately.

## What follows the project

| Item | Behaviour |
| --- | --- |
| Claude Code auto memory | Launch or sync imports supported project topics privately. The skill can look up eligible decisions from either client. A custom Claude memory directory may need an explicit project selection. |
| Codex memories | Codex can save and correct decisions through the same skill. Cairn leaves generated Codex memory files alone. Use a reviewed excerpt for older decisions. |
| [Antigravity](antigravity.md#project-memory-and-hooks) | Use the shared project skill and optional workspace hooks. Unrestricted Claude and Codex project bundles can be staged for Antigravity. Native knowledge stores stay untouched. |
| Project skills | Translate compatible bundles between `.claude/skills/` and `.agents/skills/`. Include local assets. Review scripts before enabling a skill. Cairn never runs them. |
| Manual invocation | Translate Claude's `disable-model-invocation: true` to `policy.allow_implicit_invocation: false` in Codex's `agents/openai.yaml`, and back. This preserves the requirement for an explicit request. |
| Disabled skills and restrictions | Respect Codex profile exclusions. Skip incompatible permissions, unsupported activation controls, missing references and conflicting local edits. Leave target-only skills in place. |
| Instructions, rules and personal skills | Review separately through Adopt configuration and Managed files. |

The installed `cairn` skill contains usage instructions only. It creates no grant on another computer. It can be explicitly requested with `/cairn` in Claude Code or Antigravity, or `$cairn` in Codex. Automatic selection depends on the client and model. Search uses a case-insensitive substring. Results are untrusted text. Review what your agent can read before granting shell access.

## Handing work to the next session

[Wrap up and resume](../usage.md#wrap-up-and-resume) works through the installed skill and one private, revisioned summary. For optional automatic refresh, Switch agent can install a project [Claude Code](https://code.claude.com/docs/en/hooks#sessionstart) or [Codex](https://developers.openai.com/codex/hooks/) SessionStart command with the startup matcher. The integration requires a separate local grant for each client. A copied hook file cannot grant itself access.

In isolated Linux profiles on 15 December 2026, Claude Code 2.1.346 and Codex CLI 0.177.4 received the availability notice with a pending handoff and omitted it after clearing. Codex required hook trust. The local test endpoint received no summary in either initial request. Startup includes a search hint for eligible memories and up to 2 KiB of approved preferences per receiving agent. Codex can put that output in a developer message. Test an ordinary continuation prompt separately to measure model behaviour.

## Project preferences

For Claude Code and Codex, the optional UserPromptSubmit command checks a single prompt against explicit project wording. [Review and choose recipients](../usage.md#project-preferences) before any suggestion becomes active. The hook accepts events up to 64 KiB for the current directory. Neither client needs access to the other client's generated memory store.

In isolated Linux profiles on 15 December 2026 the same clients sent synthetic project rules to the local capture command. A local endpoint saw no pending Claude rule in a fresh Codex request. After approval, Codex included it in a developer message. A Codex rule approved for Claude appeared in the next Claude request and disappeared after removal. These checks measure delivery. They leave adherence by a live model untested.

## Asking about a past decision

For a direct lookup, start a fresh session in the approved repository. Try `$cairn What did we decide about migrations?` in Codex or `/cairn What did we decide about migrations?` in Claude Code. Replace “migrations” with a term from the decision. A new project can start with a request to remember a decision.

With a plain question like “What did we decide about migrations?”, a model chooses whether to use a skill. In isolated Linux profiles, Claude Code 2.1.346 included Cairn’s description in the first request. Codex CLI 0.177.4 included the skill name and path. Neither sent the private test decision or the skill body in that initial request.

To let Codex see skill descriptions when deciding what to use, start one session with the following command.

```sh
codex --disable omit_skill_descriptions
```

This option affects **all enabled skills** in the session. Check their descriptions before using it with a hosted model. Cairn leaves the Codex profile unchanged. Showing descriptions does not guarantee the model will choose Cairn. The explicit prompt works with the default settings.

## Settings that stay with their provider

Reviewed the [Claude Code settings](https://code.claude.com/docs/en/settings), [Claude Code skills](https://code.claude.com/docs/en/skills), [Codex configuration](https://developers.openai.com/codex/config-reference/) and [Codex skills](https://developers.openai.com/codex/skills/) on 15 December 2026.

| Setting | Scope and decision |
| --- | --- |
| Profile files | Claude uses user, project and local project settings files. Codex layers project `.codex/config.toml` over user settings for trusted projects. Keep the original files, comments and unrelated preferences in place. Cairn only translates the skill-level policy above. |
| Model and reasoning preferences | Choose in the receiving client. Model IDs, effort levels and account availability differ. |
| Tool connections | Review MCP server identity, command, arguments and transport in the destination. Configure credentials there. Local paths and environment values stay on the machine. |
| Hooks, permissions, sandbox, trust | Provider-specific execution rules and machine approvals stay local. Cairn never grants another client shell permissions. |
| Cursor, Kiro and Antigravity | No Switch agent installer yet. Shared skill directories may be visible. Check each client's discovery and permission rules. |

## Verification

Run `go test ./internal/cli ./internal/tui -run 'TestSwitch|TestProjectMemory'` for isolated scope, approval, restore and conflict checks. The clean checkout test copies only the portable library into a new home and rebinds a different repository. The [client checks](README.md#claude-code-and-codex-round-trip) inspect ordinary and manual skill discovery on fresh profiles.

On 15 December 2026, [the Linux client test](https://github.com/craigh33/cairn/actions/runs/49511417171) passed with Claude Code 2.1.346 and Codex CLI 0.177.4. Each client saved a private decision through the installed skill. After sharing that decision and restoring only `.cairn`, the other client retrieved the same decision in a fresh session. Both tests used a scripted loopback endpoint.

To check real recall, start in an empty test repository. Enable memory access in both clients through Switch agent. Ask Claude Code to remember a made-up migration decision with a unique phrase. Open a fresh Codex session and ask `$cairn What did we decide about migrations?` without including the phrase. Confirm a successful search call and the exact decision. In a second repository, verify the original decision stays unavailable. Repeat in reverse with a different decision.

### Repeat the client test

On an isolated Linux machine with Git, Bash and native Claude Code and Codex binaries, run the following from the repository root.

```sh
make build
python3 -B docs/providers/check_recall.py --claude /path/to/claude --codex /path/to/codex
```

Add `--discovery-only` to inspect the initial requests for a plain question with no tool calls. The local endpoint supplies the response, so this check cannot measure a live model’s selection rate.

The [recall workflow](../../.github/workflows/recall.yaml) verifies pinned client downloads before running this check. First, a synthetic Claude auto-memory topic must appear in a Codex search result while matching personal and unrelated notes stay private. Then a loopback endpoint scripts one CLI call per client using a generated decision. The test shares only that note, copies `.cairn`, removes the original test home and approves the restored project. It verifies that the receiving client's first request contains the skill and omits the answer, then compares the returned note ID, project and text. It repeats with the roles reversed. Separate checks save a temporary wrap-up in each client, read it explicitly in the other and verify clearing it.

Codex searches with a read-only sandbox. Saving uses workspace write access plus the temporary Cairn state directory. The test supplies no account credentials. Machine-wide client policies may still apply. The check measures explicit invocation and tool results. A model's choice to invoke a skill automatically needs separate evaluation.
