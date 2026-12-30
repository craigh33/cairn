# Kiro

[Sharing a memory](../guides/configuration.md#share-a-memory) creates a reviewed copy as authored guidance. The original stays inactive. Cairn leaves generated memory stores untouched.

Kiro distinguishes guidance people write (steering), reusable procedures (skills)
and facts the agent recalls (memory). A scoped steering file can become a Cairn
rule. A learned fact should remain an inactive note until its owner chooses to
share it as guidance.

This is a documentation review of local Kiro IDE and CLI behaviour on
12 December 2026. Cairn reads steering and local skill candidates. The paths and version
thresholds below come from Kiro's documentation. The CLI version check below covers the terminal surface only.

## Automatic memory sync

For **Kiro CLI v3**, choose `kiro` under [**g** on Overview](README.md#automatic-memory-sync). Review `cairn agent portable kiro` before enabling it. The CLI loads [global hooks](https://kiro.dev/docs/hooks/) automatically from `~/.kiro/hooks/`. Cairn writes `cairn.json` there using the `v1` file format. Setup requires the default `KIRO_HOME`.

The [`SessionStart` trigger](https://kiro.dev/docs/hooks/types/) adds synced notes across projects as context. For output over 3,000 characters, Kiro CLI 3.6 and later save the full text to a file and give the agent a preview and the file path. Tests cover the file and output format. Live delivery remains unverified. This setup excludes Kiro IDE and CLI v2.

## Transfer plan

| Content | Planned read into Cairn | Planned write to Kiro |
| --- | --- | --- |
| Steering Markdown | Read selected personal and workspace files with their inclusion mode and reference base. | Render supported modes to the matching steering directory after preview. Skip any change that would widen scope. |
| `AGENTS.md` | Record the path, scope and other tools that discover the same file. | Keep shared files untouched by default. Never put a conditional rule in an unconditional file. |
| Local skills | Read the whole selected directory, including relative references and assets. Report shadowed copies. | Install a reviewed bundle in the selected Kiro-specific root. Preview other readers before using a shared root. |
| Learned memories | Accept an explicitly supplied JSONL export after the schema is verified. Keep personal and repository records distinct. | No memory writer planned in the first pass. Kiro provides its own review and import workflow. |
| Sessions, managed stores, MCP-served skills and agent configuration | Exclude from automatic import. A remotely served skill may have no local package. | Leave these under Kiro's control. |

## Steering

The [Kiro steering guide](https://kiro.dev/docs/steering/) gives workspace
guidance in `.kiro/steering/` priority over conflicting personal guidance in
`~/.kiro/steering/`. Keep both origins. Do not overwrite the personal copy when
importing a project override.

YAML frontmatter must start at the beginning of a steering file. Omitting
`inclusion` and `fileMatchPattern` defaults to `always`. Cairn marks a blank
or null `inclusion` as unresolved. It also blocks `fileMatchPattern` unless
`inclusion` is `fileMatch`. Correct the controls in the source file and scan
again before staging.

| Inclusion | Preserve on transfer |
| --- | --- |
| `always` | The scope where the instruction applies. |
| `fileMatch` | The original `fileMatchPattern` string or array of globs. |
| `manual` | The requirement for explicit user selection. |
| `auto` | Both `name` and `description`, which Kiro uses to select relevant guidance. |

CLI engine V3 supports all four modes. V1 and V2 have partial support.
Record the engine separately from the client version. Skip writes if the target
cannot preserve the activation condition.

Kiro also discovers `AGENTS.md` in the personal steering directory, workspace
root and subdirectories. These files have no inclusion modes. Keep nested
locations distinct until client tests establish where their guidance applies.
Do not infer another tool's directory inheritance rules.

Preserve references such as `#[[file:docs/style.md]]` as text. Workspace
steering resolves them from the workspace root, personal steering from
`~/.kiro/steering/`, and `AGENTS.md` from its containing directory. The IDE
and CLI V3 also document line ranges and one-level folder listings. A scan
never opens a reference target. It reports the base and flags unsafe
relative paths or malformed ranges without printing the target name.
For example, `#[[file:style.md:2-4]]` selects three lines and
`#[[folder:config]]` lists one directory level. Cairn reports those forms
as unsupported for CLI V1 and V2. It preserves the literal text on import
and blocks staging any reference because the destination may resolve
it to different content.

## Skills

The [Kiro skills guide](https://kiro.dev/docs/skills/) describes the following
discovery order for a same-name collision. Workspace skills win over personal
skills. Within a scope, Kiro's own directory wins over a shared directory.

| Scope | Kiro directory | Additional directory in CLI 3.7.1 or later |
| --- | --- | --- |
| Workspace | `.kiro/skills/` | `.agents/skills/` |
| Personal | `~/.kiro/skills/` | `~/.agents/skills/` |

Do not infer IDE support for the additional CLI directories. Report the
effective bundle and each shadowed path. If two paths resolve to the same
bundle, show the other readers and import it once. Cairn flags shared paths
and aliases because Codex, Cursor, Kiro and Antigravity may discover a skill
under `.agents/skills/`. The warning does not confirm activation in any client.

With both CLI roots selected, Cairn recognises a direct same-name relative link such as
`.agents/skills/review` pointing to `../../.kiro/skills/review`, or the reverse.
It reads only the real directory, reports the other path and keeps the real path
as the source. Only a real Kiro-native source can be staged. Cairn never creates
links. Cycles, missing targets, absolute links and links outside the selected
roots require review.

Each bundle has a `SKILL.md` with a YAML `name` matching its directory
(up to 64 lowercase letters, digits and hyphens) and a `description` of up to
1,024 characters. Keep supporting files together. Never run bundled scripts or
expand CLI-only argument placeholders during discovery. A custom agent may
require explicit `skill://` resources for skills and `file://` resources for
steering. Report missing resources without editing the agent configuration.

## Learned memory

The [Kiro memory guide](https://kiro.dev/docs/memory/) documents import and
export from IDE 1.6.2 and CLI 3.8.0, including when Memory is off. In the IDE,
open **Memories → Settings → Export memories**. In the CLI, open
`/memories`, select **export** and save `kiro-memories.jsonl` to a chosen
folder. Use this explicit file for review. Exclude `~/.kiro/memories/` and
`~/.kiro/identities/<user>/memories/` from discovery.

Kiro describes a title, description and content, but the reviewed guide does
not establish the exact JSONL fields, scope encoding or stable identifiers.
Capture a sanitised export before implementing that mapping. Kiro's 1,000
memory import limit concerns its own importer. It should not silently
truncate a file read by Cairn.

## Reproduce and verify

The [synthetic fixtures](testdata/kiro/) use a final `.txt` suffix to keep
them inert. In a disposable local profile with a new workspace, copy the files
as shown below. Record the OS, IDE or CLI build, engine, agent and enabled
resource paths. Use a fresh session for each change.

| Fixture under `testdata/kiro/` | Destination in the test profile |
| --- | --- |
| `personal.md.txt` | `~/.kiro/steering/style.md` |
| `workspace.md.txt` | `.kiro/steering/style.md` |
| `match.md.txt` | `.kiro/steering/match.md` |
| `manual.md.txt` | `.kiro/steering/manual.md` |
| `auto.md.txt` | `.kiro/steering/auto.md` |
| `nested.md.txt` | `examples/AGENTS.md` |
| `native-skill.md.txt` | `.kiro/skills/check-heading/SKILL.md` |
| `shared-skill.md.txt` | `.agents/skills/check-heading/SKILL.md` |

1. Ask for a sample heading with only personal steering, then add workspace
   steering. Expect sentence case first and title case second. Check the
   loaded sources alongside the answer.
2. Compare a Go file with a Markdown file. Expect the match rule only for Go.
   Invoke the manual rule explicitly and ask about release summaries to test
   automatic selection. Record which rules the client actually loads.
3. Add distinct markers to `style.md` and `examples/style.md` in the workspace.
   Check which marker the nested reference resolves to and where the nested
   guidance is loaded. Repeat outside `examples/` to establish scope.
4. On CLI 3.7.1 or later, invoke `/check-heading` with both bundles present.
   Expect the native marker. Move the native bundle to the personal Kiro
   directory and repeat. Expect the shared workspace marker. Repeat with a
   custom agent to check resource selection.
5. In a disposable account, export one synthetic personal note and one
   repository note. Check the actual JSONL fields and scope before adding
   a fixture. Test a repeated line, malformed line and unmapped repository
   against the future reader. Confirm no note becomes active steering.

These checks are pending. Record observed results separately for the IDE
and CLI before advertising support. Once a writer exists, compare a second
preview with the first applied result and confirm it reports no changes.

## Cairn reader

The reader covers personal and workspace steering, AGENTS.md at each selected ancestor and native skills. Include shared skills explicitly with `--client cli-3.7.1+`. Scan the personal and project scopes separately. The CLI retains both competing candidates. Review precedence and custom agent resources before use. Tests exercise global and workspace layouts, all four inclusion modes, malformed metadata and nested guidance. JSONL import awaits a versioned export fixture. The staging path is opt-in.

## Staging check

Select a native steering ID from `cairn inventory`. In a disposable directory run `cairn diff --to kiro --client v3 --project demo --output ./stage ID`, then replace `diff` with `apply` and repeat the diff. Check the first byte of frontmatter, exact inclusion mode and relative file path. Synthetic tests cover all four modes, a conflicting edit and a second empty plan. The staging renderer blocks unresolved references, shared AGENTS files and older or unspecified engines. Review custom agent resources separately. The project reader checks for same-name personal steering files and skill bundles when given a personal home. It does not import those files into the project.

## Installed CLI check

On 13 December 2026, Kiro CLI 3.10.2 on Linux x86-64 reported a sign-in requirement for `kiro-cli --v3 chat --no-interactive --trust-tools= '/memories'` in an empty profile. The v3 flag selected the requested engine. No conversation began. Steering activation, command selection and JSONL fields remain unverified.

## Check a custom agent

Use `--agent review` to inspect `.kiro/agents/review.json` below the selected source root for scan and import or the staging root for diff and apply. The file must already exist. Omit the flag to avoid opening any agent configuration.

```sh
cairn scan --from kiro --client cli-3.7.1+ --agent review --repo . --project demo
cairn diff --to kiro --client v3 --agent review --output ./stage --project demo ID
```

Cairn checks the top-level `resources` array against each original path. Examples include `skill://.kiro/skills/*/SKILL.md`, `skill://~/.kiro/skills/*/SKILL.md` and `file://.kiro/steering/**/*.md`. A whole `**` segment matches zero or more directories. Personal paths require the `~/` prefix. Configuration fields other than resources are ignored. Warnings on standard error identify unmatched paths. The check never opens resource targets, modifies the agent configuration or copies it into dotfiles. Matching a declaration does not prove that a client attached the content.

The check covers local JSON and documented path patterns. Complex or inherited settings need manual review. Kiro CLI 3.10.2 also required sign-in for `kiro-cli --v3 agent validate --path .kiro/agents/review.json` in a synthetic project.
