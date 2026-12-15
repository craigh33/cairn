# Using Cairn

## Choose an installation

Use the [stable Homebrew release](../README.md#stable-release) for everyday use. Homebrew manages upgrades. Run `cairn` directly after installation. For Windows or a standalone binary, follow the [manual download and verification steps](releases/README.md#choose-a-download).

### Try a release candidate

Choose one Homebrew channel. If you already have the stable formula, follow the [channel switching guide](releases/homebrew.md#switch-channels) first.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
cairn
```

## Open the terminal app

Run `cairn` in a terminal. If your library has no saved provider list, Cairn checks for installed tools and configuration markers. Press **Space** to change the suggested selection. **Esc** quits without saving. **Enter** saves your choices in `~/.cairn/settings.toml`, opens the private database and refreshes supported memories. Leave all unchecked to keep your library disconnected. Change the list later in **Settings → Providers**. Saving that list refreshes memories immediately.

SQLite is built in. To choose a different library and providers, press **c**, enter a directory, select providers with **Space**, then press **Ctrl+S** to review and **y** to save.

For longer actions, mist drifts across two hills beside the current task. Press **Esc** to cancel a read. Once a write starts, Cairn finishes it before accepting new input. Plain mode keeps the hills still.

Cairn bundles its illustration for offline use. In a roomy terminal, Overview and **?** show it using the available terminal graphics or coloured blocks. The plain theme and `NO_COLOR` use a small text logo. Narrow screens and redirected help omit the artwork.

| Screen | What to do |
| --- | --- |
| Overview | Move with the arrow keys or **j** and **k**. Press **Enter** to open, **?** for help, **Esc** to go back and **q** to quit. |
| Project (**p**) | Pick a name and repository, or clear the name for personal scope. Cairn remembers this choice on this machine. Scripted scans and imports require explicit project flags. |
| Memories | Press **a**, **e** or **d** to add, edit or delete a private note. **Ctrl+S** reviews an edit. Use **/** to filter by content, project, provider or ID. Press **g** to expand identical notes and **s** to share one. |
| Switch agent (**w**) | Choose Claude Code, Codex or [Antigravity](#use-antigravity). Use **p** to cycle restored projects, **m** to include memory access and **Enter** to preview. |
| Adopt configuration (**a** on Overview) | Review personal files and the bound project or nearest Git repository. Press **Enter** to inspect a file, **n** for discovery details, **s** to select skills only, **Space** to toggle items, **r** to review the combined diff and **y** to save. **Esc** skips adoption. |
| Providers (**i**) | Check available sources, select a provider and review existing context. Press **r** on the provider list to refresh detection. |
| Library | Browse imported skills, guidance, rules and notes. Select with **Space**, press **r** and choose a destination and separate staging directory. Review the diff, then press **Enter** and **y** to write. |
| Managed files (**m**) | View personal and project files, edit guidance with **e**, choose destinations with **d** or review provider changes for the highlighted scope with **r**. |
| Settings (**s**) | Inspect each setting and its source. Press **Enter** to edit or **r** to reset. In the provider picker, **Space** toggles a provider and **Ctrl+S** reviews the order. |

**Esc** cancels a preview. Cairn checks for conflicting edits before writing. Library transfers to Cursor are preview-only. The terminal uses Kiro v3 and Antigravity CLI. Use the commands below for other client options, backups and explicit note exchange. Cairn stages agent files for review and leaves Git operations to you.

Run `cairn --help` for scripts. Without an interactive input and output terminal, bare `cairn` prints help. Generate completion scripts with `cairn completion bash`, `zsh`, `fish` or `powershell`.

## Everyday tasks

| I want to… | Start on Overview |
| --- | --- |
| Find a decision from a previous session | Press **/** and search for a word from the note. |
| Keep a memory on another machine | Open **Memories**, highlight a note and press **s** to [review a portable copy](#share-a-memory) in **.cairn**. |
| Use the same project memories in another agent | Press **w** in a Git checkout and [enable the memory skill](#switch-from-claude-code-to-codex). A hosted agent can receive matching excerpts. |
| Pick up tomorrow where I left off | [Enable the skill in both agents](#wrap-up-and-resume), then finish with `/cairn wrap-up` in Claude Code and continue with `$cairn resume` in Codex. |
| Share a project preference with another agent | Press **v** to [review suggestions and choose recipients](#project-preferences). |
| Check changes at the end of the day | Press **r** to sync, then **x** to [compare versions](#review-a-memory-conflict). |
| Include notes from Obsidian | Press **s** then **o** to [choose a folder and select notes](#connect-an-optional-obsidian-folder). |
| Bring over skills or rules | Press **a** to review individual files, then **m** on Overview to [manage destinations](#update-providers-from-cairn). |

## What happens when you open Cairn

| Starting point | What to expect |
| --- | --- |
| New agents and no previous Cairn setup | Choose the providers you want to use, even if they have no configuration yet. Open **Memories** and press **a** to write your first note. No provider files are created on launch. |
| Existing Cairn library | Cairn reuses your settings and private store. Restoring only `.cairn` on a different machine brings back the portable copies. Existing agent guidance stays in place. |
| Existing agents and no previous Cairn setup | Confirm your providers. Claude topics appear in **Memories** if enabled. Overview counts skills and other eligible files separately from memory results. Approving project items remembers the repository locally. Shared project instructions appear once. For Codex, press **i**, select Codex and press **f** to choose a reviewed Markdown excerpt. Press **a** on Overview to review skills, instructions and rules. |

Use `.cairn` to keep the configuration you want to carry between machines. A private note becomes portable when you share it to **.cairn**. Changes to provider files require a separate reviewed action. Adopted configuration remembers the source provider as its first destination.

## Switch from Claude Code to Codex

1. Run `cairn` inside the Git repository. Enable Claude and Codex. Cairn refreshes supported Claude Code topics into private storage. Press **/** to check a decision and its project.
2. From Overview, press **w** and choose **Use with Codex**. Check the project name. If you restored `.cairn` on a new machine, press **p** to choose the old project. Confirm that it belongs to this checkout.
3. Press **m** to include the optional Cairn memory skill. Press **Enter** to review the access, skill files, activation and skipped items. Press **y** to apply or **Esc** to cancel. For individual bundle selection, use **Adopt configuration** and **Managed files** instead.
4. With memory enabled, Cairn shows the number of searchable notes and a sample prompt. Start a fresh Codex session in the same repository. Adapt `$cairn What did we decide about migrations?` to your project. If there are no notes, ask it to remember your first decision. To switch back, repeat with Claude and use `/cairn`. Both skills use the same private store.
5. Use `$skill-name` for a transferred Codex skill. For plain-language questions, see [how the clients discover Cairn](providers/switching.md#asking-about-a-past-decision).

Cairn saves compatible skills, companion files and destination choices in `.cairn`. It remembers the active repository on this machine. To carry a decision to another machine, select it in **Memories**, press **s** and review a portable copy in **.cairn**. Private notes and access approvals stay local. A restored project requires fresh approval on the new machine.

### Use Antigravity

Enable Antigravity in Settings. Open Cairn in the repository, press **w** and choose **Use with Antigravity**. Pick one option, press **Enter** to preview, then **y** to apply.

| Key | CLI preview | What it enables |
| --- | --- | --- |
| **m** | `cairn switch antigravity --with-memory` | The shared project skill for search, saving decisions and handoffs |
| **s** | `cairn switch antigravity --on-start` | The skill and automatic refresh of approved context at session start |
| **c** | `cairn switch antigravity --capture` | Both features plus local checks for explicit project preferences |

For a scripted install, repeat the preview with `--apply`. Check compatible skills in the preview. Antigravity and Codex share `.agents/skills/`. The Antigravity CLI and App can both run `.agents/hooks.json`. Keep this file local unless you intend to share its commands. Existing custom hooks stay untouched. Choose **m** alone if they conflict.

Start Antigravity CLI in the repository root as the only workspace. Review `/skills` and `/hooks`. Try `/cairn resume` after a Claude Code or Codex wrap-up. Use `/cairn wrap-up` to hand work back. Approved preferences travel separately. With capture enabled, check **v** in Cairn for suggestions. Antigravity capture is silent and checks only the first model invocation with the required session fields. See [client requirements and test coverage](providers/antigravity.md#project-memory-and-hooks).

### Wrap up and resume

In the same Git checkout, open **w** and select Claude Code. Press **m** for the memory skill, **Enter** to preview and **y** to apply. Repeat for Codex. For automatic refresh, press **s** in Switch agent instead of **m** for each receiving client. This includes the skill. Review the hook in the client’s `/hooks` screen and approve it only in a trusted project.

1. Finish a Claude Code session with `/cairn wrap-up`. The skill asks the agent to summarise progress, an agreed decision and the next step. Check the summary before approving the command. Cairn stores a single private line of up to 2,048 bytes. It never reads the transcript.
2. Open a fresh Codex session in that checkout. With startup enabled, ask to continue where you left off. The hook tells the agent a handoff exists. The agent can read it when asked. Use `$cairn resume` for explicit recall. In reverse, use `$cairn wrap-up` and `/cairn resume`.
3. Replace the summary at the next wrap-up or explicitly ask the skill to clear it. A checkout has one handoff across branches. Check the current branch and files before continuing. Save lasting decisions separately with a remember request.

For a scripted setup, preview `cairn switch codex --on-start` and repeat with `--apply`. Use `claude` for the other direction. The command also previews compatible skills. Keep a trusted `cairn` executable on PATH. The hook runs an external command with the client’s hook permissions. Review `.codex/hooks.json` or `.claude/settings.local.json` before sharing any checkout changes. Cairn refuses to replace customised settings. In that case choose **m** only or use `--with-memory` and run `cairn sync` manually.

Startup checks the active project’s portable notes and enabled Claude topics. The agent receives approved preferences, a handoff notice if one is available, and a search hint when it can look up project memories. Note text and the handoff summary stay private until requested. Model behaviour and permission prompts depend on the client.

**If you see “Cairn refresh incomplete”**, run `cairn sync` for a full refresh across projects, then open `cairn` to review any conflicts. On a large first import, you can still search the memories Cairn has saved so far. The scan stops after 1.5 seconds to leave time for approved preferences and the handoff notice within the two-second command deadline. The client hook has a three-second timeout. Use the same full refresh for a custom scope or a missing topic.

Inspect the current handoff with `cairn agent handoff`. Use its revision in `cairn agent wrap-up -- 0 'Migration drafted. Next run integration tests.'` (zero for the first save) or `cairn agent clear-handoff 1`. If another session changed it, review the latest version first. Keep sensitive information out of shell arguments, which can appear in history and process listings.

### Project preferences

Tell Claude Code once how you want PRs written and use that preference in Codex.

1. In the project, open Cairn and press **w**. Choose Claude Code, press **c** for prompt capture, then **Enter** to review and **y** to apply. This includes the skill and startup refresh. Choose Codex the same way, using **s** for startup alone or **c** to capture in both directions. Review the commands in each client's `/hooks` screen. Codex requires explicit hook trust.
2. In a fresh Claude session, say “For this repo, always include test results in PR descriptions.” Cairn checks submitted prompts locally and saves the suggested wording and source agent in the configured database. It reads no transcript. A remote PostgreSQL database will receive matching suggestions.
3. From Overview, press **v**. Inspect the exact wording with **Enter**, then **Esc** to return. Press **r** to choose agents with startup enabled. Toggle each with **Space** and review with **Enter**. Shortcuts are **1** for Claude, **2** for Codex, **3** for Claude and Codex together and **4** for Antigravity. Confirm with **y**. This replaces the recipient list. **e** edits and pauses delivery until you approve again. **d** removes a rule.
4. Start a new Codex session in this checkout. Ask “Draft the PR description.” The approved preference reaches the client automatically. A hosted model can receive it and Codex can treat it as a developer instruction. Review the result. Existing sessions keep earlier context.

Capture recognises short, single-line English requests with an explicit project scope and wording such as “always”, “never” or “prefer”. It skips questions, common one-off requests, exact duplicates and likely secrets. Detection is best effort. Keep private details out of preferences. Cairn keeps up to 64 entries per checkout, each up to 320 bytes, with a 2 KiB budget for each agent's approved preference block. Older decisions stay searchable on demand.

For scripts, preview `cairn switch claude --capture` and `cairn switch codex --on-start`, then repeat each with `--apply` after review. Use the ID and current revision from `cairn preferences list` with `cairn preferences approve ID REVISION codex`, `cairn preferences edit ID REVISION 'new wording'` or `cairn preferences remove ID REVISION`. For multiple recipients use comma-separated names, for example `cairn preferences approve ID REVISION codex,antigravity`. A stale review requires a fresh list. Any process with the same local access can use these commands. Protect the configured database and agent shell permissions.

To stop capture and keep startup, apply **s** alone or `--on-start` for that agent. Cairn can replace its own exact hook templates and leaves customised files alone. To stop all access, use `cairn agent disconnect`. It leaves preferences in the database. Remove unwanted rules before re-enabling startup, which resumes approved delivery. These rules stay out of the portable library and note backups.

### Project memory access

Keep `cairn` on the agent's PATH. Your agent needs permission to run it. The skill uses the CLI on demand. **Any process able to run these commands in the active, approved checkout can search, add and correct eligible project memories, including future ones. It can also read, replace or clear the current handoff.** Personal notes, directory-specific notes, target restrictions and detected secrets are excluded. Secret detection is best effort. A hosted model may receive queries and returned text. Review project content and agent permissions first. These checks scope the `agent` commands. They provide no isolation from other commands available to a local shell.

Cairn leaves generated memory stores and instruction files alone. It can read supported Claude topics, but Codex's [experimental memory importer](providers/codex.md#claude-code-memory-import) is separate. Codex decisions saved through the skill can be recalled in Claude. Codex's own generated memories remain outside this workflow. See [settings and skill compatibility](providers/switching.md).

### Switch from the command line

Run these in the repository. Set providers once if you have yet to choose them. Refresh before switching to bring in the latest Claude topics and portable notes.

```sh
cairn settings set providers claude,codex
cairn sync
cairn switch codex --with-memory
cairn switch codex --with-memory --apply
cairn agent search -- 'migrations'
```

Omit `--with-memory` for skills alone. This leaves existing memory approvals in place. Use `--project NAME` to select a restored project. The CLI recomputes the plan when you pass `--apply`. The interactive preview also checks for changes since you reviewed it. If a step fails after saving files, review again to finish. Existing unrecognised edits require manual review.

Search returns up to five matching notes as JSON. Refine a broad query. Use `cairn agent remember -- 'Use additive migrations'` for a private decision or `cairn agent correct ID REVISION 'replacement'` with the ID and revision from search. Repeated text is a no-op. A stale revision requires a fresh review.

Repeat the switch with memory enabled after upgrading Cairn to review skill updates. Run `cairn agent disconnect` in that checkout to revoke access and both startup and prompt capture approvals. This leaves the handoff stored privately. Remove the Cairn hook entry in the client to stop launching the command. To keep manual access, reapprove the skill with **m**. To remove the launcher too, first check for personal edits, then remove the installed `.agents/skills/cairn/SKILL.md` or `.claude/skills/cairn/SKILL.md`. A shared skills directory may be visible to other agents. Deleting a skill alone leaves the CLI approval intact.

## Update providers from Cairn

Open **Managed files** with **m**. Each row shows its project or personal scope, original source and destinations.

1. Press **e** to edit plain guidance, then **Ctrl+S** to review and **y** to save in `.cairn`. For rules or complete skill bundles, **Enter** shows the portable source path. Preserve the activation policy and existing asset layout when editing those files.
2. Press **d** to choose destinations for a file. Use **Space**, **Ctrl+S** and **y**. Clear them all to detach the file. This leaves existing agent files in place. A disabled provider stays paused until you enable it in Settings.
3. Highlight a file in the scope you want to update. Press **r** to see the combined diff for that entire scope. Check shared paths, executable assets and skipped items. Press **y** to approve or **Esc** to cancel. The first approval on a new machine also records matching files locally.

Cairn can translate compatible Claude and Codex guidance and skills. Antigravity also accepts unrestricted Claude and Codex project skills. Kiro v3 and Antigravity use their native rule formats. Cursor library transfers remain preview-only. A missing destination can be created after review. Cairn skips incompatible rules, external edits, previously managed files removed outside Cairn and existing files without a matching local baseline. Resolve differences before trying again. Changes to the reviewed plan invalidate the approval.

### Restore on another machine

Open Cairn with the trusted `~/.cairn` folder in place. Portable settings, guidance and skills are available immediately. Portable notes rebuild the private index. Machine paths, private-only notes, backups and approvals stay on the original computer. Use **m**, select a row and press **r**. Confirm the local repository when prompted, then review the actual files separately. Cairn remembers one active project directory at a time. Run the same review again to check for outstanding changes.

## Automatic memory sync

Open Cairn or press **r** on Overview to refresh. For scripts, set your providers once with e.g. `cairn settings set providers claude,codex`. Use `cairn settings set providers none` for a library without connected providers. This saves `providers = []`, which Cairn 0.1.0 rejects. To downgrade, choose at least one provider first. An absent key prompts for selection on interactive launch. In both cases scripts refresh portable notes and any explicitly connected Obsidian selection. Run `cairn sync` or `cairn sync --json`. The summary counts new, updated, unchanged and skipped inputs and protected conflicts. In JSON, `conflicts` lists all conflicting IDs. When Obsidian contributes conflicts, `vault_conflicts` counts those entries. Help, detection and ordinary subcommands do not run this refresh.

- Cairn reads inactive notes from the trusted `.cairn/cairn.json` manifest across all projects and providers. Restoring that folder on another machine brings those notes and preferences back on launch.
- When Claude is enabled, Cairn reads [local Claude topics](providers/claude.md#learned-memory) across projects. It gives each store a stable project label with a short digest. The selected project sets the scope for new notes and manual scans. Memories shows all scopes.
- Codex, Cursor, Kiro and Antigravity support reviewed Markdown excerpts. Their internal memory stores, conversations and generated files stay outside the scan. Instructions, rules and skills have their own review flow.
- Only the configured private database receives newly discovered content. The default SQLite file stays outside `.cairn`. If you selected PostgreSQL, that server receives the memories. No files are sent to agents or Git on launch.

Identical text in the same scope appears together. Press **Enter** to see sources or **g** to work on one record. Changes to a known source refresh a clean local copy. Portable updates require a newer revision. Missing files never delete notes, and a changed or deleted local note stays protected. Press **x** on Overview to review a conflict.

## Review a memory conflict

Suppose you edited a migration decision in Cairn and Claude Code changed the same topic. Press **r** on Overview to refresh, then **x** to open **Needs review**. Press **Enter** to compare the last accepted source, your private copy and the incoming version. Check the project on each version. Press **Esc** to return to the list.

| Key | Decision | Effect |
| --- | --- | --- |
| **m** | Keep mine | Acknowledge this source version and keep the private edit or deletion. |
| **i** | Use incoming | Update or restore the private note from this source. |
| **e** | Merge | Edit your private copy and press **Ctrl+S** to preview the result. |
| **Esc** | Defer | Leave both versions untouched for later. |

Press **y** to confirm a preview. A decision changes only the private database. Sharing to an agent or `.cairn` remains a separate action. If anything changes during review, open the comparison again. A new source edit can prompt again after keeping a private edit.

If you connected Obsidian, **x** also checks your selected notes. Choose **Obsidian** in the list, or go straight to the vault changes when those are the only ones pending. [Review vault changes](providers/obsidian.md#review-changes-at-the-end-of-the-day) separately. Choosing **Local** there can write to the vault after confirmation.

### Review from the command line

Run `cairn conflicts` for Claude Code topics and portable copies. Use `cairn vault review` for selected Obsidian files. If sync lists both commands, check both lists.

```sh
cairn sync
cairn conflicts
cairn conflicts KEY
cairn conflicts KEY --keep incoming
cairn conflicts KEY --keep incoming --approve CODE
```

Replace `KEY` with the source-specific key from the list. Replace `CODE` with the code from the preview. Other choices are `--keep mine`, `--keep defer` and `--merge merged.md`. The list and `cairn conflicts --json` omit private text and paths. A selected comparison prints note text, so avoid sending it to logs.

For a reviewed Markdown excerpt, select the file again in **Providers** or run `cairn conflicts --from codex --file decision.md`. Repeat the source flags when viewing or confirming a key. Include the original `--project NAME` if applicable. Cairn never scans these excerpts on launch.

If you deleted an excerpt in Cairn, select the original file again to restore it. In **Needs review**, press **i** to preview the incoming version and **y** to confirm. For scripts, run `cairn conflicts --from codex --file decision.md` and repeat those source flags with the key, `--keep incoming` and the approval code. Cairn checks the file again before saving. Use a different filename for an unrelated excerpt with the same name in the same project.

An unchanged source stays quiet after a private edit or deletion. An unavailable source or changed scope prevents replacement. Check the original path, permissions and scope. Cairn never guesses a new path or deletes a private memory because a source disappeared. Older databases may have only a comparison hash. In that case the original text is unavailable until a new agreement is saved.

## Connect an optional Obsidian folder

In Settings, press **o**, enter a folder such as `~/Notes/Work/Decisions` and select notes with **Space**. Press **r** to review and **y** to confirm. The default keeps personal notes private. To let approved agents search selected decisions, press **p**, enter `.` for the current repository and press **g** before review.

Use `cairn vault connect "$HOME/Notes/Work/Decisions"` for a read-only preview. Repeat with `--apply` to import the current selection. After `cairn sync`, press **x** on Overview or run `cairn vault review` to compare edits, keep both versions or relink a moved note. [Obsidian setup and recovery](providers/obsidian.md) covers scope, agent access, refresh and disconnect.

## Share a memory

Press **Enter** on a memory to check what will come back if you restore only `.cairn`. Each source has its own status, even when two sources contain the same text.

| Status | What it means |
| --- | --- |
| No copy in .cairn | The library has no entry for this memory ID. Use **s** to share it if you want it on another machine. |
| Matches .cairn | The portable copy matches this revision, including its content and scope. |
| Differs from .cairn | At least one version has changed. Compare both before sharing. |
| Cannot verify .cairn copy | Check the manifest, file and read permissions. Your private note is still available. |

This check reads the selected library on disk. It cannot tell whether Git or another tool has synced it.

In **Memories**, choose one note, press **s** and pick a destination. Select **.cairn** for a portable, inactive copy. Choose **Obsidian** to [publish one Markdown note](providers/obsidian.md#publish-a-memory) in a connected folder. Use `cairn vault publish ID` for a CLI preview and repeat with `--apply` to publish. Choose a provider to turn a copy into **active guidance**. Confirm the repository directory if the project is unbound. Check the scope, path and diff, then press **y** to write or **Esc** to cancel.

| Provider | Project file | Personal file under home |
| --- | --- | --- |
| Claude Code | `.claude/rules/cairn.md` | `.claude/rules/cairn.md` |
| Codex | `AGENTS.md` | `.codex/AGENTS.md` |
| Cursor | `.cursor/rules/cairn.mdc` | Unsupported |
| Kiro v3 | `.kiro/steering/cairn.md` | `.kiro/steering/cairn-personal.md` |
| Antigravity | `.agents/rules/cairn.md` | `.gemini/config/rules/cairn.md` |

Other tools may also read project `AGENTS.md`. Cursor's rule requests always-on attachment. Check activation in your client. Cairn refuses directory-specific notes and incompatible target restrictions. Personal Claude and Codex writes require their default profile paths.

Cairn keeps the private original inactive and never writes to a generated memory store. It backs up changed files and preserves unrelated text. Sharing again updates the marked block. If you edit that block in the provider or change a file during review, Cairn stops. Changes in Cairn only reach providers when you repeat the share action.

## Bring in existing memories

On first launch, choose your providers and press **Enter**. From Overview, press **/** and search for a phrase from a Claude topic. The list covers personal and project notes.

| Provider | First import | If a note is missing |
| --- | --- | --- |
| Claude Code | Enable Claude for automatic project topics, including topics missing from the index. | Check **Settings → Providers**, then press **r** on Overview. For a custom directory, use **m** on the Claude row in Providers. |
| Codex | Use **f** on the Codex row to import a reviewed Markdown excerpt. | Save the excerpt outside the generated memory directories. Detecting Codex does not import its summary or chat history. |
| Cursor | Choose a project with **p** before opening a reviewed Markdown file. | Check the project name. Personal Cursor notes are unsupported. |
| Kiro | Select a reviewed Markdown file with **f**. | Internal memory and JSONL exports are unsupported. |
| Antigravity | Select a reviewed Markdown file with **f**. | Look for approved rules and skills from `/learn` under configuration, separate from private notes. |

### Review a file or select specific topics

1. Press **i** from Overview. Cairn checks installed commands and known paths without reading note contents. Use **p** to choose a project or return to personal scope.
2. Highlight Claude and press **m** to find its project topics. Check or edit the proposed directory before pressing **Enter**. For any provider, **f** opens a reviewed Markdown file by absolute path or `~/` path. Cursor requires a project.
3. Narrow terminals show just the filename in memory scan results. Press **Enter** to inspect the path and contents and **Esc** to return. Select notes with **Space**, then press **r** to review the text and duplicate warnings. Press **y** to save or **Esc** to cancel. Find saved notes in **Memories**. They stay private and inactive, outside the portable library.

For instructions, rules and skills, press **Enter** on a provider or select several with **Space** and press **s**. Confirm the scan with **y**, then open the results. Select items with **Space** and press **r** to review the portable import.

To check [supported sources](providers/detection.md) or list Claude topics from a shell, run these read-only commands from your repository.

```sh
cairn detect --repo . --project demo
cairn scan --from claude --memory --repo . --project demo
```

If a file cannot be read, check its location and read permissions, then reopen it with **f**. If Cairn reports a conflict, compare the existing note with the source before retrying. A repeated import of the same note saves nothing.

For scripts, use [`import --private`](#import-private-memories-from-a-script) to save to Memories. Plain `import` targets the portable library.

## Try it offline

```sh
cairn init
cairn memory add --project demo "Seed the test database before integration tests."
cairn memory search --project demo --json seed
cairn memory backup --project demo ./demo-backup
cairn memory restore --database ./restored.sqlite ./demo-backup
cairn memory list --database ./restored.sqlite --project demo
```

Without `--project`, list, search and backup select personal notes only. Use `memory show ID` to inspect a note, then `memory update --revision 1 ID "New text"` or `memory delete --revision 1 ID` with its current revision. IDs refer to a single record across scopes. Use `--json` before positional arguments for machine-readable output. Notes stay inactive.

See [storage and recovery](architecture/storage.md) for PostgreSQL, private paths, migration and conflict handling.

## Preferences that travel with you

```sh
cairn settings set theme heather
cairn settings set providers codex,claude
cairn settings get theme
cairn settings list --json
cairn settings reset theme
```

The first two commands update the portable `.cairn/settings.toml` like this one.

```toml
version = 1
theme = "heather"
providers = ["codex", "claude"]
```

Choose `auto`, `heather`, `ocean` or `plain`. The first provider appears first in the menu. A portable library cannot select a database or Git remote. Unsupported keys and versions stop settings changes. Saving rewrites the selected TOML file and backs up its previous contents locally.

The private profile at `~/.local/state/cairn/profile.toml` stores the library path, active project binding, database driver, SQLite path and optional PostgreSQL service name. For example, `cairn settings set project "demo=$HOME/src/demo"` remembers a repository for the app. Use `cairn settings reset project` for personal scope. Keep the profile, database and backups out of Git.

Cairn creates the library under `~/.cairn` automatically. For a different existing library, use Settings. A one-off `--root` overrides `CAIRN_ROOT`, the saved location and the default, in that order.

## Import private memories from a script

For one reviewed Markdown file, give Cairn its path and provider. No ID or repository is needed for a personal Codex note. Keep the excerpt outside generated memory directories.

```sh
cairn import --private --from codex --file review.md --dry-run --json
cairn import --private --from codex --file review.md --json
cairn memory search "review"
```

Use the same commands with `claude`, `kiro` or `antigravity`. Add `--project demo` for a project note. Cursor requires a project. To import selected Claude topics as a batch, replace the IDs with those from the scan.

```sh
cairn scan --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo --dry-run --json ID1 ID2
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo ID1 ID2
```

Private imports use the configured database, including a configured PostgreSQL server. Notes stay inactive. The dry run reads existing notes without initialising or upgrading the database. Each invocation reads the current source. JSON reports selected IDs, new, saved, unchanged and skipped counts, and possible duplicate IDs. It omits note text and file paths. The saved count is zero in a dry run.

Cairn skips matching content under a different ID in the same scope unless you add `--keep-duplicates`. It rejects a conflicting identity or changed source before saving the batch. Review the source and local version before retrying. An identical repeat saves nothing. If you edited only the private copy, reimporting the unchanged file stops and keeps your edit. [Compare a changed or deleted excerpt](#review-from-the-command-line) using its original provider, project and path. Use `memory push` separately to publish a portable copy.

## Import instructions, skills and reviewed notes

Run these from a project that has a `.claude/skills/` directory. Replace ID with a candidate from the scan.

```sh
cairn scan --from claude --repo . --project demo
cairn import --from claude --repo . --project demo --dry-run ID
cairn import --from claude --repo . --project demo ID
```

Scans include Claude guidance and rules. Use `--from codex` for AGENTS files and `.agents/skills/`. Add `--directory services/api` to inspect guidance at a nested working directory. Omit both project flags to select your home directory. Use `--file review.md` instead of a provider to bring in an explicitly reviewed note. Add `--project demo` to keep that note project-specific.

### Reviewing imports

A plain `cairn import` targets the portable library. Scan and dry run are read-only. A portable dry run shows text as quoted strings, while JSON mode lists planned paths. Review private content and scripts before importing. The credential check catches common patterns only. Cairn never runs the scripts or stages changes in Git. Divergent reimports require manual reconciliation. Existing skill directories must match the complete bundle, including executable bits. Check additions and removals before retrying. Original manifests are backed up under `~/.local/state/cairn/backups`.

See the [Claude topic workflow](providers/claude.md#cairn-reader) and [Codex excerpt workflow](providers/codex.md#cairn-reader) for memory import and limitations.

### Additional providers

```sh
cairn scan --from cursor --repo . --project demo
cairn scan --from kiro --repo . --project demo
cairn scan --from antigravity --client cli --repo . --project demo
```

Use the same options with `import` and one or more IDs. Kiro uses native skills by default. Add `--client cli-3.7.1+` for shared Kiro CLI roots. Use [`--agent NAME`](providers/kiro.md#check-a-custom-agent) to check a Kiro agent’s resource declarations without changing its configuration. Choose `--client app` for Antigravity App. Cursor requires a project. A reviewed note can use `--from cursor --file excerpt.md --project demo`. Unresolved controls stay restricted. These readers use synthetic fixtures and their output is excluded from cross-client rendering.

## Restore into a staging directory

Use a separate empty directory for each project or personal profile. Choose IDs from the inventory. Replace ID below with an instruction or skill ID.

```sh
cairn init
cairn inventory
stage=$(mktemp -d)
cairn diff --project demo --to codex --output "$stage" ID
cairn apply --project demo --to codex --output "$stage" ID
cairn diff --project demo --to codex --output "$stage" ID
```

For personal records omit `--project`. Use `--to claude` for the other direction. The final diff should be empty. Review the staged files before moving them to a client. Staging checks files in the selected directory only. Shared paths can expose a skill or guidance to multiple clients.

`init` creates the manifest if needed and rebuilds private metadata and checksums from the library. Rerun it to refresh that snapshot after changes. Inventory, diff and apply use the library directly. Use the explicit transfer commands below to exchange a database note. A note cannot become guidance through apply.

Existing different files, unsupported activation and scope changes stop the entire selection. Use a fresh staging directory to compare both versions. Claude path rules stay Claude-only. Explicit-only skill invocation is translated for the two tested layouts. [Provider evidence](providers/README.md) tracks live client checks.

A memory backup contains notes only. Restore checks the complete batch before saving. It rejects links, invalid text and note paths outside their declared personal or project notes directory. Use `init` and selective `memory pull` for a library containing both notes and skills.

### Edit a reviewed note locally

Select an inactive note ID from `cairn inventory`. Use the revision shown by `memory show` in place of 1 below.

```sh
cairn memory pull ID
cairn memory show ID
cairn memory update --revision 1 ID "Use the local database for integration tests."
cairn memory push --dry-run ID
cairn memory push ID
```

Pull copies one reviewed note into your database. Push writes one selected note to the library, including a new note from `memory add`. Both accept `--root`. These commands never contact a Git remote. Repeat transfers keep the same ID and scope. A changed destination, deletion or conflicting edit stops the transfer. Keep both versions and compare them before retrying. Private comparison hashes stay in your database. A note always remains inactive.

### Native staging limits

| Provider | Target flags | Staged output |
| --- | --- | --- |
| Claude Code | `--to claude` | Guidance, native path rules, compatible skill bundles |
| Codex | `--to codex` | Guidance and compatible skill bundles |
| Kiro | `--to kiro --client v3` | Native steering and skills only |
| Antigravity | `--to antigravity --client app` or `--client cli` | Original client and default locations only. Manual rules require App |
| Cursor | `--to cursor` | Project MDC rules and skills in `diff` only, pending client verification |

Use the same staging commands and replace the target flags as needed. The fixture suite checks file contents and rescans. Verify effective discovery in the target client before installation. The CLI skips unresolved references conservatively.
