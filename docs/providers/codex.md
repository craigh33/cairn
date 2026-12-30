# Codex

[Switch a project](../guides/projects.md#switch-from-claude-code-to-codex) between Claude Code and Codex with compatible skills and optional access to Cairn memories. See [what carries across](switching.md).

[Sharing a memory](../guides/configuration.md#share-a-memory) creates a reviewed copy as authored guidance. The original stays inactive. Cairn leaves generated memory stores untouched.

**Research status (12 December 2026).** The local binary reported `codex-cli 0.172.0-alpha.2` via `codex --version`. The rules below come from OpenAI's rolling documentation. See the isolated client checks below for the tested subset.

## Automatic memory sync

Choose `codex` under [**g** on Overview](README.md#automatic-memory-sync). Cairn adds `cairn agent portable codex` to `SessionStart` in `~/.codex/hooks.json`. Setup requires the default `CODEX_HOME`.

[Review and trust the exact hook](https://developers.openai.com/codex/hooks/#review-and-trust-hooks) in `/hooks` on the CLI or **Settings → Hooks** on desktop. Project trust alone is insufficient. Start a fresh session after approval. In the [isolated CLI test](switching.md#user-hook-check), the first request included both personal and project notes in developer context only after approval.

[Codex](https://developers.openai.com/codex/hooks/#large-hook-output) normally shows about 2,500 tokens per hook output. For longer responses it can save the text to a temporary file and send a preview and path to the model.

## Optional project startup

Use [Switch agent](../guides/handoffs.md#wrap-up-and-resume) to preview the local grant and the `.codex/hooks.json` SessionStart hook. For [project preferences](../guides/preferences.md#project-preferences), **c** also installs a UserPromptSubmit hook. Review each command in `/hooks`. The [client checks](switching.md#handing-work-to-the-next-session) describe what the agent receives and how to retrieve a handoff.

## Proposed support

| Content | Read into Cairn | Write from Cairn |
| --- | --- | --- |
| Personal and project instructions | Read the effective chain for a selected working directory. Report hidden candidates separately. | Preview Markdown at the same scope. Skip shadowed, ambiguous or lossy destinations. |
| Agent Skills | Read selected user and project bundles with their invocation policy and dependencies. | Restore the whole bundle only after checking activation, collisions and other readers. |
| Generated local memory | Report known store locations without crawling them. Accept a separately supplied, reviewed Markdown excerpt. | Save it as an inactive private memory or a portable note. Never write to a generated store or automatically promote it to an instruction. |
| Managed skills, sessions and settings | Consult effective discovery settings where needed. Exclude account data and chat evidence from the portable set. | Exclude them from transfers. The user hook has a separate review. |

## Instructions

The [AGENTS.md guide](https://developers.openai.com/codex/guides/agents-md/) and [configuration reference](https://developers.openai.com/codex/config-reference/) describe the following order.

1. Resolve `$CODEX_HOME` (default `~/.codex`). Use the first non-empty personal file in the order `AGENTS.override.md`, then `AGENTS.md`.
2. Identify the project root using the effective `project_root_markers` (normally the Git root). If none is found, inspect only the working directory for project instructions.
3. Walk from the root to the working directory. At each level consider `AGENTS.override.md`, `AGENTS.md`, then the filenames in `project_doc_fallback_filenames` in order. Include at most one file per directory. Codex documents that it skips empty files. Check the empty-override edge case on the target version.
4. Preserve the order and directory boundaries. Later, nearer guidance takes precedence when instructions conflict. The documented default combined project budget is 32 KiB, configurable via `project_doc_max_bytes`.

Keep the original file and relative directory for each entry. Combining a nested instruction into the root would change behaviour in sibling directories. Writing a new `AGENTS.md` can hide a fallback. An existing override can hide the new file. Preview both effects, flag other agents reading the same file and report budget overflow before writing. A conditional rule for Go files cannot safely become unconditional Markdown.

## Skills

Codex CLI 0.177.4 lists Cairn by name and path on a plain question. To include skill descriptions for one session, see [asking about a past decision](switching.md#asking-about-a-past-decision). Use `$cairn` for explicit recall with default settings.

The [skills guide](https://developers.openai.com/codex/skills/) places personal bundles under `$HOME/.agents/skills/`, independently of `CODEX_HOME`. It also describes `.agents/skills/` in each directory from the working directory up to the repository root. Exclude managed locations such as `/etc/codex/skills/` and bundled system skills from install targets.

* Codex follows linked skill directories. For Cairn, reject links outside approved roots and cycles. Track each physical bundle once while retaining all discovery paths and readers. Distinct bundles with the same name can coexist in Codex. Report a collision before replacing either.
* Keep `SKILL.md`, referenced files and optional `agents/openai.yaml` together. Preserve unknown fields and tool dependencies. A policy of `allow_implicit_invocation: false` still permits explicit invocation. A service that cannot honour this restriction should skip activation and explain why.
* Check the effective `[[skills.config]]` entries in Codex configuration. Entries match a name or an absolute `SKILL.md` path. The last matching entry wins. A disabled skill is different from one requiring explicit invocation. Avoid exporting local paths or enabling a disabled bundle on restore.

## Learned memory

OpenAI's [local memories guide](https://developers.openai.com/codex/memories/) describes `$CODEX_HOME/memories/` and `$CODEX_HOME/memories_v2/` as generated state. An existing store, version selection and dual writing can affect which directories are present. Both may contain supporting evidence from chats. Their existence alone cannot identify a portable or authoritative memory record.

To keep an older decision, [import a reviewed excerpt](#cairn-reader). Leave out other projects, raw evidence, home paths and private repository URLs. Choose the project explicitly. Review a portable copy or active guidance separately before sharing.

### Can Cairn read the Codex summary directly?

**Keep the reviewed Markdown path.** Starting an empty thread in an existing Codex profile can run configured tools before you see any summary. The summary can also mix unrelated projects. Cairn leaves this experimental route out of startup, sync and interactive import.

On 16 December 2026 we checked two Linux x86-64 builds with disposable profiles, a dummy local model provider and memory generation disabled. The [experimental protocol](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/app-server/README.md#thread-memory-summary-experimental) needs a loaded thread. The probe sends `initialize` over stdio with `experimentalApi`, sends `initialized`, then requests `thread/start` with `ephemeral` enabled, the read-only sandbox and an empty working directory. It never resumes a thread or starts a model turn.

| Check | Result |
| --- | --- |
| [0.114.0](https://github.com/openai/codex/releases/tag/rust-v0.114.0) and [0.177.4](https://github.com/openai/codex/releases/tag/rust-v0.177.4) | Only 0.177.4 advertised `thread/memory/read` in its generated experimental schema. Both launched a configured MCP command during thread startup. Disabling that server kept its marker absent on 0.177.4. |
| Read with the new thread ID on 0.177.4 | Both v1 and v2 returned the selected version’s two project markers in one string. A test-only thread override selected v2 over a v1 profile. No JSONL session files appeared. |
| Memory use or the feature disabled, or the selected summary missing, blank or unreadable | Returned `null` with the other version populated. Treat this as unavailable. Preserve the user's settings and never try a different version to obtain content. |
| Stalled request | The fixture client timed out against a silent test double. A timeout or unsupported method should leave the user on the reviewed excerpt path. |
| Simulated review | Selecting and redacting one decision, then importing it privately under an explicit project, created one inactive note. Repeating the import saved nothing. A later conflict preserved the private edit for review. |

Any future integration needs a way to avoid starting user tools, followed by a private preview, redaction and explicit scope selection. A thread’s working directory cannot establish ownership of the returned text. Never log summary text, thread IDs or local paths. These checks cover synthetic Linux profiles only. They do not establish behaviour on macOS or in a managed account.

To reproduce, use a disposable Linux x86-64 environment with no personal or managed client integrations. The [probe](check_codex_summary.py) verifies the unpacked musl binaries against pinned hashes and creates temporary homes. Its startup test deliberately configures `/usr/bin/touch` to make a marker inside the temporary home. A temporary home alone cannot isolate machine-wide configuration. Omit `--older` to check only 0.177.4.

```sh
make build
python3 -B docs/providers/check_codex_summary.py --codex /path/to/codex-0.177.4 --older /path/to/codex-0.114.0
```

## Claude Code memory import

To use an existing [Claude Code auto-memory topic](https://code.claude.com/docs/en/memory#auto-memory) in Codex, [enable project memory access](../guides/projects.md#switch-from-claude-code-to-codex) and ask `$cairn` about the decision. This searches Cairn’s private project notes, including reviewed copies restored from `.cairn`. Sharing a note as guidance makes its text an active instruction.

**Keep the native one-time migration out of Cairn sync.** The [Codex migration reader](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/external-agent-migration/src/memory.rs) uses Claude session evidence to find the workspace. The [importer](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/external-agent-migration/src/memory_import.rs) accepts a project key and reads the live Markdown files again. It cannot limit the transfer to the files and versions approved in Cairn. A portable checkout alone lacks the required session evidence.

On 16 December 2026 the [migration probe](check_codex_memory.py) reproduced that boundary on Codex CLI 0.177.4 for Linux x86-64.

1. **Selection.** The app server ran in project B. Selecting A imported only A’s resources and recorded A’s working directory. The project without session evidence stayed absent.
2. **Changes after detection.** After detecting a changed project, the probe edited the same topic again and added an unlinked Markdown sibling. Submitting the earlier selection copied the later edit and the sibling. The probe compared the stored bytes and scope in every imported resource directory.
3. **Deletion.** Removing one source file and later all source Markdown made A eligible again each time. Detection left the previous copy intact. Explicitly reimporting A removed the corresponding resources. Removal from an existing summary remains unverified.

The local copy can queue [background consolidation](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/memories/README.md#phase-2-global-consolidation). A hosted model may receive imported content, and [memory generation can use quota](https://developers.openai.com/codex/memories/). The probe verified job completion and the local copies. The probe did not request a model turn or measure quota use.

### Check the migration default

On 30 December 2026, Codex CLI 0.179.0 on macOS 27.3 arm64 listed `external_agent_memory_import` as stable and enabled. In a run restricted to loopback networking, default detection offered both projects with Claude sessions. Disabling the flag for one child process removed the offer. Enabling it reproduced the selection, later edits and deletions above. Detection alone did not import a note. A successful import still does not establish recall.

Use a disposable environment without system-wide client integrations. Restrict networking to loopback before starting either CLI. The script does not enforce that network policy. Claude Code 2.1.352 creates its own workspace evidence in two temporary projects using a loopback response with tools disabled. The probe never reads the transcripts. A third project has topics but no session. The Codex app server runs in the excluded project and receives no model turn. The probe checks each setting in a new process and removes the temporary profiles on exit.

```sh
python3 -B docs/providers/check_codex_memory.py --codex /path/to/codex --claude /path/to/claude --expect-default enabled
```

On 14 December 2026, the Linux CLI builds 0.172.0-alpha.2 and [0.177.4](https://github.com/openai/codex/releases/tag/rust-v0.177.4) listed this flag as under development and disabled. Use `--expect-default disabled` to check that expectation. The earlier Linux results below used synthetic metadata.

| Probe | Observed on both Linux builds |
| --- | --- |
| Default settings | No memory migration offered |
| Two synthetic projects with sessions and one without | Only the two with session evidence appeared |
| Send only the first project in a `MEMORY` migration | Codex reported success and stored the selected topic with its working directory. No instruction or session files appeared in the target profile. |
| Detect again, then change the original topic | The unchanged project disappeared and returned after the edit |

This verifies input to Codex’s [memory pipeline](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/memories/README.md). Later consolidation, model recall, isolation between sessions and a round trip back to the original project remain unverified.

## Reproducible checks

The [synthetic fixture](testdata/codex/) uses `.example` suffixes to keep these files inert. To prepare an isolated sample from the Cairn repository root on a POSIX system, run the following in a disposable shell. This only copies the fixture and creates an empty Git repository.

```sh
sample=$(mktemp -d)
cp -R docs/providers/testdata/codex/. "$sample/"
find "$sample" -type f -name '*.example' -exec sh -c '
  for file do mv "$file" "${file%.example}"; done
' sh {} +
export HOME="$sample/home"
export CODEX_HOME="$sample/profile"
git init -q "$sample/project"
cd "$sample/project/services/orders"
```

| Check | Expected result to verify |
| --- | --- |
| Resolve from `services/orders` | Read personal `AGENTS.md`, project `AGENTS.md`, `services/TEAM.md` via the configured fallback and the orders override, in that order. The ordinary orders file is shadowed. |
| Resolve from the project root instead | Only personal and root instructions apply. No service or orders text reaches the root. |
| Inspect the personal skill | Discover `release-review` under the temporary home, retain its checklist and preserve explicit-only invocation. A second render produces no changes. |
| Inspect generated memory | Both simulated stores stay private. Neither synthetic marker appears in logs, plans, notes or the local index. Only the separate reviewed note is eligible for selection. |

Before marking the provider verified, compare these expectations with a fresh session on a recorded client version and the same effective configuration. Check custom root markers, empty overrides, a multi-byte character crossing the byte limit, disabled skills and linked directories separately. Record client differences and unsupported writes. The fixture alone cannot establish client behaviour.

## Cairn reader

Cairn tests local profiles with synthetic data. Personal discovery uses `CODEX_HOME` or `~/.codex`. Project discovery reads the profile's root markers, ordered fallback names and document budget. The reader falls through blank personal files, blocks ambiguous blank project candidates, reports shadowed candidates alongside a selected document and warns about over-budget documents without truncating them. Layered client settings and effective session behaviour still need client verification.

Generated `memories` and `memories_v2` directories are checked by name only. Cairn does not support writing native memories. Prepare a separate, reviewed Markdown excerpt outside both trees. For a database-only copy, keep [automatic memory sync](#automatic-memory-sync) off and use [private import](../guides/imports.md#import-private-memories-from-a-script). Supply a project name to preserve its origin. If you enable automatic sync later, the note can reach other projects.

```sh
cairn import --private --from codex --file reviewed.md --project demo --dry-run
cairn import --private --from codex --file reviewed.md --project demo
```

Replace `demo` with your project name. The second command saves an inactive note in the configured database. Plain `import` targets the portable library. Never point Cairn at raw session evidence.

## Staging output

The staging layout uses .codex/AGENTS.md for personal instructions and AGENTS.md for project guidance. It rejects an existing effective override or fallback and refuses conditional Claude rules. Manual-only bundles receive an explicit invocation policy. Tests rescan staged project files, verify inert assets and check that repeat output is empty. A live session with layered configuration may load different files.

Skill scans retain each selected ancestor scope, collapse direct sibling aliases, reject cycles and check the last matching name or absolute path in the profile's skills.config list. Disabled candidates cannot be staged. System roots and layered configuration remain outside this reader.

## Isolated client checks

On 12 December 2026, Codex CLI 0.172.0-alpha.2 on Linux x86_64 ran with a disposable HOME, CODEX_HOME, a synthetic Git root and a nested api working directory. A loopback-only Responses endpoint inspected the initial request and immediately returned a test error. No account, external model or tool calls were used. This verifies initial context assembly only.

| Input | Observed in initial request |
| --- | --- |
| Personal AGENTS.md, root AGENTS.md and nested TEAM.md configured as a fallback | Personal, root, nested in order |
| Empty personal override | Personal AGENTS.md remained present |
| Empty or whitespace project override | Ordinary AGENTS.md at that level disappeared. Nested fallback remained |
| Nonempty project override | Override replaced the ordinary file |
| Project budget 6 with root text `root_é_birch` | The root ended in U+FFFD after `root_`. The nested fallback disappeared |
| Authored skills in both project levels | Both descriptions appeared |
| Both skills explicitly manual | Neither description appeared |
| One skill disabled by name | Only the other skill appeared |

Cairn stops on an empty highest-priority project file to avoid importing hidden guidance. It preserves source bytes and warns on overflow. Verify other Codex builds independently. This initial test did not cover explicit invocation or model adherence.

Cairn compares declared MCP tool names in `agents/openai.yaml` with the selected profile's `mcp_servers` settings. A missing or disabled entry produces a warning. It does not connect to servers, check credentials or infer availability from inherited settings. Dependencies require manual review before staging.

## Explicit invocation after transfer

On 13 December 2026, the [profile check](README.md#claude-code-and-codex-round-trip) verified both project and personal skills on the same Linux CLI version. A neutral prompt omitted the manual-only description and body. An explicit `$local-explicit` request included the transferred skill body. No model completed a turn.
