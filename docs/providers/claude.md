# Claude Code

[Switch a project](../guides/projects.md#switch-from-claude-code-to-codex) between Claude Code and Codex with compatible skills and optional access to Cairn memories. See [what carries across](switching.md).

Reviewed the [memory and instruction guide](https://code.claude.com/docs/en/memory)
and [skills guide](https://code.claude.com/docs/en/skills) on 12 December 2026
for the local terminal client. The initial review used published documentation. Each isolated client check below names the tested configuration.

## Automatic memory sync

Choose `claude` under [**g** on Overview](README.md#automatic-memory-sync). Cairn adds `cairn agent portable claude` to `SessionStart` in `~/.claude/settings.json`. Setup requires the default `CLAUDE_CONFIG_DIR`.

Review the command in `/hooks`. Interactive Claude Code waits for [workspace trust](https://code.claude.com/docs/en/hooks#workspace-trust), including for user hooks. Review the folder before trusting it. Print mode (`claude -p`) can run settings hooks without that prompt. In the [isolated print-mode test](switching.md#user-hook-check), the initial system message included both personal and project notes outside a checkout.

[Claude Code](https://code.claude.com/docs/en/hooks) saves hook output over 10,000 characters in the session directory and sends a preview and path to the model.

## Optional project startup

Use [Switch agent](../guides/handoffs.md#wrap-up-and-resume) to preview the local grant and the `.claude/settings.local.json` SessionStart hook. For [project preferences](../guides/preferences.md#project-preferences), **c** also installs a UserPromptSubmit hook. Review each command in `/hooks`. The [client checks](switching.md#handing-work-to-the-next-session) describe what the agent receives and how to retrieve a handoff.

## Planned transfer support

| Source | Read into Cairn | Write to Claude Code |
| --- | --- | --- |
| Personal and project instructions | Keep Markdown, origin, directory and scope | Preview a scoped file and any change to existing instruction discovery |
| Conditional rules | Keep the selector and its base directory | Only when matching behaviour survives the transfer |
| Private local instructions | Report their presence, skip content by default | Excluded |
| Auto memory | Refresh safe Markdown topics as inactive project notes | Excluded, including the index |
| Authored skills | Read a whole bundle and record invocation controls | Only when destination scope and controls are compatible |
| Managed policy, plugins, synced caches and session logs | Excluded from import | Excluded |

## Instructions and rules

The personal defaults are `~/.claude/CLAUDE.md` and `~/.claude/rules/`.
Check `CLAUDE.md`, `.claude/CLAUDE.md`, `CLAUDE.local.md` and
`.claude/rules/**/*.md` within the selected project. Respect an alternate
`CLAUDE_CONFIG_DIR` for user configuration. Report possible influences from
outside the selected roots without silently copying them.

Claude [combines instructions](https://code.claude.com/docs/en/memory#how-claude-md-files-load)
from ancestors down to the working directory. Local instructions follow the
shared ones in each directory. Descendant guidance loads on demand. Keep
these boundaries when exporting. A relative `@path` resolves from the file
containing it. Preserve the reference and report missing or external targets.

**A new CLAUDE.md can suppress an existing AGENTS.md.** The documented
[AGENTS.md fallback](https://code.claude.com/docs/en/memory#agents-md)
requires v2.1.277 or later and an eligible session. In default mode, a project
`CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` in the working directory
or an ancestor takes precedence over the fallback. Personal, managed and
modular rules do not disable it. Claude does not apply Codex's
`AGENTS.override.md` convention. Check **Project instructions** in `/config`
and account for `claudeMdExcludes` and explicit imports before predicting
which files will load. Preview any lost or duplicate guidance. Flag unknown
client settings instead of assuming the fallback works.

For [path-specific rules](https://code.claude.com/docs/en/memory#path-specific-rules),
YAML `paths` accepts a list or a comma-separated string. Project patterns
are relative to the directory containing `.claude`. Personal patterns use
the session's primary working directory. Invalid YAML may cause Claude to
load the rule unconditionally. Skip rendering ambiguous rules and explain why.

## Learned memory

If you set an expiry in Cairn and later edit only the Claude topic text, review the edit in **Settings → Memory conflicts**. Keeping either version or merging the text preserves the local expiry. Change the expiry separately in **Memory expiry**.

To [suggest a project preference](../guides/preferences.md#project-preferences), choose a plain rule or an auto-memory topic with `type: feedback`, optional `name` and `description`, and a single short rule in the body. Cairn checks the whole note for sensitive content and leaves the header out of the suggestion. Longer notes remain searchable.

On launch and during `cairn sync`, Cairn enumerates immediate `projects/<key>/memory` directories under the enabled Claude profile and a safe personal `autoMemoryDirectory`. It reads top-level Markdown topics up to 1 MiB each. An index with standalone prose is kept as a note. An index containing only headings and links is used for link metadata. Cairn never follows index links. Unreadable, linked, malformed or potentially sensitive inputs are skipped independently. Repository settings cannot redirect this scan. A custom location or a project with an encoded key gets a stable scope without guessing an absolute repository path.

If the override points to an existing project memory directory, the project keeps its original scope. A change in capitalisation keeps the project and entry exclusions when both spellings identify the same project directory or topic file. This applies to default and custom directories. Cairn keeps the original topic filename in private comparison history after deletion or retirement so a change in capitalisation cannot create a new copy. Earlier versions discarded the filename on deletion. Keep the original spelling for those topics. Other names for the same `MEMORY.md` file also keep the index identity. Distinct directories and files on a case-sensitive volume remain separate.

If an earlier version imported a second copy, check its project and recipients in Memories. Exclude the extra ID from sharing or [retire that copy](../guides/memories.md#retire-a-memory) after reviewing local edits. When one directory or file has two active names, sync withholds both until you retire the extra copies.

For the default `projects/<key>/memory` layout, moving a Claude profile and setting `CLAUDE_CONFIG_DIR` to its new location keeps an unchanged deleted topic out of the library. If the topic changed while offline, use `cairn conflicts` to review it.

A custom `autoMemoryDirectory` outside that layout takes its identity from its absolute path. Moving it creates a separate scope. A previously deleted topic can appear as new, so review the new scope before enabling delivery.

The separate project scan below remains available for explicit selection and nonstandard locations. To share a memory as an authored Claude rule, [review the provider diff](../guides/configuration.md#share-a-memory). No action writes to Claude auto memory.

[Auto memory](https://code.claude.com/docs/en/memory#how-it-works) normally
lives under `~/.claude/projects/<project>/memory/`. Worktrees of the same
repository share it. Check the effective `autoMemoryDirectory` and
`CLAUDE_CODE_PROJECT_DIR_NAME` overrides. A shared or ambiguous location
needs an explicit project mapping before import.

`MEMORY.md` indexes topic files. Claude loads up to 200 lines or 25 KB of
the index at startup, whichever comes first, and reads topics as needed.
Treat an index link and its target as one candidate. Flag missing links and
offer standalone index prose for review. Keep notes inactive unless the user
explicitly selects them for guidance. Leave the source store untouched.

## Skills

Look for `<name>/SKILL.md` under `~/.claude/skills/` and project or nested
`.claude/skills/` directories. For [same-name skills](https://code.claude.com/docs/en/skills#where-skills-live),
enterprise takes priority over personal, then project. A nested skill can
remain available under a directory-qualified name. Exclude the reserved
`synced` cache. Report collisions before installing a second copy.

### Reviewing a partial scan

In **Local → Import files**, choose **claude** and press **Enter** to scan
configuration files. **Scan details** lists counts and up to 20 relative
paths with reasons. Cairn hides unsafe names and never displays link targets.
A rule with an invalid selector is excluded. A link inside a skill or an invalid
`SKILL.md` excludes that entire bundle. Other readable files remain available.
Cairn refuses a linked Claude profile and skips linked rules and skill
directories without following them. For skills linked from `~/.agents/skills/`,
review the originals with `cairn scan --from codex`.

Choose **Retry scan** after fixing a file. Only unchanged, eligible selections
stay checked. Use **Space** to select files and **Enter** on **Review selected**
to preview the import. Cairn rechecks those files before saving to the
Portable Library. Scanning leaves agent files and memory sync unchanged.

### Invocation controls

Keep relative references, supporting files and frontmatter together.
[Invocation controls](https://code.claude.com/docs/en/skills#control-who-invokes-a-skill)
are independent. `disable-model-invocation: true` prevents automatic use.
`user-invocable: false` hides the command from the user. Flag tool grants,
hooks, subagent configuration and [dynamic context](https://code.claude.com/docs/en/skills#inject-dynamic-context)
for review. Never execute commands during discovery or activate a bundle
when the destination cannot preserve a restriction.

## Reproduce the checks

The [synthetic fixtures](testdata/claude/) use a `.fixture` suffix so a
checkout does not install active guidance. In a disposable profile outside
this repository, copy both `project/` and `memory/`, removing only that
suffix from each filename. Keep the memory copy outside the project and
use it as read-only sample input. Record the OS,
`claude --version`, working directory, effective settings and client surface.
Start a fresh session for each instruction comparison.

1. With default project instructions, inspect `/context all` and `/memory`
   from the copied project root. Expect the AGENTS.md marker when fallback
   is available. Before v2.1.280 these views may omit directly loaded AGENTS.md.
   Compare the reported guidance with the marker as a secondary check.
2. Add a CLAUDE.md containing a different marker in the disposable copy.
   Expect the original marker to disappear in default mode. Replace the
   content with `@AGENTS.md` and check that it returns once.
3. In separate sessions, have Claude read `notes.txt` and `src/example.go`
   from the copy. Only the latter should load the Go rule. Verify the review
   skill is available by name and its relative checklist resolves. Inspect
   the manual-only flag without invoking any tools from the bundle.
4. When the reader lands, scan the sample memory directory twice. Expect one
   inactive note, one missing-link diagnostic and unchanged source bytes.
   Render the supported instruction and skill fixtures twice into a clean
   destination. The second preview should be empty.

Record outcomes separately for discovery and rendering. Nested skill
collisions, managed settings, alternate roots, worktrees and older clients
still need independent client checks.

## Cairn reader

Use `--directory services/api` with `--repo . --project demo` to include guidance from the repository root down to the selected working directory. References stay literal. Cairn skips private overrides and warns about possible fallback effects alongside selected guidance. Rule paths retain their directory base and native YAML. Invalid selectors stop discovery.

### Find existing project memories

In the terminal app, select the project, highlight Claude in Providers and press **m**. Check the proposed memory directory and project before pressing **Enter** to list topics. If the field is empty, enter the directory shown by Claude's `/memory` command. Press **f** for a separately reviewed Markdown file.

For a scripted scan, use the Git repository root and an explicit logical project. Use the same logical name for linked worktrees. An ordinary provider scan reads guidance and skills. The separate `--memory` option requests topic discovery.

```sh
cairn scan --from claude --memory --repo . --project demo
```

Cairn checks the user configuration under `CLAUDE_CONFIG_DIR` or `~/.claude`. An absolute or home-relative `autoMemoryDirectory` in the user's `settings.json` takes precedence. A simple `CLAUDE_CODE_PROJECT_DIR_NAME` beside an explicit `CLAUDE_CONFIG_DIR` selects a shared store. Check the project association carefully when several repositories use the same location.

Otherwise Cairn checks one existing `projects/<key>/memory` directory. The key replaces each non-alphanumeric character in the canonical Git root with a hyphen. Linked worktrees require an absolute Git pointer and matching main repository records. This single-project command never enumerates sibling stores. Different paths can generate the same key. Choose the exact directory if ownership is unclear.

Use `--memory-dir` instead for a project override, a non-Git workspace, an unverified mapping or an explicit client setting. Repository settings cannot authorise another directory. Long paths with hashed keys, non-ASCII paths and nonstandard worktree layouts require the explicit fallback. Linked topic files and linked parent directories are refused. The following commands save selected topics to Private Memories. Omit `--private` for a portable Library import.

```sh
cairn scan --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo --dry-run ID
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo ID
```

Select a topic ID after review. The reader lists top-level Markdown topics, identifies simple local Markdown links from MEMORY.md, and reports missing targets and standalone prose separately. It excludes the index itself, transcripts and child directories. Use a separate `--file` excerpt for reviewed index prose. Imported topics remain inactive.

### Directory verification

On 14 December 2026, Claude Code 2.1.346 on Linux x86-64 created memory directories in disposable profiles for a Git root with punctuation and spaces, a linked worktree, a named project override and a user settings override. In each case Cairn located the same directory, listed a twice-linked synthetic topic once and flagged a missing link. The user settings override also won when both overrides were present. Checks used an isolated local endpoint with no successful model request. Other client versions, platforms and policy combinations remain unverified.

### Configuration and path checks

Personal scans respect `CLAUDE_CONFIG_DIR`. A customised root has the same logical IDs as the default location. Project scans keep repository paths independent of personal configuration. Where no local or ancestor Claude guidance is present, an AGENTS.md file is labelled as a possible fallback. Cairn does not convert that candidate to a new CLAUDE.md automatically.

Claude Code 2.1.346 on Linux x86_64 was tested with only the Read tool enabled in two separate print-mode sessions. An isolated loopback endpoint requested a single read inside a synthetic project and then returned a test error. The marker from a rule scoped to `**/*.go` appeared after reading `test.go` and stayed absent after reading `guide.txt`. This checks context attachment for one matcher and version.

## Staging output

Synthetic round trips cover CLAUDE.md, path rules in their original directory and manual-only skills. Staging blocks possible AGENTS.md suppression, private overrides and unresolved imports. Verify the final installation location and client version before use. Verify custom session settings separately.

Skill scans include ancestors within the selected checkout and flag competing names. Inspect personal scope separately. Enterprise, plugin and synced content are outside the authored skill inventory.

## Isolated client checks

Claude Code 2.1.346 on Linux x86_64 was exercised on 12 December 2026. Each run used a disposable HOME and Git repository, a synthetic API key and a loopback-only test endpoint. The client ran in print mode with session persistence disabled. The endpoint inspected synthetic markers and returned an error without model inference.

| Synthetic input | Observed in the request |
| --- | --- |
| Personal CLAUDE.md and project AGENTS.md alone | Both markers |
| Added project CLAUDE.md | Personal and project Claude markers. The AGENTS marker disappeared |
| Added an explicit @AGENTS.md import | Both project markers |
| Nested working directory and nested CLAUDE.md | Root and nested guidance |
| Added CLAUDE.local.md | Private marker was present alongside the shared marker |
| Ordinary and manual-only project skills with the Skill tool enabled | Only the ordinary skill description appeared |

Cairn refuses output that could suppress existing AGENTS.md guidance. This initial check covered discovery only.

## Explicit invocation after transfer

On 13 December 2026, the [profile check](README.md#claude-code-and-codex-round-trip) verified both project and personal skills on the same Linux CLI version. A neutral prompt omitted the manual-only description and body. An explicit `/local-explicit` request included the transferred skill body. No model completed a turn.
