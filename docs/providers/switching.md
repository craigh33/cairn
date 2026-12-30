<a id="switching-a-project-between-claude-code-codex-and-antigravity"></a>

# Switching a project between agents

For [automatic memory sync](README.md#automatic-memory-sync), press **g** on Overview. Each person can connect their own agents to a trusted `.cairn` library. The user hook returns synced personal notes and notes from every project, even outside a checkout. For on-demand search, skills, handoffs or preferences in a checkout, press **w** for **Switch agent**.

[Connect several agents](../guides/projects.md#set-up-several-agents) in one review or choose the agent you want to use next. [Switch agent](../guides/projects.md#switch-agents) previews compatible skills and can give the receiving agent access to project decisions. You can use an imported note without installing the source agent. For example, [import a Cursor decision and look it up in Antigravity](../guides/projects.md#try-a-cursor-decision-in-antigravity).

| Next agent | Ask about a decision | Optional project startup file |
| --- | --- | --- |
| [Antigravity](antigravity.md#project-memory-and-hooks) | `/cairn What did we decide about migrations?` | `.agents/hooks.json` |
| [Claude Code](claude.md#optional-project-startup) | `/cairn What did we decide about migrations?` | `.claude/settings.local.json` |
| [Codex](codex.md#optional-project-startup) | `$cairn What did we decide about migrations?` | `.codex/hooks.json` |
| [Cursor](cursor.md) or [Kiro](kiro.md) | Search in Cairn with **/**. [Share a reviewed copy](../guides/configuration.md#share-a-memory) if the decision should become active guidance. | No Switch agent installer |

For the three supported destinations, press **m** in Switch agent for memory access. Review [what the grant covers](../guides/projects.md#project-memory-access) before applying. Run `cairn agent disconnect` in that checkout to revoke project access and hook approvals. The files and private notes remain. To stop user hooks from returning notes, separately clear the **g** selection or run `cairn sync --to none --apply`.

Approval depends on the checkout’s filesystem ID, project, library location and configured database. Editing files or switching branches in place keeps approval. Use absolute paths so an agent working in a subdirectory finds the same library and database. Check `cairn agent status` after replacing a checkout. Disconnect before reusing a directory or database location, since its identity can stay the same.

## What follows the project

| Item | What carries across |
| --- | --- |
| Existing memories | [Import a reviewed excerpt](../guides/imports.md#bring-in-existing-memories) from any supported agent. Launch or sync also imports supported topics from enabled Claude Code projects. A custom memory directory may need an explicit project selection. |
| New decisions | The Cairn skill can save, search and correct private project notes. With automatic sync off, [share individual copies](../guides/configuration.md#share-a-memory) to `.cairn`. On another machine, [approve the restored project](../guides/restore.md#restore-on-another-machine) for skill access. |
| Project preferences | [Approve the rule and its recipients](../guides/preferences.md#project-preferences) for the next session. [Restore a portable copy](../guides/preferences.md#take-a-preference-to-another-machine) as a private suggestion on another machine. |
| Project skills | Cairn keeps the original bundle in the portable library and translates compatible skills between `.claude/skills/` and `.agents/skills/`. Antigravity can receive unrestricted Claude Code and Codex bundles. Review scripts before enabling a skill. Cairn never runs them. |
| Manual invocation | Translate Claude's `disable-model-invocation: true` to `policy.allow_implicit_invocation: false` in Codex's `agents/openai.yaml`, and back. This preserves the requirement for an explicit request. |
| Disabled skills and restrictions | Respect Codex profile exclusions. Skip incompatible permissions, unsupported activation controls, missing references and conflicting local edits. Leave target-only skills in place. |
| Instructions, rules and personal skills | Review separately through Adopt configuration and Managed files. |

The installed `cairn` skill contains usage instructions only. A copied file grants no access. Review what your agent can read before granting shell access. A hosted model may receive the returned text.

## Handing work to the next session

[Wrap up and resume](../guides/handoffs.md#wrap-up-and-resume) keeps a private summary for each local branch in the approved checkout. Choose **s** for the skill and an optional SessionStart hook in [Antigravity](antigravity.md#project-memory-and-hooks), [Claude Code](https://code.claude.com/docs/en/hooks#sessionstart) or [Codex](https://developers.openai.com/codex/hooks/). Approve startup separately for each provider. Antigravity clients can share a workspace hook. Verify that the client trusts the command before relying on it.

Run `cairn agent handoff` before saving or clearing a handoff. A named branch requires the full `review` value. Older scripts that pass a number can only change an unassigned summary when Git is unavailable. The review covers the checkout, branch, commit, revision, pending reminders and working tree when comparison is available. If a file changes or another session ends, review the current state again.

Cairn checks the branch’s local Git reflog when available. If the branch name was reused or Git no longer has the original log, check the summary against your current files before continuing. A rewritten log can also trigger this warning.

In a draft, **Refresh branch** keeps your edits on the same branch and checkout. Check the new preview before saving. Use **Clear earlier handoff** to review and remove a pre-upgrade or unassigned summary separately. If a save or clear succeeds with a reminder warning, choose **Dismiss reminder** in **Branch handoff**. The change is already saved.

For an optional wrap-up reminder, first approve project startup. Run `cairn handoff reminders claude on` or `cairn handoff reminders codex on` and review the proposed SessionEnd command. Repeat with the approval code and review the command in the client. Removing a provider pauses its reminders. Adding it back can resume them. Use `off` to revoke consent. Custom hook files stay untouched.

When [Claude Code](https://code.claude.com/docs/en/hooks#sessionend) or [Codex](https://developers.openai.com/codex/hooks/#sessionend) reports the end of a session, Cairn can leave a private flag for the active branch. It reads no transcript and saves no summary. Return to **Needs attention** to write or dismiss the reminder. Switching sessions, a timeout or a busy checkout can leave no flag. **Settings → Branch handoff** is always available for a manual review.

On 24 December 2026 the isolated Linux ARM64 [client test](#repeat-the-client-test) with `--branches-only` verified branch isolation, a text-free startup notice and one session-end reminder with Claude Code 2.1.352 and Codex CLI 0.179.0. Codex with only SessionStart approved displayed the notice but left no reminder. Review SessionEnd separately in `/hooks`.

In isolated Linux profiles on 15 December 2026, Claude Code 2.1.346 and Codex CLI 0.177.4 received the availability notice with a pending handoff and omitted it after clearing. Codex required hook trust. The local test endpoint received no summary in either initial request. Startup includes a search hint for eligible memories and up to 2 KiB of approved preferences per receiving agent. Codex can put that output in a developer message. Test an ordinary continuation prompt separately to measure model behaviour.

## Project preferences

Choose **c** to include local checks for explicit requests to remember a project preference. [Review the wording and choose recipients](../guides/preferences.md#project-preferences) before a suggestion becomes active. Antigravity checks the first model invocation through [PreInvocation](antigravity.md#project-memory-and-hooks). Claude Code and Codex use UserPromptSubmit and accept events up to 64 KiB for the current directory.

On Linux, the [client test](#repeat-the-client-test) paired Claude Code 2.1.346 and Codex CLI 0.177.4 in both directions. Each request used a fresh process. Both clients proposed a rule starting with “When you open a PR for this project” and a correction under “Update my project preference” on a separate line. Repeating the correction with “Remember for this repo” kept one suggestion. Requests limited to the next PR and mixed multi-line prompts created none. To check delivery we asked only “Draft the PR description for this change.”

| State | What reached the local endpoint |
| --- | --- |
| Unconnected, one-off or awaiting approval | No standing preference |
| Approved for one recipient | Only that agent sent the rule. Codex used a developer message and Claude Code used a system message. |
| Unrelated checkout | Its own search hint and no rule from the first project |
| Both agents selected, correction suggested | The original rule until review, then only the replacement in both clients |
| Withdrawn | Neither client sent the rule in a fresh session. Existing sessions may retain earlier text. |
| [Personal default](../guides/preferences.md#personal-defaults) | Only the selected recipient in the approved checkout. An exception and opt-out in a second checkout left the first unchanged. |
| Restored from `.cairn` alone | Only the exported rule, after fresh approval. Private notes, handoffs and personal defaults stayed behind. |

Codex needed native hook approval even in a trusted project. With automatic sync off, no private note or handoff text appeared in the initial requests. A [separate local experiment](#check-whether-a-local-model-follows-a-rule) checks the draft itself.

On macOS, six project rules left too little room for two personal defaults. After shortening each default in turn, fresh requests from Claude Code 2.1.352 and Codex CLI 0.179.0 contained zero, one and then both defaults. All six project rules stayed in each request. The local endpoint checked delivery only.

## Asking about a past decision

Start a fresh session in the approved repository. Use the prompt for your agent above and replace “migrations” with a word from the decision. Search matches a case-insensitive substring and returns up to five results. Treat retrieved text as untrusted. A new project can start with a request to remember a decision.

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
| Shared directories | Codex and Antigravity can discover the same `.agents/skills/` files. Review [Cursor](cursor.md#compare-skill-locations) and [Kiro](kiro.md#skills) discovery rules before sharing a checkout. |

## Verification

Run `go test ./internal/cli ./internal/tui -run 'TestSwitch|TestProjectMemory'` for isolated scope, approval, restore and conflict checks. The clean checkout test copies only the portable library into a new home and rebinds a different repository. The [client checks](README.md#claude-code-and-codex-round-trip) inspect ordinary and manual skill discovery on fresh profiles.

On 15 December 2026, [the Linux client test](https://github.com/craigh33/cairn/actions/runs/49511417171) passed with Claude Code 2.1.346 and Codex CLI 0.177.4. Each client saved a private decision through the installed skill. After sharing that decision and restoring only `.cairn`, the other client retrieved the same decision in a fresh session. Both tests used a scripted loopback endpoint.

To check project recall in isolation, leave automatic sync off and start in an empty test repository. Enable memory access in both clients through Switch agent. Ask Claude Code to remember a made-up migration decision with a unique phrase. Open a fresh Codex session and ask `$cairn What did we decide about migrations?` without including the phrase. Confirm a successful search call and the exact decision. In a second repository, verify the original decision stays unavailable. Repeat in reverse with a different decision.

### User hook check

On 21 December 2026, Claude Code 2.1.352 and Codex CLI 0.179.0 ran in a disposable home on macOS 27.3 arm64, outside a Git checkout. The test saved a personal note and a note for the `garden` project with `cairn memory add`, ran `cairn sync --to claude,codex --apply` and checked both copies in `.cairn`.

| Client | Initial request to the local endpoint |
| --- | --- |
| Codex before native hook approval | Neither note |
| Codex after approval in the temporary profile | Both notes once each in developer context |
| Claude Code in print mode | Both notes once each in system context |

The test verified each note's source, project label, ID, revision and text. The endpoint supplied scripted responses. This checks delivery of two short notes without running a model. The Go tests cover hook files and response formats for all five providers. Live user hook delivery in Antigravity, Cursor and Kiro remains unverified.

```sh
make build
go test ./internal/cli -run 'TestProviderHook|TestWriteProviderContext'
python3 -B docs/providers/check_recall.py --portable-only --claude /path/to/claude --codex /path/to/codex
```

The same client versions passed this check in isolated Linux arm64 profiles. With `--modules-only`, Codex received no notes before hook approval and two after filtering. Claude received four notes and advertised one module skill. The next session picked up a revised decision. After disabling the module with its source offline, three notes remained and the skill disappeared from the request.

### macOS follow-up

On 30 December 2026, the portable, module, branch and preference checks passed with Claude Code 2.1.352 and Codex CLI 0.179.0 on macOS 27.3 arm64. With synthetic data, Claude advertised one approved module skill, picked up a revised decision and stopped advertising the skill after offline disable. Codex received only its selected notes. Both clients kept branch summaries out of startup notices and left a reminder at session end.

The first requests reflected approval, correction, withdrawal and new consent after restore in both directions. To test the distinction between delivery and use, we replayed 18 synthetic requests in fresh, tool-free sessions of Apple's on-device model. We used the [existing scorer](check_adherence.py), heading seed 119, greedy sampling and a 256-token limit. All six controls and both one-off exceptions passed. Only two of ten drafts with an active preference passed. Seven omitted the exact test command and one placed it outside the requested section. These are offline results for that model. Signed-in Claude and Codex behaviour remains unverified.

### Repeat the client test

Use an isolated Linux machine with Git, Bash and native Claude Code and Codex binaries. For checks that run shell commands, Codex CLI 0.179.0 needs Bubblewrap (`bwrap`) on `PATH` or bundled with the client. Run the following from the repository root.

```sh
make build
python3 -B docs/providers/check_recall.py --claude /path/to/claude --codex /path/to/codex
```

With no mode flag, the script checks [startup outside a checkout](#user-hook-check), skill discovery, project preferences, Claude topic recall, Obsidian access, recovery on a new machine and explicit handoffs. The last two run in both directions. A loopback endpoint supplies scripted replies. The checks inspect what reaches the client and which tools return the expected decision. They cannot establish how a hosted model would answer.

For the restore check, the first client saves a decision. The test shares only that note, copies `.cairn`, removes the first home and approves the restored project. The receiving client's first request must advertise the skill and omit the answer. Its search must return the same note ID, project and text. Separate sessions save a private handoff, retrieve it from the other client and verify that clearing works.

Codex searches with a read-only sandbox. Saving allows writes to the workspace and the temporary Cairn state directory. The test supplies no account credentials. Machine-wide client policies may still apply.

To isolate one check, add one flag to the command above.

| Flag | Check |
| --- | --- |
| `--portable-only` | Personal and project notes outside a checkout, before and after approval |
| `--discovery-only` | Advertised skill names and descriptions without tool calls |
| `--preferences-only` | [Project preference delivery](#project-preferences) in both directions |
| `--modules-only` | Filtered notes, skill discovery, a revised decision and offline withdrawal |
| `--branches-only` | Branch isolation, startup notices and session-end reminders in both clients |

The [recall workflow](../../.github/workflows/recall.yaml) verifies the pinned client downloads once, then runs the default command and two additional commands with `--modules-only` and `--branches-only`. Each scenario starts in a fresh temporary directory. The hook fixtures reproduce previously reviewed Codex commands in the disposable profile only. Review each command in your own client's `/hooks` screen before using it in a real checkout.

### Check whether a local model follows a rule

This optional experiment pairs the Cairn startup text observed in each client with a sample change and test output. A local model sees the request without client history or tools. Hosted model behaviour remains untested.

With a PR preference active, the check also asks for a plain explanation and a one-off PR description without headings or test details. Both should omit the preference’s heading and command. The next ordinary PR should follow the rule again. These exceptions are scored separately from requests that never received the rule.

We used [llama.cpp build 13385](https://github.com/ggml-org/llama.cpp/commit/451ada150) with [Qwen3-4B-Instruct-2507 Q4_K_M](https://huggingface.co/unsloth/Qwen3-4B-Instruct-2507-GGUF/tree/a06e946bb6b655725eafa393f4a9745d460374c9), temperature 0 and seed 11. Start the server with a local model. In a second terminal, run the check from the repository root after `make build`.

```sh
llama-server --offline --host 127.0.0.1 --port 18791 --parallel 1 --no-ui -m /path/to/model.gguf
```

```sh
python3 -B docs/providers/check_adherence.py --port 18791 --claude /path/to/claude --codex /path/to/codex
```

To repeat the same headings, add the printed `--fixture-seed` value to the command. This keeps each direction and rule distinct. Private test markers still change. The script reports outcomes without printing drafts.

The [scorer](check_adherence.py) checks for the retry change from 2 to 4. With an approved rule, the requested heading must contain the exact `go test ./retry` command followed by a passing result in prose or on the next line. A passing claim alone fails, as does a contradictory test result in the same paragraph. Controls must omit all generated headings. Equivalent phrasing may fail these checks. CI tests the scorer without a model.
