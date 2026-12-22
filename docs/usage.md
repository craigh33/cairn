# Using Cairn

[First launch](#open-the-terminal-app) · [Daily use](#everyday-tasks) · [Import memories](#bring-in-existing-memories) · [Switch agents](#switch-agents) · [Automate](#switch-from-the-command-line) · [Restore](#restore-on-another-machine)

Cairn keeps a searchable history of decisions you want to reuse. Start with a phrase you remember, such as “additive migrations”. Once saved in Cairn, the decision stays searchable even if you remove the original agent.

## Choose an installation

Check `cairn --version`. This guide follows `main`. If you use 0.1.0, see the [versioned guide](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md). Install via [Homebrew](releases/homebrew.md#install) or [verify a manual download](releases/README.md#choose-a-download).

**Upgrading on this machine?** Leave your settings and library in place. [Back up the full database](architecture/storage.md#upgrades-and-concurrent-edits) before using the new version. A normal launch can upgrade the database. Back up the matching library too. Version 0.2.0 rejects schema 8 and v2 module manifests.

### Try a release candidate

Version 0.2.0 includes switching agents, handoffs and project preferences. To test upcoming changes, use a [release candidate](https://github.com/craigh33/cairn/releases). If you already use the stable formula, [switch channels](releases/homebrew.md#switch-channels) before installing the candidate.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
```

## Open the terminal app

1. On a new machine, [restore your trusted library](#restore-on-another-machine) first. Run `cairn` from any directory. With a saved provider list, [refresh starts immediately](#automatic-memory-sync).
2. If prompted, check the suggested providers. **Space** toggles each one. Press **c** to limit the highlighted agent before connecting. Leave all unchecked for a standalone library. **Enter** previews the supported directions. With no agents selected, it starts a standalone library.
3. Review [automatic sync to providers](#sync-to-your-providers). Press **y** to connect, **p** to import privately or **Esc** to go back without saving. The provider list lives in `~/.cairn/settings.toml`. Delivery approval stays on this machine.
4. For personal notes, leave the project blank. For a named project, press **p** on Overview, set the name and repository and confirm with **y**. Cairn remembers the choice on this machine.

Use the arrows or **j** and **k** to move, **Enter** to open, **?** for help and **q** to quit. **Esc** goes back or cancels a read or preview. Writes finish before Cairn accepts more input.

### What happens when you open Cairn

| Your starting point | First thing to try |
| --- | --- |
| New agents | Open **Memories**, press **a** and write a decision. Review with **Ctrl+S** and save with **y**. |
| Existing agents | Press **/** to find a decision, then **g** on Overview to [sync with your providers](#sync-to-your-providers). [Import missing notes](#bring-in-existing-memories) or press **a** to review skills and rules. |
| Existing Cairn setup | Cairn reuses your settings and refreshes supported sources. Press **r** to refresh again or **x** to [compare conflicts](#review-a-memory-conflict). |

**Private Memories** uses a local, unencrypted SQLite database by default. If you choose PostgreSQL, that server receives the notes. **Portable Library** is the `.cairn` folder containing settings, imported configuration and the notes you choose to put there. Enabling sync installs user-level startup hooks. [Git backup](backup.md) needs separate approval.

## Everyday tasks

| From Overview | What to do |
| --- | --- |
| Find a decision | Press **/** and enter a phrase, project, provider or ID. **Enter** shows the full note and its sources. |
| Edit one copy | In **Memories**, press **g** to expand identical notes, **e** to edit or **d** to delete. Review edits with **Ctrl+S** and confirm with **y**. |
| See what came from one tool | Press **i** for Providers, highlight a tool and press **n**. The saved count covers the current scope, excluding subdirectories. **Not scanned** refers to configuration. |
| Finish the day | Press **r** to refresh and **x** to review differences. [Save a handoff](#wrap-up-and-resume) for unfinished work. |
| Take a decision elsewhere | Press **s** on a note to [share a copy](#share-a-memory), or **w** on Overview to [switch agents](#switch-agents). |
| Reuse a habit | Press **v** to [find project rules](#project-preferences) in memories. For a rule you want in several projects, use **s** → **p** for [personal defaults](#personal-defaults). |
| Manage skills and rules | Press **a** to adopt configuration and **m** to [review destinations](#update-providers-from-cairn). |
| Connect an Obsidian folder | Press **s**, then **o** to [choose notes from a vault](#connect-an-optional-obsidian-folder). |
| Sync to providers | Press **g**. Check who receives your memories, use **Space** to change the selection, then **Enter** to review. |
| Filter delivery | Press **g**, highlight a selected agent and press **c** to choose projects, sources and notes. |
| Use the optional command | Under **g** → **c**, enable [recall and refresh](providers/command.md). Allow personal saves separately. |
| Follow shared memories | Press **u** for [Modules](#follow-a-shared-module). |
| Run in the background or move machines | Press **b** to [schedule refresh, export or back up](backup.md). |
| Change import sources | Press **s** on Overview for **Settings → Providers**. Toggle with **Space**, review with **Ctrl+S** and confirm with **y**. Saving refreshes memories. |

## Sync to your providers

On first launch, Cairn offers to send memories to the providers you just selected. On an existing installation or a restored machine, press **g** on Overview or in Providers. This works from any directory.

1. Choose who receives memories on **this machine**. Press **Space** to toggle. Each agent starts with all eligible notes across projects. To limit one, press **c**, open **Only projects**, select with **Space** and press **Enter**. Press **Esc** to return.
2. Press **Enter** to review the selection and count for each agent. **y** connects them and includes future matches. **Esc** goes back. Cairn saves all eligible local notes to your dotfiles, even those filtered out for an agent. Anyone with access to your dotfiles can read the copies. Hosted models may receive the notes sent to their clients.
3. Keep `cairn` on PATH. Check [hook support and trust](providers/README.md) in each client. In Codex, open `/hooks` and review the user hook. Start a fresh session. Older sessions keep the context they already have.
4. Reopen **Memories** or press **Enter** on a note to check delivery. **Source** identifies the original provider. **Private + .cairn** means the current revision also exists in your dotfiles. **Ready for** means the hook is configured and waiting. **Active in** means Cairn passed this revision to that provider's startup hook. A client can save or shorten long output and the model may ignore a memory.

Cairn copies eligible local notes into your dotfiles first, preserving project and source labels. Sync leaves project files, generated memories and Git history alone. Approval stays local. Cairn checks the private record and portable copy against the approved revision on every delivery. An edit clears the old delivery status. Deleting a private note stops future delivery from this database. A portable copy can still be restored on a new machine.

Cairn skips notes with directory or recipient restrictions, suspected secrets, conflicts, unsafe destinations and linked vault notes. A note in the list may therefore stay private. Use **g** → **c** for a narrower startup selection. Choose projects, sources or individual memories from the list. To type a future match, press **e**. Use a project label or `@personal`, a tool name or `alias/module` for a source, or the full ID from a memory’s details for an entry. Exclusions win. These choices also apply to future matches. Use [Switch agent](#switch-agents) for checkout-specific access.

If the private database is unreachable, approved hooks can use the last verified copy on this machine. Check the last sync on Overview. Disabling an agent or module and narrowing a filter work offline. Wider access requires a successful review with the database available. A deletion made elsewhere can reach this machine only after it reconnects.

### Automate delivery

Run `cairn sync` to refresh the library. You can save a filter before connecting an agent. The filter alone grants no access. Review the full list of destinations before applying it.

```sh
cairn filters antigravity --only-project garden --apply
cairn sync --to codex,antigravity
cairn sync --to codex,antigravity --apply
```

Cairn publishes eligible changes on refresh and when saving a memory. Future sessions use the latest synced copies. To stop, use **g** → **x** → **Enter** → **y** or `cairn sync --to none --apply`. Copies and disabled hook entries remain. You can remove the `cairn agent portable` entries in [your provider settings](providers/README.md). Removing a connected Claude also stops automatic topic import. A separate private import selection stays private. Project access has separate controls.

```sh
cairn filters codex --only-project @personal
cairn filters codex --only-project @personal --apply
cairn filters codex --json
cairn sync --json
```

A filter command replaces that agent's selection. Review the full set before adding `--apply`. Use `--clear --apply` to allow every eligible note again. For a regular refresh while Cairn is closed, see [background sync](backup.md).

### Your local module

Press **u** and open **local** to see your own notes. The list shows how many are in the database and how many are in `~/.cairn`. Your writable module uses the existing `entries` in `cairn.json`. Your files keep their paths and IDs.

Connecting agents automatically keeps eligible notes in your dotfiles. For dotfiles alone, press **u** → **l** and review the change. This stops delivery to any connected agents. Existing imports continue. Saving a note, opening Cairn or running a sync updates eligible copies. A private import stays private until you approve copying. Git backup is separate.

```sh
cairn module list --json
cairn sync --to local
cairn sync --to local --apply
```

## Follow a shared module

Press **u** → **a**, paste a trusted Git address and choose modules with **Space**. For each highlighted module, press **t** to pick recipients with **Space** and confirm with **Enter**. Press **s** to include its eligible skills. Use **f** for a branch, tag or commit. Skills start off. **Enter** previews the selected revision. Review the scope, recipients and v2 upgrade before confirming. A source can only supply notes to agents you already approved.

```sh
cairn source add example/team
cairn source add example/team --module build,style --to codex,claude
cairn source add example/team --module build,style --to codex,claude --approve CODE
cairn module list --json
cairn module disable team/style
```

Replace the example repository and identifiers with your own. Repeat a reviewed module change with its `--approve CODE`. A branch follows upstream. A tag or commit pins the selected revision. Repeating `source add` with one module and a different `--to`, `--project` or `--entry` selection changes that module only. Cairn keeps the saved project and entry filters when you omit them. Use `--project ''` or `--entry ''` to clear the corresponding filter. Omit `--to` for private search. Use a separate alias for another ref.

Downloaded content stays private. Only the [module references](architecture/manifest.md#subscriptions-in-v2) travel in the portable manifest. A restored machine waits for approval before fetching or delivering them. The next startup can use the last verified revision even if the Git host is offline.

- In **Modules**, **Space** disables or enables a selection. **p** pauses refresh while keeping approved content available. **r** reviews a rollback that also pauses updates. Cairn blocks rollback if it would move a private correction into another scope or lose its original entry. **d** removes a connection. If Cairn reports manual cleanup, check the agent’s skills directory for edited copies that are still active.
- In **Memories**, **e** records a private correction, **d** excludes the entry and **s** creates an independent local copy. Make a copy before removing a module if you want to keep a correction.
- For a pending change, open the module and review the base, local and upstream versions. **Enter** previews acceptance, **m** keeps your wording and **c** makes an independent copy. New entries, changed restrictions, removals and conflicts wait for review.
- To publish your own collection, see [module catalogues](architecture/catalogue.md). To move local notes and selected references to another machine, see [backup and export](backup.md).

## Automatic memory sync

Launch, **r** on Overview and `cairn sync` refresh the private database across projects. The project you select limits new notes and manual scans. You can still search all scopes from Overview.

| Source | What refreshes |
| --- | --- |
| Trusted `.cairn/cairn.json` | Inactive notes in the portable library |
| [Claude Code](providers/claude.md#learned-memory), when enabled | Local project topics, including files missing from the index. Each store gets a project label with a short digest. |
| Approved modules | Enabled, unpaused branches refresh into private snapshots. Pinned Git revisions stay fixed. |
| [Obsidian](#connect-an-optional-obsidian-folder), if connected | Only the paths you selected |
| [Codex](providers/codex.md), [Cursor](providers/cursor.md), [Kiro](providers/kiro.md) and [Antigravity](providers/antigravity.md) | Bring in reviewed Markdown excerpts manually. Generated stores, session histories and JSONL exports stay outside the scan. |

A changed source updates a clean copy. Portable changes require a newer revision. Missing files never delete notes. A private edit or deletion survives refresh when its source and location are unchanged.

**Moving `.cairn` while keeping your database?** Deleted notes stay deleted when the portable copy is unchanged. If it has changed, [review the conflict](#review-a-memory-conflict). Choose **Mine** to keep the deletion or **Incoming** to restore the note. A fresh database imports the portable copy normally.

If an older release already brought back a note, select it in **Memories**, press **d**, review the text and confirm with **y**. The portable file stays in place.

For scripts, `cairn sync --json` reports new, updated, unchanged and skipped inputs. Check `conflicts` for IDs and `vault_conflicts` for the Obsidian count. Help and detection leave memories alone.

## Bring in existing memories

Save just the decision in a separate Markdown file outside generated memory directories. Check for secrets and private paths. You can use an excerpt from [any supported agent](providers/README.md). Cursor requires a project.

**Manual imports copy the whole file.** Approved agents can search project copies, including comments and properties. For vault notes, [connect the vault](#connect-an-optional-obsidian-folder) to keep its sharing restrictions.

### Review a file or select specific topics

1. Press **i** on Overview. Check the scope with **p** and highlight the source provider.
2. Press **f**, enter an absolute path or a path starting with `~/`, then press **Enter**. For Claude Code topics in a project, press **m** on the Claude row instead and confirm the directory.
3. Press **Enter** to inspect the path, status, scope and text. **Esc** returns to the list. Use **/** to filter by filename, provider, scope or action. Start with nothing selected.
4. Select with **Space** and press **r** to review. Selections hidden by the filter still count. Cairn skips repeated text only when the scope and sharing restrictions match. Press **d** to include duplicates or toggle back.
5. Press **y** to confirm or **Esc** to revise. Cairn highlights the first saved note in **Memories**. An unchanged or fully skipped selection writes nothing. With provider sync enabled, eligible imports also go to your dotfiles and selected providers.

Cairn hides suspected secrets and blocks invalid topics. Fix or redact the original and press **s** in the results to rescan. This clears the selection and filter. For an unreadable file, check permissions and reopen it with **f**. Automatic refresh leaves manual excerpts alone.

### Review memories and skills together

1. Select notes as above and press **b** to return to Providers with your picks. Nothing has been saved.
2. Highlight a provider, press **s** and confirm with **y** to scan configuration. Select rules or skills with **Space**. Press **b** to collect another group or **r** to open **Review imports**. From Providers, **b** opens the same list.
3. **Enter** previews one group. Check the destination, scope and changes. Notes go to **Private Memories** and configuration to **Portable Library**. Press **d** to change the duplicate policy, **y** to confirm that group or **Esc** to go back.
4. Press **t** for totals by destination. Scroll with the arrows, **PgUp** or **PgDn**. **Esc** returns to the list. Once every group is complete or removed, press **Enter** on a completed row to open its destination.

If a group fails, correct the problem and press **Enter** to retry. The new outcome replaces the old one. A conflict leaves other new items pending. For a changed source, press **x** to remove the row. If other rows remain, press **Esc** to return to Providers. Scan again. Removing a completed row preserves its results and totals. Leaving Providers clears pending selections. Importing never installs a skill or pushes to Git.

## Switch agents

To connect several agents at once, [set up project memory](#set-up-several-agents). To bring over compatible skills as well, choose a single agent. Its default preview covers skills only.

1. Run `cairn` in the Git checkout. Press **/** to find the decision and note its project label.
2. On Overview, press **w** and choose the next agent. Enable it in **Settings → Providers** if needed. Press **p** to cycle to the project with your notes.
3. Press **m**, then **Enter**. Check the project, searchable note count, permissions and files. Press **y** to approve or **Esc** to cancel.
4. Start a new session in that checkout. Try `/cairn What did we decide about migrations?` in Antigravity or Claude Code, or `$cairn What did we decide about migrations?` in Codex. For Cursor and Kiro, [share a decision as guidance](#share-a-memory).

Automatic recall is experimental. A model can skip the search or overlook a preference even when its client received the startup instructions. To verify a decision, use the explicit prompt above or run `cairn agent search -- migrations` in the approved checkout.

Press **i** in Switch agent to check existing access and installed files, or run `cairn agent status` (add `--json` for scripts). Preview options start unchecked even if access is already approved. Check hook trust in the client.

| Switch agent | Command flag | What you approve |
| --- | --- | --- |
| Leave options unchecked | None | Compatible project skills and companions. Existing access stays in place. |
| **m** | `--with-memory` | Skills plus [project memory access](#project-memory-access). |
| **s** | `--on-start` | Skills, memory access and [session startup refresh](#wrap-up-and-resume). |
| **c** | `--capture` | All three plus prompt checks for [project preferences](#project-preferences). |

Cairn stores compatible skills and destination choices in `.cairn`. Review the [client support and verification notes](providers/switching.md) before relying on automatic discovery. For individual skills, use [Managed files](#update-providers-from-cairn).

### Set up several agents

Run `cairn` in the checkout and press **w**, then **a**. Check the project label. Use **p** to change it or **i** to inspect current access. Choose a level for each enabled agent with **Space**. Press **Enter** to review the files and [shared access](#project-memory-access), then **y** to approve or **Esc** to cancel.

| Level | Effect |
| --- | --- |
| Skip | Requests no changes for this agent. Existing approvals can still apply. |
| **m** Memory | Install the Cairn skill. Keep existing hook files. |
| **s** Startup | Add automatic refresh. Replace any Cairn prompt checks for this agent. |
| **c** Capture | Include startup and check prompts locally for suggested rules. Review them with **v**. |

For the same preview from the command line, name each agent and level. Repeat with `--apply` after checking the project. Use `--project NAME` to select another label.

```sh
cairn setup claude:capture codex:startup antigravity:memory
```

Memory access covers the checkout. Codex and Antigravity share a skill file. Other project skills stay untouched. If a custom hook blocks setup, choose `memory` for that agent and run `cairn sync` yourself. Check hook trust in each client and start a fresh session. Run `cairn agent status` to confirm the saved approvals.

### Project memory access

**Any process able to run Cairn in the approved checkout can search, add and correct eligible project notes, including future ones. It can read, replace or clear the handoff.** A hosted model may receive queries and results. Review the checkout and shell permissions before approval.

**Reconnecting after an upgrade?** Run `cairn agent status` in the checkout. Older approvals, a replacement checkout at the same path or a change of database can leave access off. Review the project in **Switch agent** and choose memory access again. Enable startup or capture separately for each agent that needs it. Your notes stay in their original database.

The `agent` commands exclude personal notes, subdirectory notes, restricted targets and detected secrets. Secret detection is best effort. These limits do not restrict other shell commands. Keep a trusted `cairn` on the agent’s PATH and grant permission to run it.

To revoke Switch agent access for all agents in this checkout, run `cairn agent disconnect` there. This revokes project startup and capture approvals too. Stop machine-wide sync separately with `cairn sync --to none --apply`. Notes, handoffs, preferences and installed files remain. Remove the Cairn hook entry to stop client launches. Check for edits and shared users before deleting the skill under `.agents/skills/cairn/` or `.claude/skills/cairn/`. Deleting the skill alone leaves CLI access enabled.

### Wrap up and resume

Enable **m** for both clients in the same checkout. Use **s** instead for automatic refresh. Review the hook in the client’s `/hooks` screen. Hooks run local commands with the client’s permissions. Codex requires explicit trust. If a custom hook prevents installation, keep **m** and run `cairn sync` yourself.

| Client | Finish work | Continue in a new session | Startup file |
| --- | --- | --- | --- |
| Antigravity | `/cairn wrap-up` | `/cairn resume` | `.agents/hooks.json` |
| Claude Code | `/cairn wrap-up` | `/cairn resume` | `.claude/settings.local.json` |
| Codex | `$cairn wrap-up` | `$cairn resume` | `.codex/hooks.json` |

Review progress, a decision and the next step before approving the wrap-up. Cairn saves one private line of up to 2,048 bytes per checkout and project, shared across branches. Check the branch and files before continuing. Keep lasting decisions as separate memories. Replace or clear the handoff when finished.

Startup refreshes the active project’s portable notes and enabled Claude topics. It can send approved preferences, a handoff notice and a search hint. This project hook leaves notes and handoffs for explicit requests. [Provider sync](#sync-to-your-providers) has its own user hook. Cairn reads no transcript. If you see **Cairn refresh incomplete**, run `cairn sync` for a full refresh and check **x** on Overview. Existing memories remain searchable.

### Project preferences

In [Switch agent](#switch-agents), enable capture (**c**) for the agent you’re teaching and startup (**s**) for each recipient. Choose **c** on both sides to teach either agent. Review each client’s hooks.

Try “When you open a PR for this project, include the test commands and their results.” Cairn saves a private suggestion. Open Cairn or press **r** on Overview to refresh the count.

1. Press **v**, select the suggestion and press **r** to choose recipients. Include the original agent if it should receive future corrections.
2. Toggle agents with **Space**, review with **Enter** and confirm with **y**. This replaces the recipient list. Hosted agents can receive the rule. Codex can treat it as a developer instruction.
3. Start a fresh session in the same checkout. Ask “Draft the PR description for this change.” [What the agent receives](providers/switching.md#project-preferences) depends on its startup settings.

**Correct a rule.** Try “Update my project preference to always list failed checks first in PR descriptions.” The original stays active until review.

1. Open **Project preferences** (**v**). Press **x** on either the original rule or the saved suggestion. Select the other.
2. Press **Enter** to compare, **↑↓** to scroll and **y** to confirm. **Esc** cancels. Cairn keeps the source and recipients and records who suggested the correction.

To edit directly, press **e** and approve recipients again. **d** removes a rule. Existing sessions can retain earlier text.

| Task | What to do |
| --- | --- |
| Use an existing memory | Press **v** on Overview. Cairn checks up to 128 project notes. On a **Found** row, use **g** to change sources, **Enter** to preview and **y** to save a suggestion. **d** hides this wording in the checkout. |
| Find a missing or hidden rule | In **Memories**, expand a group with **g** and press **v** on an unrestricted project note. Confirm with **y**. Later note edits leave the rule alone. |
| Set up a recipient | Enable agents in **Settings → Providers**. For **Startup off**, use **w** on Overview, select the agent and press **s**, **Enter**, **y**. Paused recipients stay approved until you replace the list. For a changed or missing hook, use **w** then **i** to inspect the files. Review commands in the agent’s `/hooks` screen. |
| Stop capture | Apply **s** in **Switch agent** to keep startup only. Re-enabling startup resumes delivery. |

Cairn checks short English requests locally. You can put a rule like “Always run tests” on the line after “Remember for this repo”. Use one rule per prompt, up to 320 bytes total. Detection is best effort. Keep sensitive details out. Your configured database (SQLite or PostgreSQL) stores up to 64 rules per checkout. Memory backups omit preferences. [Export a portable copy](#take-a-preference-to-another-machine) to reuse one elsewhere.

### Personal defaults

Open **Settings** (**s**) → **Personal defaults** (**p**). Press **a** to add a habit you want to reuse. No agent receives it yet.

In each checkout, enable startup in **Switch agent**. Open **Project preferences** (**v**) → **p**, select a default and press **r** to choose recipients. Use **x** for different wording here, **r** to return to the original or **f** to turn it off here. Editing the original clears all exceptions and approvals.

Project rules take priority within each agent’s 2 KiB startup limit. In **Personal defaults**, **Skipped for** names the affected agents. Press **Enter** for details, then **Esc** and **x** to shorten the rule here. Start a new session to try again. If defaults cannot load, check **Settings → Personal defaults**.

For scripts, preview `cairn preferences defaults add 'Always report test results.'` and repeat with `--approve CODE`. Find the ID with `cairn preferences defaults list`. Its optional `over_budget` field lists affected agents. Preview and confirm `cairn preferences defaults use ID codex` in each checkout.

### Switch from the command line

Run these commands from the Git checkout. Substitute an enabled destination (`antigravity`, `claude` or `codex`). Add `--project NAME` to select a restored project.

```sh
cairn sync
cairn switch codex --with-memory
```

Check the project, [permissions](#project-memory-access), skipped files and skill paths. Only after review, repeat with `--apply` and try a lookup.

```sh
cairn switch codex --with-memory --apply
cairn agent search -- migrations
```

The CLI recomputes the plan on each invocation. If setup stops after writing files, inspect the changes and preview again. After an upgrade, repeat the switch to review any skill updates. Agent search returns up to five matches as JSON.

### Automate routine tasks

Keep private text out of shell history, process listings and logs. Use the latest ID and revision for each operation. If anything changed, fetch the current version and review again.

| Task | Command |
| --- | --- |
| Save a project decision | `cairn agent remember -- 'Use additive migrations'` |
| Correct a search result | `cairn agent correct ID REVISION 'replacement'` |
| Check the current handoff | `cairn agent handoff` |
| Save the first handoff | `cairn agent wrap-up -- 0 'Migration drafted. Next run integration tests.'` |
| Replace or clear it | Use the current revision in place of `0`, or run `cairn agent clear-handoff REVISION`. |
| Review preferences | `cairn preferences list` shows recipients and a revision for the whole list. |
| Choose recipients | `cairn preferences approve ID REVISION codex,antigravity` requires startup access for both. |
| Replace an approved rule | `cairn preferences replace APPROVED_ID REVISION SUGGESTION_ID` retains the recipients. |
| Edit or remove a rule | `cairn preferences edit ID REVISION 'new wording'` or `cairn preferences remove ID REVISION` |

Any process with the same local access can use the preference commands. Protect the database and agent shell permissions.

### Try a Cursor decision in Antigravity

Enable both providers in a test checkout. Replace `demo` throughout if you already use that project name. Save “Use additive migrations so older clients can still read invoices.” in `~/decision.md` outside the checkout.

```sh
cairn import --private --from cursor --project demo --file "$HOME/decision.md" --dry-run
```

Check the count. Review the text in the file itself and confirm the project name before saving.

```sh
cairn import --private --from cursor --project demo --file "$HOME/decision.md"
cairn memory search --project demo migrations
cairn switch antigravity --project demo --with-memory
```

Expect one private note. Check the access grant and proposed `.agents/skills/cairn/SKILL.md`. If you approve, apply the switch and check that the agent can find the decision with `"source":"cursor"`.

```sh
cairn switch antigravity --project demo --with-memory --apply
cairn agent search -- migrations
```

Run `cairn agent disconnect` to revoke project access. Your private search still works.

### Switch from Claude Code to Codex

Refresh with **r**. If your named project has zero searchable notes, look for [Claude topics](providers/claude.md#learned-memory) under a label such as `demo-0144815a`. Verify the notes first if two checkouts share a memory directory.

Press **w**, choose Codex and press **p** to select the matching label. Enable **m** and check the project and count before approving. In scripts, pass the full suggested label to `--project`. Each label keeps its own notes, handoff and preferences. If the earlier label is missing, press **p** on Overview to restore the binding or preview with `--project` and that label. See the [separate Codex native import experiment](providers/codex.md#claude-code-memory-import).

### Use Antigravity

Enable Antigravity and [switch](#switch-agents) from the repository root. Open that root as the only workspace and check `/skills` and `/hooks`. Antigravity shares `.agents/skills/` with Codex. The CLI and App can both run `.agents/hooks.json`. Check the commands before sharing that file. Capture silently checks only the first model invocation with the required fields. [Signed-in verification is pending](providers/antigravity.md#project-memory-and-hooks).

## Review a memory conflict

Press **r** on Overview, then **x**. In **Needs review**, highlight the source and project. Press **Enter** for changed lines or **f** for full versions. **Base** is the last accepted source, **Mine** is your private note and **Incoming** is the current source. Older databases may have only the fingerprint of the base.

Return to the list with **Esc** and choose a decision.

| Key | Effect |
| --- | --- |
| **m** | Keep the private edit or deletion and acknowledge this source version. |
| **i** | Replace or restore the private note from the source. |
| **e** | Edit a merge and press **Ctrl+S** to review. |
| **Esc** | Defer without changing either copy. |

Confirm with **y** to update only the private database. When you start from Overview, Cairn refreshes the list and highlights the next item, including any pending Obsidian changes. Press **Enter** to inspect it. When the list is empty, Cairn returns to Overview.

If either version changed before you confirmed, reopen **x**. Check the original path, permissions and scope for unavailable or blocked sources. For a manual excerpt, reselect the original file with **i** then **f**. Use a different filename for an unrelated excerpt.

### Review from the command line

```sh
cairn conflicts
cairn conflicts KEY
cairn conflicts KEY --keep incoming
```

Use the key from the list. The list and `--json` omit private text and paths. Inspecting a key prints note text. Preview `--keep mine`, `--keep incoming`, `--keep defer` or `--merge merged.md`. To confirm a change, repeat the preview with `--approve CODE` using the code it returned.

For scripts, `cairn conflicts --report --json` returns only the pending count and sorted conflict keys. It leaves the library and sources unchanged. An empty report is `{"count":0,"keys":[]}`. Review a key separately with `cairn conflicts KEY`.

For a manual excerpt append `--from codex --file decision.md` to each command, substituting the original provider, path and `--project NAME` if applicable. For Obsidian, run `cairn vault review` separately.

## Share a memory

For automatic delivery, use **g** on Overview to [sync to your providers](#sync-to-your-providers). For one manual copy, highlight a note in **Memories** and press **s**.

| Destination | Result |
| --- | --- |
| **.cairn** | A portable, inactive note. Anyone with access to the library can read it. |
| **Obsidian** | A [Markdown note](providers/obsidian.md#publish-a-memory) in the connected folder. A vault sync service may share it further. |
| **e** then a provider | Explicitly export active instructions that can influence future sessions. |

Only project instruction export needs a repository directory. Check scope, activation, path and diff before pressing **y**. **Esc** cancels. Cairn backs up changes and updates only its marked block on subsequent shares. External edits to the block stop the write. Repeat sharing to send a later edit.

| Provider | Project guidance | Personal guidance under home |
| --- | --- | --- |
| Antigravity | `.agents/rules/cairn.md` | `.gemini/config/rules/cairn.md` |
| Claude Code | `.claude/rules/cairn.md` | `.claude/rules/cairn.md` |
| Codex | `AGENTS.md` | `.codex/AGENTS.md` |
| Cursor | `.cursor/rules/cairn.mdc` | Unsupported |
| Kiro v3 | `.kiro/steering/cairn.md` | `.kiro/steering/cairn-personal.md` |

Other clients may read project `AGENTS.md`. Cursor requests always-on attachment. Check activation in your client. Directory-specific notes and incompatible targets are excluded. Personal Claude and Codex writes require default profile paths.

### Restore on another machine

If you use 0.1.0, follow its [restore steps](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md#restore-on-another-machine). Switch agent requires a newer version.

1. Share each note you want to keep to **.cairn**. Press **Enter** on the note to check **Matches .cairn** for each source. Investigate missing, different or unverifiable copies before moving. This checks the local files only.
2. Restore the trusted `~/.cairn` directory on the new machine. Run `cairn` and use **/** to verify a decision. The original agent can be absent.
3. Press **g** to review the receiving providers on this machine. For separate checkout access, press **w** and select the project with **p** before granting access. Use **m** on Overview to review [managed files](#update-providers-from-cairn) and establish local approvals.

Portable settings, notes, rules, skills and selected preferences travel in `.cairn`. Handoffs, machine paths and approvals stay behind. Use a [separate backup](architecture/storage.md#transfer-and-recovery) for private notes. [Git backup](backup.md) needs separate approval.

### Take a preference to another machine

1. Press **v** on Overview. Select a saved project preference and press **b**. Check the wording and source for private details before confirming with **y**. Anyone with the file can read it.
2. [Restore your dotfiles](#restore-on-another-machine) and connect the matching project in **Switch agent**. Press **v** → **o** on Overview. Choose a copy with **Enter** and confirm with **y**. It returns as a private suggestion.
3. Press **r** to choose agents with startup enabled. Future edits stay local. To remove a portable copy, press **d** in **Portable preferences**. Local rules, other checkouts and Git history remain.

For scripts, preview `cairn preferences export ID REVISION`. Use `cairn preferences portable` to find a key for `cairn preferences restore KEY` or `cairn preferences revoke KEY`. Repeat each change with `--approve CODE` after review.

## Connect an optional Obsidian folder

Press **s** on Overview, then **o**. Choose a folder such as `~/Notes/Work/Decisions` and select notes with **Space**. Personal scope is the default. For agent search, press **p**, enter `.` for this checkout and enable **g**. Review paths and access with **r** and confirm with **y**.

The database receives complete Markdown, including properties. **x** on Overview includes [vault changes](providers/obsidian.md#review-changes-at-the-end-of-the-day). Choosing **Local** there can write to the vault. See [Obsidian setup and recovery](providers/obsidian.md) for CLI previews, publication and disconnect.

## Update providers from Cairn

1. Press **a** on Overview to **Adopt configuration** from personal files and the bound project or nearest Git repository. **n** shows discovery details. All files start selected. Inspect with **Enter**, toggle individual files with **Space** or press **s** for skills only. Check the selected count, review with **r** and save with **y**. Adoption records the source as the first destination.
2. Press **m** on Overview for **Managed files**. Edit plain guidance with **e**, **Ctrl+S** and **y**. For rules and skills, **Enter** shows the portable source. Preserve [activation conditions](providers/README.md#editing-conditional-rules) and bundle layout.
3. Press **d** to choose destinations. Toggle with **Space**, review with **Ctrl+S** and confirm with **y**. Clearing all destinations detaches the file and leaves existing copies in place. Disabling a provider pauses updates.
4. Press **r** on a file to review changes for its **entire scope**. Check shared paths, executable assets and skipped items before confirming with **y**. The first approval on a new machine records matching files locally.

Cairn can create new files after review. It skips incompatible rules, unsupported clients, external edits, removed managed files and existing files without a matching approval. Resolve differences and review again. See [provider compatibility](providers/README.md#moving-between-agents).

## Try it offline

Use a disposable profile with the default SQLite store and a fresh directory. These commands save a private note and verify a separate backup.

```sh
cairn memory add --project demo "Seed the test database before integration tests."
cairn memory search --project demo --json seed
cairn memory backup --project demo ./demo-backup
cairn memory restore --database ./restored.sqlite ./demo-backup
cairn memory list --database ./restored.sqlite --project demo
```

Without `--project`, list, search and backup select personal notes. Use `cairn memory show ID` for the current revision. [Restore](architecture/storage.md#transfer-and-recovery) validates the whole batch before writing. A note backup contains no skills or settings.

## Preferences that travel with you

`~/.cairn/settings.toml` contains the schema version, theme and ordered provider list. In **Settings**, press **Enter** to edit or **r** to reset. To choose another library, press **c** on Overview, enter its directory, select providers with **Space**, then **Ctrl+S** and **y**.

| Task | Command |
| --- | --- |
| See effective settings | `cairn settings list --json` |
| Set the theme | `cairn settings set theme heather` supports `auto`, `heather`, `ocean` or `plain`. |
| Replace the provider list | `cairn settings set providers kiro,cursor,antigravity` |
| Stop automatic provider delivery | `cairn sync --to none --apply` |
| Disable import sources | `cairn settings set providers none` writes an empty list. Version 0.1.0 rejects this setting. See [rollback guidance](architecture/storage.md#rolling-back). |
| Set the active project locally | `cairn settings set project "demo=$HOME/src/demo"` |
| Return to personal scope | `cairn settings reset project` |

The active project, library path and [database settings](architecture/storage.md) live in `~/.local/state/cairn/profile.toml`. Keep this profile, database and backups out of Git. Saving settings backs up the previous file. An explicit `--root` takes precedence over `CAIRN_ROOT`, then the saved path and finally `~/.cairn`.

## Import private memories from a script

Use `cairn --help` for syntax. Put flags before positional arguments. Bare `cairn` prints help outside an interactive terminal. Generate shell completions with `cairn completion bash`, `zsh`, `fish` or `powershell`.

Check a Markdown excerpt before saving it. When automatic sync is on, eligible imports become portable on refresh. This example uses a file containing “review”.

```sh
cairn import --private --from kiro --file review.md --report --json
cairn import --private --from kiro --file review.md --json
cairn memory search review
```

The report shows `id`, `kind`, `action` and `reason` in selection order. It omits paths and note text. Use `--dry-run --json` for counts and duplicate IDs. Neither preview creates or upgrades the database.

- **new** adds a private note. **unchanged** keeps the stored copy. If Cairn kept a private edit, skip reimporting that file.
- **duplicate** skips notes with the same text, scope and sharing restrictions. A vault-only note and a separate unrestricted excerpt stay distinct. Use `--keep-duplicates` to retain matching copies.
- **conflict** blocks the whole selection. The report succeeds so scripts can inspect the affected IDs. [Review the changes](#review-from-the-command-line) or omit those IDs before importing.

Use the same flags with another provider. Add `--project demo` for project notes. Cursor requires it. To select Claude topics as a batch, use IDs from a scan of the same directory.

```sh
cairn scan --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo --dry-run --json ID1 ID2
cairn import --private --from claude --memory-dir "$REVIEWED_DIRECTORY" --project demo ID1 ID2
```

Every import reads the source again. A stale or conflicting selection stops the batch.

## Import instructions, skills and reviewed notes

In **Providers**, press **Enter** on one source, or select several with **Space** and press **s**. Confirm the scan with **y**. For multiple providers, press **Enter** to open each result. Use **/** to filter by file, kind, provider, scope or estimated action. **Enter** explains blocked entries. Select with **Space** and press **r** to recalculate the full plan, including hidden items. Review the diff, press **Enter**, then **y** to write the portable library.

For scripts, run a scan at the project root and use the chosen skill’s ID in place of `ID`. Omit both project flags for personal files.

```sh
cairn scan --from kiro --repo . --project demo
cairn import --from kiro --repo . --project demo --report ID
cairn import --from kiro --repo . --project demo --dry-run ID
```

### Reviewing imports

Plain `cairn import` writes to `.cairn`. **Check scripts and private content yourself.** Credential detection catches common patterns only. Cairn never runs imported scripts or stages changes in Git.

- `--report` explains each action. `--dry-run` shows proposed text. Add `--json` for a structured report or a dry-run path list.
- Duplicate checks compare content, kind, scope and restrictions, including within a selection. A skill counts as one bundle with assets and executable bits. Press **d** in review or add `--keep-duplicates` to include copies.
- Resolve conflicts or deselect affected items and rescan. When satisfied, repeat the dry run without `--dry-run`. Cairn rechecks the source and library and backs up changed manifests locally.

### Additional providers

Use `cairn detect --repo . --project demo` to [check available sources](providers/detection.md). Keep the same provider and scope flags for `scan` and `import`. For an inactive portable note, start with `cairn scan --file review.md`.

| Provider | Scan options |
| --- | --- |
| Antigravity | `--from antigravity --client cli` or `--client app` |
| Claude Code | `--from claude` for configuration. Add `--memory` to locate project topics. |
| Codex | `--from codex` with optional `--directory services/api` |
| Cursor | `--from cursor --repo . --project demo` for project rules and skills |
| Kiro | `--from kiro` for native skills. Add `--client cli-3.7.1+` for shared CLI roots or [inspect a custom agent](providers/kiro.md#check-a-custom-agent). |

## Restore into a staging directory

In **Library**, select portable files with **Space**, press **r** and choose a destination and separate empty directory. Review the diff, then press **Enter** and **y**. The terminal uses Kiro v3 and Antigravity CLI. Cursor supports preview only.

For scripts, choose an inventory ID and preview first.

```sh
cairn inventory
stage=$(mktemp -d)
cairn diff --project demo --to kiro --client v3 --output "$stage" ID
```

Review the paths and activation policy. Repeat with `apply` in place of `diff`. The next diff should be empty. Existing differences, unsupported activation or changed scope stop the selection. Review the staged files before installing them. Shared paths can affect multiple clients.

`cairn init` creates a missing manifest and rebuilds private metadata and checksums. Inventory, diff and apply read the library directly. Applying a note cannot turn it into active guidance.

### Native staging limits

| Destination | Target flags | Supported output |
| --- | --- | --- |
| Antigravity | `--to antigravity --client app` or `--client cli` | Original client and default locations. Manual rules require App. |
| Claude Code | `--to claude` | Guidance, native path rules and compatible skills |
| Codex | `--to codex` | Guidance and compatible skills |
| Cursor | `--to cursor` | Project MDC rules and skills in `diff` only |
| Kiro | `--to kiro --client v3` | Native steering and skills |

Verify discovery and activation in the client. [Provider checks](providers/README.md) distinguish file tests from live client results.

### Edit a reviewed note locally

Choose an inactive note ID from `cairn inventory`. Replace `1` with the current revision from `show`.

```sh
cairn memory pull ID
cairn memory show ID
cairn memory update --revision 1 ID "Use the local database for integration tests."
cairn memory push --dry-run ID
```

After checking the preview, run `cairn memory push ID` to put this inactive note in the library. Pull and push accept `--root` and never contact a Git remote. A deletion or conflicting edit stops the transfer. [Compare both versions](#review-a-memory-conflict) before retrying.
