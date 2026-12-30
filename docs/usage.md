# Using Cairn

[First launch](#open-the-terminal-app) · [Daily use](#everyday-tasks) · [Import memories](#bring-in-existing-memories) · [Switch agents](#switch-agents) · [Automate](#switch-from-the-command-line) · [Restore](#restore-on-another-machine)

Cairn keeps a searchable history of decisions you want to reuse. Start with a phrase you remember, such as “additive migrations”. Once saved in Cairn, the decision stays searchable even if you remove the original agent.

## Choose an installation

Check `cairn --version`. This guide follows `main`. If you use 0.1.0, see the [versioned guide](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md). Install via [Homebrew](releases/homebrew.md#install) or [verify a manual download](releases/README.md#choose-a-download).

**Upgrading on this machine?** Leave your settings and library in place. [Back up the full database and matching library](architecture/storage.md#upgrades-and-concurrent-edits) before using the new version. A normal launch can upgrade the database to schema 12 for faster deletion checks. Earlier versions cannot open the upgraded database.

### Try a release candidate

To test upcoming changes, use a [release candidate](https://github.com/craigh33/cairn/releases). If you already use the stable formula, check `brew info craigh33/cairn/cairn-rc` before you [switch channels](releases/homebrew.md#switch-channels). The tap may still offer a candidate older than your installation.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
```

## Open the terminal app

1. On a new machine, [restore your trusted library](#restore-on-another-machine) first. Run `cairn` from any directory. With a saved provider list, [refresh starts immediately](#automatic-memory-sync).
2. If prompted, check the suggested providers. **Space** toggles each one. Press **c** to limit the highlighted agent before connecting. Leave all unchecked for a standalone library. **Enter** previews the supported directions. With no agents selected, it starts a standalone library.
3. Review [automatic sync to providers](#sync-to-your-providers). Choose **Apply** to connect, **Private** (or press **p**) to import without delivery or **Cancel** to go back. Cairn saves the provider list in `~/.cairn/settings.toml`. Delivery approval stays on this machine.
4. Leave the project blank for personal notes. **Settings → Project** sets a project for new memories and file imports. You can browse all projects from Overview.

Use **↑ ↓** to move, **Enter** to open a row and **Space** to check a box. **Esc** returns one step or cancels a preview. On confirmation screens, scroll with **↑ ↓**, choose with **← →** and press **Enter**. **Cancel** starts selected. **?** shows help and **q** quits.

### What happens when you open Cairn

Overview lists **Local** and each external module with its source. Opening a module shows its memories, skills and sharing settings. **All memories** searches across modules. **Agents** shows what each connected agent can receive.

**Private Memories** uses a local, unencrypted SQLite database by default. If you choose PostgreSQL, that server receives the notes. **Portable Library** is the `.cairn` folder containing settings, imported configuration and the notes you choose to put there. Enabling sync installs user-level startup hooks. [Git backup and two-way sync](backup.md) each need separate approval.

## Everyday tasks

| Task | From Overview |
| --- | --- |
| Save a decision | **Local → Memories → Add memory**. Write the note, press **Ctrl+S** to review sharing and choose **Apply**. If sharing changes during review, Cairn keeps your draft open and refreshes the delivery labels for saved memories. Press **Ctrl+S** to review again or **Esc** to discard the draft. |
| Find a note or skill | Press **/** and enter a phrase, project, source or recipient. |
| Edit or remove a note | Open the memory, then press **Enter** for actions. Choose **Remove on this machine** or [**Retire from my library**](#retire-a-memory). Expand identical sources before changing one copy. |
| Compare or restore a version | Open a memory in **Memories → Enter → History**. Choose an earlier version to compare or restore. |
| Check what Codex received | Open **Agents** and press **r** to refresh delivery. **Sent** counts current revisions returned by the startup hook. **Available** includes notes still waiting for a session. Open **Codex → Memories for Codex** for individual notes or **Excluded memories** for missing entries. |
| Change who receives memories | **Agents → Manage sharing** or press **g** on Overview. **Agents → Stop sharing** reviews stopping delivery to all agents. |
| Compare two agents | Open **Agents → Compare**. Choose **From** and **To**, then open a count to inspect the differences. |
| Recognise a clone or worktree | Open **Project recognition** in the checkout. [Choose its project](#recognise-a-project) before granting access. |
| Fix a broken project connection | In the affected checkout, open **Project connections** under **Needs attention**. Review the proposed repair or press **Esc** to leave it for later. |
| Check what originated in Codex | **Agents → Codex → Memories from Codex**. Generated stores stay private. Use a reviewed Markdown excerpt or the [optional command](providers/command.md). |
| Import skills or rules | **Local → Import files**. Select a provider, review the scan and choose the files to bring into Local. |
| Follow a shared collection | **Add source**. A single repository or folder can supply multiple modules. |
| Publish a shared memory | [Publish a module](#publish-a-module) and [share a pinned version](community.md#publish-your-own). |
| Refresh approved content | **Sync now**. Use **Settings → Memory conflicts** to resolve conflicting edits. |
| Set access or filters | **Agents →** choose an agent, then **Change access** or **Memory filters**. |
| Switch project agents | **Settings → Switch agent**. [Review project access](#switch-agents). |
| Leave work for another session | **Local → Branch handoff** in an approved checkout. [Review the current branch and next step](#wrap-up-and-resume). |
| Revisit a decision with another agent | **Local → Discussions**. [Read a private exchange and choose what to share](#private-project-discussions). |
| Export, back up or schedule | **Settings → Backup & automation**. [Choose a destination](backup.md). |
| Change import sources | **Settings → Import sources & storage**. Review the provider selection before saving. |

## Private project discussions

Open Cairn in a Git checkout. Choose **Local → Discussions → Import a discussion** to [paste a short exchange or review a Cairn export](thread-import.md). Select the turns you want and hide sensitive details before confirming. You can use [branch handoffs](#wrap-up-and-resume) without saving a discussion.

In **Local → Discussions**, press **/** to find a title or phrase in this project. **Enter** opens the discussion at the first match. Each message shows who spoke, the source and any parent or unresolved question. Press **Enter** to read the full message, then **Enter** for actions. **Read parent** follows a reply back to its source. **Esc** returns to the previous view. Use **Space** to select several turns.

- **Mark as open question** keeps a decision visible for follow-up. Choose **Resolve question** once you have an answer.
- **Review decision as memory** shows the exact turn, a link back to it and the effect of saving. Confirming saves that turn as a project memory and syncs it immediately if your settings allow it. Other turns stay private. If the save succeeds but sync fails, retry with `cairn sync`.
- **Export selected turns** makes an independent excerpt when you omit messages. It keeps the original turn IDs and removes links to missing parents. **Export whole discussion** preserves the original discussion ID and revision for recovery. Choose a new private JSON file outside repositories, agent profiles, the library and private state.
- **Redact selected turns** replaces text with a placeholder. **Delete whole discussion** removes it from search and invalidates pending reviews. [Earlier copies and database backups](architecture/storage.md#private-discussions) can retain text. Previously promoted memories have their own lifecycle.

Choose **Continue with an agent** and select the agent, format and follow-up question. **Review and copy** previews exactly which turns will go to the clipboard. Paste them into a fresh session yourself. Use **Paste answer** and **Review and save reply** to add the visible response under the last selected turn. [Terminal commands](thread-resume.md) are available if the clipboard is blocked. See the [client checks and limitations](providers/conversations.md).

If you delete and recreate the branch, review the copy or reply again even if the commit is unchanged.

### CLI equivalents

Run `cairn thread list` to find the ID. Supply searches and new titles on standard input. For changes, stop after the review to cancel or repeat with `--approve CODE` and the same input. Add `--json` for scripts.

```sh
cairn thread search
cairn thread show ID --turns 1-2,4
cairn thread open ID --turns 4
cairn thread resolve ID --turns 4
cairn thread promote ID --turns 2
cairn thread rename ID
cairn thread export ID --output "$HOME/discussion.json"
cairn thread redact ID --turns 3
cairn thread delete ID
```

## Review memory history

Open a single memory, press **Enter** and choose **History**. Expand grouped sources first. Versions appear newest first. Select a version and choose **Compare with** to see a diff. **Restore** previews the text and eligible recipients. **Esc** cancels. Applying creates a new version under the current permissions. Connected agents can receive it after sync in future sessions.

```sh
cairn memory history ID
cairn memory history ID --diff 1,3
cairn memory history ID --restore 1
cairn memory history ID --restore 1 --approve CODE
cairn memory history ID --clear
```

Use the version numbers shown for that memory. For a subscription, use `alias/module/entry` as the ID. Several private corrections can share a source revision. Restoring one creates another private correction and leaves the publisher’s files unchanged. Check startup delivery, **Explicit command recall** and **Project recall** before approving a restore. The optional command can still read approved notes when the startup hook is missing. A change to these routes requires a fresh review.

History remains in the private database until cleared or the local note is deleted. **Clear previous versions** keeps the current version. To confirm a CLI clear, repeat it with `--approve CODE` from its preview. Clearing history leaves source agreements, module rollback data, previous backups and existing conversations intact. Ordinary note exports contain the current version only. Upgrades preserve the available text and flag gaps in older history.

## Compare two agents

Open **Agents → Compare**. With Claude Code as **From** and Codex as **To**, Cairn starts with the memories available to Claude and the skills it can verify are installed for Claude. Choose **Reverse direction** to find items only Codex has. **Refresh** checks local state without syncing.

* **Shared** means both agents can receive the memory or both skill installations were verified. Open a memory to compare the current revision with the last one sent to each startup hook. **Ready** means the current revision is waiting for startup. Older receipts may lack a revision number. A delivery receipt cannot tell you whether the model used a memory.
* **Missing** includes disconnected agents, broken startup hooks and unverified installations. **Excluded** covers filters and sharing choices. **Incompatible** means Cairn cannot preserve a skill at that destination. An offline or incomplete inventory can omit items.
* Open a difference and press **Enter** when a review is offered. Check the proposed recipients before approving. Press **Esc** to keep existing access. To undo a sharing change, restore the previous filter or recipient selection and check a new session.

Run `cairn agent compare claude codex` for the same check. Add `--json` for counts, qualified IDs, source, project, revision and delivery details. Both formats omit memory text and private paths. Project and module names can still identify private work.

Open a module’s **Skills** to check which agents have the approved files. **Older copy** means an earlier installation is still in place. Check that Cairn can write its backup directory and run `cairn sync` again. **Blocked** means you should check the provider directory for local edits, permission changes or a conflicting skill name. Save any personal changes before moving the conflicting copy. A skill issue leaves startup memories available.

## Preview startup context

Open **Agents**, select a connected agent and choose **Startup context**. The first row shows the encoded response size. Open it for the per-memory breakdown. By default every eligible memory across projects is included. Set a byte limit or select memories in the order you want them considered first. Review the result before saving. **Clear limit and order** restores the default for that agent.

Use `cairn agent context codex` to preview without recording delivery. Try `cairn agent context codex --bytes 8000 --first ID,ID` with the IDs shown in the preview. Add `--apply` to save on this machine or use `--clear --apply` to reset. Add `--json` for IDs, revisions and byte counts without memory text.

Saving an online preview also removes deleted and superseded revisions from the offline copy for all agents. Deferred or filtered notes remain available to other eligible agents. A preview alone leaves the offline copy unchanged.

The count includes the client wrapper, escaping and newlines. After priorities, Cairn tries the remaining eligible memories in ID order. When a whole record will not fit, Cairn defers it and tries the next one. A deferred memory remains searchable with the same permissions. **Deferred** in a memory’s details refers to the last startup. The preview shows what would fit now.

Clients may shorten a response. [Codex](https://learn.chatgpt.com/docs/hooks#large-hook-output) defaults to about 2,500 visible tokens per hook and [Claude Code](https://code.claude.com/docs/en/hooks) may preview strings over 10,000 characters. Neither count maps directly to bytes.

## Sync to your providers

On first launch, choose who should **Receive at startup** and what to **Import into Cairn**. On an existing installation or a restored machine, open **Agents → Manage sharing**. This works from any directory.

Press **r** on **Agents** to refresh connections and filters. If another session changes recipients while you are choosing, reopen **Manage sharing** and select any agent you want to reconnect.

On first launch, clearing Claude also turns off topic import unless you already chose an import setting. To send Claude Code topics only to Codex and Antigravity, select those two agents, leave Claude unchecked and tick **Import Claude topics** on the last row. Check the incoming count before connecting. Press **p** to keep the import private instead.

1. Choose who receives memories on **this machine**. Press **Space** to toggle. Each agent starts with all eligible notes across projects. To limit one, press **c**, open **Only projects**, select with **Space** and press **Enter**. Press **Esc** to return.
2. Press **Enter** to review the selection and count for each agent. **y** connects them and includes future matches. **Esc** goes back. Cairn saves all eligible local notes to your dotfiles, even those filtered out for an agent. Anyone with access to your dotfiles can read the copies. Hosted models may receive the notes sent to their clients.
3. Keep `cairn` on PATH. Check [hook support and trust](providers/README.md) in each client. In Codex, open `/hooks` and review the user hook. Start a fresh session. Older sessions keep the context they already have.
4. Reopen **Memories** or press **Enter** on a note to check delivery. **Source** identifies the original provider. **Private + .cairn** means the current revision also exists in your dotfiles. **Ready for** means the hook is configured and waiting. **Sent to** means Cairn passed this revision to that provider's startup hook. A client can save or shorten long output and the model may ignore a memory.

Cairn copies eligible local notes into your dotfiles first, preserving project and source labels. Sync leaves project files, generated memories and Git history alone. Approval stays local. Cairn checks the private record and portable copy against the approved revision on every delivery. An edit clears the old delivery status. Deleting a private note stops future delivery from this database. A portable copy can still be restored on a new machine.

Cairn skips notes with directory or recipient restrictions, suspected secrets, conflicts, unsafe destinations and linked vault notes. A note in the list may therefore stay private. Use **g** → **c** for a narrower startup selection. Choose projects, sources or individual memories from the list. To type a future match, press **e**. Use a project label or `@personal`, a tool name or `alias/module` for a source, or the full ID from a memory’s details for an entry. Exclusions win. These choices also apply to future matches. Use [Switch agent](#switch-agents) for checkout-specific access.

If the private database is unreachable, approved hooks can use the last verified copy on this machine. Check the last sync on Overview. Disabling an agent or module and narrowing a filter work offline. Wider access requires a successful review with the database available. A deletion made elsewhere can reach this machine only after it reconnects.

If the checkout is unavailable, `cairn sync --to none --apply` can still stop an existing connection on this machine. Restoring the checkout keeps delivery off. Your filters and portable import settings stay unchanged. Reconnect after restoring the checkout.

If the SQLite file is missing or replaced, Cairn stops delivery and keeps the saved filters. Restore the original file to resume or review connections for the new database before changing filters. If you run `cairn sync --to none --apply` during the outage, you must reconnect after restoring the file. Your filters still apply.

### Automate delivery

Run `cairn sync` to refresh the library. You can save a filter before connecting an agent. The filter alone grants no access. Use `--only-project garden` to share just Garden or `--project garden` to exclude Garden. Review the full list of destinations before applying it.

```sh
cairn filters antigravity --only-project garden --apply
cairn sync --to codex,antigravity --claude-topics
cairn sync --to codex,antigravity --claude-topics --apply
```

Cairn publishes eligible changes on refresh and when saving a memory. Future sessions use the latest synced copies. Choose **Agents → Stop sharing** and review before applying. This stops startup delivery and new automatic copies for all agents. Your import settings, existing copies and inactive hooks remain. You can remove the `cairn agent portable` entries in [your provider settings](providers/README.md).

To change imports as well, use **Manage sharing**. Clearing Claude turns off topic import by default. Check **Import Claude topics** before applying. From the CLI, `cairn sync --to none --claude-topics=false --apply` stops both sharing and topic import. Project access has separate controls.

```sh
cairn filters codex --only-project @personal
cairn filters codex --only-project @personal --apply
cairn filters codex --json
cairn sync --json
```

Memory selectors replace that agent's previous memory selection. Review the full set before adding `--apply`. Use `--clear --apply` to allow every eligible note again. **Pending next refresh** means a matching topic still needs importing or publishing. Offline previews count approved copies only.

In **Agents → Codex → Memory filters**, choose **Pause memory delivery** to stop new startup deliveries and recall. Imports, portable copies, approved skills and other recipients continue. **Resume memory delivery** needs an online check. Existing sessions can retain earlier notes.

Cairn keeps older skill restrictions on upgrade. **Only skills** (`--only-skill`) replaces previous skill filters with the approved skills you select. **Exclude skills** (`--skill`) adds exclusions to the current selection. **All approved module skills** (`--clear-skills`) clears the skill filters. Every agent that reads a shared skill directory needs access. Review the affected readers before saving.

```sh
cairn filters codex --pause --apply
cairn filters codex --resume --apply
cairn filters codex --only-skill team/go-standards/check-migrations
cairn filters codex --only-skill team/go-standards/check-migrations --apply
cairn filters codex --clear-skills --apply
```

To refresh while Cairn is closed or repair a timer after a Homebrew upgrade, see [background sync](backup.md#opt-into-background-sync).

### Your local module

Open **Local → Memories**. The terminal shows active memories and the number of portable copies in `~/.cairn`. **Local → Archive** counts expired or held notes separately. The `cairn module list` total still includes archived notes. Each note shows its own copy status. The local module uses the existing `entries` in `cairn.json` and keeps their paths and IDs.

Connecting agents keeps eligible notes in your dotfiles. With sync off, choose **Local → Sharing → Sync to .cairn only** for a portable copy without agent access. **Agent access** applies across modules. Review changes to connected agents carefully. The command below stops delivery to existing recipients. Git backup and two-way Git sync each need separate approval.

```sh
cairn module list --json
cairn sync --to local
cairn sync --to local --apply
```

To stop automatic copies, run `cairn sync --to none --apply`. Your existing copies stay in place. Cairn remembers the choice and opens your library the next time you start it.

## Follow a shared module

Open **Add source** and enter a Git repository or local folder. Select modules with **Space**. New modules start private with skills off.

Press **Enter** on a module and open **Recipients**. Pick individual agents or choose **Use connected agents** to select the listed agents with memory delivery on. Choose **Done** to keep the selection for this module. Only agents approved on this machine can receive memories.

Changing **Branch, tag or commit** keeps your choices for module IDs still in the catalogue. Choose **Review selection** to check the revision, scope, recipients, skills and any manifest upgrade before applying.

```sh
cairn source add example/team
cairn source add example/team --module build,style --to codex,claude
cairn source add example/team --module build,style --to codex,claude --approve CODE
cairn module list --json
cairn module disable team/style
```

Replace the example repository and identifiers with your own. Repeat a reviewed module change with its `--approve CODE`. A branch follows upstream. A tag or commit pins the selected revision. Use a separate alias to keep two refs, or [update a pin](backup.md#review-a-checkouts-sources) to advance all its subscribed modules together.

When you repeat `source add`, each existing module keeps its recipients, skills setting, project and entry filters unless you specify a change. Use `--to ''` for private search or `--project ''` or `--entry ''` to clear the corresponding filter. Use `--skills=false` to keep only eligible memories. For a skills-only module or a pin that explicitly selects skill IDs, use `cairn module disable-skills ALIAS/MODULE`.

While paused, use `cairn module share team/style --to codex` to change recipients at the saved revision. Resume before selecting entries from another revision. Rolling back pauses refresh and preserves pending reviews. If you rolled back a pin, `cairn module list` shows both revisions. Preview `cairn module resume team/style` and approve it to return to the configured pin before advancing it.

Downloaded content stays private. Only the [module references](architecture/manifest.md#subscriptions-in-v2) travel in the portable manifest. A restored machine waits for approval before fetching or delivering them. The next startup can use the last verified revision even if the Git host is offline.

When a verified catalogue drops a module, Cairn withholds its memories from new sessions and removes unchanged managed skills. Check edited files manually. Review each removal in **Source & updates** or use `cairn module accept team/style/decision`. Use `cairn module keep team/style/decision` to keep sharing that memory. Skills cannot be kept this way. Use `cairn module remove team/style` to stop following the module.

If an update stops between saving a revision and approving its local copy, the affected module stays out of startup. Run `cairn sync` to retry. Cairn verifies the saved revision and keeps any restrictions you added while offline. Unchanged modules remain available.

To remove a recipient, open the module’s **Sharing** page, deselect the agent and choose **Review**. Use **Skills → Stop including skills** to withdraw managed skills while keeping memory delivery. Both changes work during a database outage without contacting the source. Existing sessions may keep earlier context. Check edited skill files manually. A shared skill directory requires approval from every reader.

If a skill shows **Name already in use**, check the [skill directories](architecture/catalogue.md#optional-skill-delivery) that share a reader. Cairn leaves existing copies in place and skips competing installations. Stop including skills from one module or move your personal copy, then run `cairn sync`. Approved memories continue to sync.

```sh
cairn module share team/style --to codex
cairn module share team/style --to none
cairn module disable-skills team/style
```

Each command previews a separate change. Repeat it with the displayed `--approve CODE` to save. Adding recipients requires the database. Removing recipients works offline. If Claude and Cursor share a skill and you keep only Cursor, Cairn removes the shared copy immediately. Run `cairn sync` when connected to install the approved copy for Cursor. To include skills again, reconnect to the source and choose **Skills → Review skills from source**.

By default, Cairn accepts compatible memory updates automatically. Choose **Review each memory revision** before **Review selection**, or add `--review-revisions` to both preview and approval with `source add` or `source review --fetch`. This choice stays on this machine. Changed memories remain searchable at the last accepted revision and are withheld from new sessions until you review them in **Source & updates**. Other approved memories continue to sync.

After upgrading, run `cairn sync` once with the private database available. Older offline copies lack module review information, so offline startup skips module memories until Cairn has checked them. Local memories remain available.

If a catalogue check fails while a revision awaits review, the memory stays withheld. Run `cairn module list` to see entries awaiting repair. After the author repairs the source, sync and review the revision again.

Change the policy for one module in **Source & updates** or preview `cairn module review-revisions team/style` or `cairn module auto-update team/style` and repeat with `--approve CODE`. Returning to automatic updates leaves existing changes pending. Skill approvals are separate.

On a new machine, open a module marked **review source** and choose **Source & updates → Review source**. Check the host and saved selection before fetching. For a local source, choose its folder on this machine. Review the revision and recipients before connecting. **Esc** cancels the review. Disabled modules stay off.

For a team's checkout, use **Local → Review sources** or `cairn source review --from .`. [Share and review pinned sources](backup.md#share-pins-in-a-team-pull-request) without replacing your own library.

```sh
cairn source review team/style
cairn source review team/style --fetch HOST_CODE
cairn source review team/style --fetch HOST_CODE --approve REVISION_CODE
```

Replace `team/style` with the key from `cairn module list`. Use the codes printed at each step. For a local source, add `--folder /absolute/path/to/catalogue` to both commands with `--fetch`. Only agents already [approved on this machine](#sync-to-your-providers) can receive the selected content.

- Open a module’s **Sharing** to review its recipients. Check the effect on approved skills before applying. **Skills** shows installations and lets you review changes from the source.
- Open **Source & updates** to inspect the revision, review pending changes, pause refresh, roll back, disable or remove a module. Pausing refresh keeps approved content available. Rolling back an accepted entry can leave a local snapshot that differs from the configured pin. Resume the module and review any changes before exporting that pin for sharing. Check for edited copies if Cairn reports manual cleanup.
- Open a module memory and press **Enter** for actions. Corrections stay on this machine and can reach approved agents. **Exclude** hides the entry from search and future sessions on this machine. **Copy to Local** creates an independent copy that survives removing the module.
- [Try a pinned example](community.md) or [publish your own catalogue](architecture/catalogue.md). To move local notes and selected references to another machine, see [backup and export](backup.md).

To undo an exclusion, open the module’s **Excluded entries**, choose **Include** for the entry and review the change. In the CLI, find its full ID with `cairn module list`, preview `cairn module include team/style/decision` and repeat with `--approve CODE`.

Cairn restores the saved memory and any private correction under the module’s current permissions and filters. If sync found a change or you previously rejected a new entry, open **Source & updates → Review** to resolve it before delivery or installation. An entry outside the current selection stays unavailable.

## Temporary memories

Open a Local memory, press **Enter** for actions and choose **Memory expiry**. Memories stay permanent until you choose an end time, a local release tag or a branch merge. Review the event, startup delivery, explicit command recall and any project recall before saving. Open **Local → Archive** to review expired or withheld memories. Select a new end condition to extend a note or **Make permanent** to remove it. Current access settings still apply. In restore and expiry previews, `--json` lists startup recipients in `eligible` and explicit recall in `command_recipients`. Empty lists are omitted.

```sh
cairn memory expiry ID --at 2030-04-01T09:00:00+01:00
cairn memory expiry ID --release v1.2.0
cairn memory expiry ID --branch feature --target main
cairn memory archive
cairn memory expiry ID --reactivate
```

Repeat the selected change with `--approve CODE` from the preview. Dates use the specified instant on every machine. Git events require a project and a reviewed local checkout. The tag must point to a commit. A merge requires the source branch to be an ancestor of the target, including fast-forward. A squash merge alone cannot establish that. Missing tags, deleted branches or rewritten history leave the event unresolved. A missing or replaced checkout withholds the memory until you review the binding. Startup never fetches Git objects.

Reviewing the same Git condition in a new checkout saves evidence on this machine only. The portable revision stays unchanged. If a newer synced revision shortens a deadline and there are no local edits, Cairn accepts the earlier date. Extending or removing the deadline requires review. To accept a changed tag, branch or permanent revision from another machine, review that same change here. Cairn keeps checkout approvals local. If both the text and expiry changed, publish the expiry separately with the original text. Sync and review that revision before sharing the text edit.

Once Cairn observes expiry, the memory leaves normal search, recall and startup on that machine. If a note expires while the list is open, its details show the expiry without offering actions. Open **Local → Archive** to review it. Restoring a backup retains the condition. Existing conversations, source files and previously exported copies stay in place.

## Automatic memory sync

Launch, **r** on Overview and `cairn sync` refresh the private database across projects. The project you select limits new notes and manual scans. You can still search all scopes from Overview.

| Source | What refreshes |
| --- | --- |
| Trusted `.cairn/cairn.json` | Inactive notes in the portable library |
| [Claude Code](providers/claude.md#learned-memory), when enabled | Local project topics, including files missing from the index. Each store gets a project label with a short digest. Moving the Claude profile preserves local deletions. Review changed copies with `cairn conflicts`. |
| Approved modules | Enabled, unpaused branches refresh into private snapshots. Pinned Git revisions stay fixed. |
| [Obsidian](#connect-an-optional-obsidian-folder), if connected | Only the paths you selected |
| [Codex](providers/codex.md), [Cursor](providers/cursor.md), [Kiro](providers/kiro.md) and [Antigravity](providers/antigravity.md) | Bring in reviewed Markdown excerpts manually. Generated stores, session histories and JSONL exports stay outside the scan. |

A changed source updates a clean copy. Portable changes require a newer revision. Missing files never delete notes. A private edit or deletion survives refresh when its source and location are unchanged.

**Moving `.cairn` while keeping your database?** Deleted notes stay deleted when the portable copy is unchanged. If it has changed, [review the conflict](#review-a-memory-conflict). Choose **Mine** to keep the deletion or **Incoming** to restore the note. A fresh database imports the portable copy normally.

If an older release already brought back a note, select it in **Memories**, press **d**, review the text and confirm with **y**. The portable file stays in place.

For scripts, `cairn sync --json` reports new, updated, unchanged and skipped inputs. Check `conflicts` for IDs and `vault_conflicts` for the Obsidian count. Help and detection leave memories alone.

## Review library health

Choose **Library health** on Overview to check all projects and modules on this machine. Or run `cairn memory health --json` for counts without private text. The check uses local rules and the last available module snapshots. It does not merge notes or change who receives them.

* **Exact duplicates** have identical text, scope and restrictions.
* **Possible conflicts** include different values for the same preference in overlapping scopes. A personal default and a project override can both be intentional.
* **Stale memories** include source changes awaiting review and notes with a line such as `Review by: 2026-06-01` once that date arrives in UTC.

Choose **View comparison** to see the reason, sources, revisions and eligible agents. **Keep both** and **Dismiss** apply to those revisions on this machine. Find them under **Reviewed** to reopen them. To change a memory, open its individual entry and press **Enter** for actions.

## Bring in existing memories

Save just the decision in a separate Markdown file outside generated memory directories. Check for secrets and private paths. You can use an excerpt from [any supported agent](providers/README.md). Cursor requires a project.

**Manual imports copy the whole file.** Approved agents can search project copies, including comments and properties. For vault notes, [connect the vault](#connect-an-optional-obsidian-folder) to keep its sharing restrictions.

### Review a file or select specific topics

Starting with an empty provider list? Press **i** on Overview for a standalone file. To import from a named provider, press **a** on Overview first, select the source with **Space** and review the setting with **Enter**. Then reopen **Import files**.

1. Open **Local → Import files**. With no providers selected, enter a Markdown path directly. Cairn records the source as **manual**. Otherwise check the scope with **p** and highlight the source provider.
2. On a provider row, press **f** to open the file prompt. Enter an absolute path or a path starting with `~/`, then press **Enter**. For Claude Code topics in a project, press **m** on the Claude row instead and confirm the directory.
3. Press **Enter** to inspect the path, status, scope and text. **Esc** returns to the list. Use **/** to filter by filename, provider, scope or action. Start with nothing selected.
4. Select with **Space** and press **r** to review. Selections hidden by the filter still count. Cairn skips repeated text only when the scope and sharing restrictions match. Press **d** to include duplicates or toggle back.
5. Press **y** to confirm or **Esc** to revise. Cairn highlights the first saved note in **Memories**. An unchanged or fully skipped selection writes nothing. With provider sync enabled, eligible imports also go to your dotfiles and selected providers.

To see the saved notes for one provider, highlight it in **Import files** and press **n**. Editing, sharing or deleting a note keeps that provider and scope selected. Open **All memories** to include connected modules.

Cairn hides suspected secrets and blocks invalid topics. Fix or redact the original and press **s** in the results to rescan. This clears the selection and filter. For an unreadable file, check permissions and reopen it with **f**. Automatic refresh leaves manual excerpts alone.

For a partial Claude Code scan, open **Scan details** to review skipped items. You can import the readable files. After fixing a problem, choose **Retry scan**. Cairn rechecks the selection and keeps only unchanged, eligible files selected. File scans run separately from memory sync.

### Review memories and skills together

Grouping requires a provider row. With no providers selected, use **r** to review the manual file on its own.

1. Select notes as above and press **b** to return to **Import files** with your picks. Nothing has been saved.
2. Highlight a provider or check several with **Space**. Press **Enter** and choose **Scan**. Select rules or skills with **Space**. Press **b** to collect another group or **r** to open **Review imports**. From **Import files**, **b** opens the same list.
3. **Enter** previews one group. Check the destination, scope and changes. Notes go to **Private Memories** and configuration to **Portable Library**. Press **d** to change the duplicate policy, **y** to confirm that group or **Esc** to go back.
4. Press **t** for totals by destination. Scroll with the arrows, **PgUp** or **PgDn**. **Esc** returns to the list. Once every group is complete or removed, press **Enter** on a completed row to open its destination.

If a group fails, correct the problem and press **Enter** to retry. The new outcome replaces the old one. A conflict leaves all new items and possible duplicates in that group pending. You can still approve other groups. For a changed source, press **x** to remove the row. If other rows remain, press **Esc** to return to **Import files**. Scan again. Removing a completed row preserves its results and totals. Leaving **Import files** clears pending selections. Importing never installs a skill or pushes to Git.

## Recognise a project

Run Cairn inside the Git checkout and open **Project recognition** on Overview. Open **Project details** to see how Cairn matched the checkout. This check works offline.

1. Choose **Use garden** for an existing project, or **Enter project name** to type a label. With a single unambiguous remote, the review shows when Cairn will save the project name and a remote fingerprint in `.cairn`. The next clone or worktree can suggest the same project after you restore your library.
2. Check the owner and repository before accepting a suggestion. SSH and HTTPS addresses can match. Missing remotes, multiple remotes and conflicting matches need a manual choice. Choose **Keep separate** for a distinct local project or **Skip suggestions** for this checkout.
3. Press **Enter** to review. Choose **Apply** to confirm or press **Esc** to cancel. Open [Switch agent](#switch-agents) separately to grant access. A match carries no permissions, hooks or handoffs from another checkout. All-project provider sync remains independent.

Once confirmed, the terminal uses this project for new memories and manual scans in this checkout. **Settings → Default project** still applies elsewhere. Press **p** on Overview to see the current choice.

Check the preview before changing projects. It lists any access, startup hooks, capture or session-end reminders that will pause or resume on this checkout. Use **Project recognition → Undo project choice** to remove the saved choice. The portable fingerprint stays available to other checkouts.

Upgrade every machine sharing a library to 0.5 before adding a portable project identity. Cairn 0.4 cannot read a manifest with the `projects` field. To downgrade, pause Git sync on all machines and back up the current library. Remove only the top-level `projects` field from `.cairn/cairn.json` in each copy, including the sync branch. Keep the entries, retirements and plugins. Use 0.4 to preview `cairn config export ./library-check --all` outside the library before resuming work.

From a shell, run `cairn project status` and then `cairn project bind` to review a suggestion, or `cairn project bind garden` to choose a name. The other actions are `cairn project separate`, `cairn project skip` and `cairn project undo`. Repeat the reviewed command with `--approve CODE` from its preview.

## Switch agents

To connect several agents at once, [set up project memory](#set-up-several-agents). To bring over compatible skills as well, choose a single agent. Its default preview covers skills only.

1. Run `cairn` in the Git checkout. Press **/** to find the decision and note its project label.
2. On Overview, press **w** and choose the next agent. Enable it in **Settings → Import sources & storage → Providers** if needed. Press **p** to cycle to the project with your notes.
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

### Repair a project connection

Open Cairn in the checkout. If a previously approved skill or hook is missing or has changed, open **Project connections** under **Needs attention** and choose **Review Codex repair** for Codex. Check the file changes and access level, then select **Apply**. Cairn leaves custom files in place. Review client trust in `/hooks` if a hook was restored and start a new session.

For a scriptable check, inspect `state` and each agent's `attention` in the status report. Use the code from the preview for the same checkout.

```sh
cairn agent status --json
cairn agent repair codex
cairn agent repair codex --approve CODE
```

Reopen **Switch agent** to review a previous project, a replacement checkout or changed storage. You may need to select an older custom project label once after upgrading. **Disconnect checkout** revokes project access for all agents there. It leaves files, private memories and machine-wide [provider sync](#sync-to-your-providers) in place.

### Project memory access

**Any process able to run Cairn in the approved checkout can search, add and correct eligible project notes, including future ones. It can read, replace or clear the handoff.** A hosted model may receive queries and results. Review the checkout and shell permissions before approval.

**Reconnecting after an upgrade?** Run `cairn agent status` in the checkout. Older approvals, a replacement checkout at the same path or a change of database can leave access off. Review the project in **Switch agent** and choose memory access again. Enable startup or capture separately for each agent that needs it. Your notes stay in their original database.

After reapproving the same project at the same path, open **Local → Branch handoff → Review earlier handoff** to read a summary saved before 0.6. Versions before 0.5 identified the checkout by path alone. Check the checkout and branch before saving a new handoff. Agents and startup hooks never receive the old summary automatically.

The `agent` commands exclude personal notes, subdirectory notes, restricted targets and detected secrets. Secret detection is best effort. These limits do not restrict other shell commands. Keep a trusted `cairn` on the agent’s PATH and grant permission to run it.

To revoke Switch agent access for all agents in this checkout, run `cairn agent disconnect` there. This revokes project access, startup and capture approvals across all earlier project labels for this checkout. Connecting again requires fresh approval. Review pending thread transfers and handoff changes again before applying them.

Stop machine-wide sync separately with `cairn sync --to none --apply`. Notes, handoffs, preferences and installed files remain. Remove the Cairn hook entry to stop client launches. Check for edits and shared users before deleting the skill under `.agents/skills/cairn/` or `.claude/skills/cairn/`. Deleting the skill alone leaves CLI access enabled.

### Wrap up and resume

Enable **m** for both clients in the same checkout. Use **s** instead for automatic refresh. Review the hook in the client’s `/hooks` screen. Hooks run local commands with the client’s permissions. Codex requires explicit trust. If a custom hook prevents installation, keep **m** and run `cairn sync` yourself.

| Client | Finish work | Continue in a new session | Startup file |
| --- | --- | --- | --- |
| Antigravity | `/cairn wrap-up` | `/cairn resume` | `.agents/hooks.json` |
| Claude Code | `/cairn wrap-up` | `/cairn resume` | `.claude/settings.local.json` |
| Codex | `$cairn wrap-up` | `$cairn resume` | `.codex/hooks.json` |

To wrap up directly in Cairn, open **Local → Branch handoff** in the approved checkout. You can also reach it from **Settings → Branch handoff**.

1. Check the branch and choose **Write a handoff**. Press **Enter** to edit each field and again to finish it. Only **Next step** is required. Keep the last decision, remaining work and next step to a combined 2,048 bytes, including labels.
2. Choose **Review and save**. Check the branch, commit and wording, then select **Apply**. **Esc** cancels the review. If the working tree changes, **Refresh branch** keeps the draft on the same branch for another review. Leaving the draft keeps any previous handoff.
3. Return to that checkout and branch to **View handoff**, **Replace handoff** or **Clear handoff**. Switching to a hotfix leaves your feature’s next step intact. A clone or linked worktree has its own access and handoffs.

Cairn saves a private summary, the base commit and a fingerprint of the working tree. If the handoff is stale, check the current files before resuming. Choose **Refresh branch** after switching branches.

A tracked symlink can point directly to a tracked regular file in the same checkout. Use a relative path such as `guide.md` or `../guide.md`. Cairn compares the link text without following it. Changing the link or the file requires a fresh review. If a link prevents comparison, check for missing files, absolute paths or links to other links.

Changes inside a Git submodule also require a fresh review. You can leave a deinitialized submodule empty. If Cairn cannot inspect a submodule, back up any local files in that directory. Repair the checkout or move those files to a safe location and leave the directory empty. Then refresh the branch.

If Git takes too long to identify the branch, Cairn retries once. If the final branch check times out after scanning files, Cairn stops the save or clear. Choose **Refresh branch** to review the latest files. Startup keeps its one-second limit and skips the handoff notice if it cannot verify the branch.

If the worktree check times out, Cairn retries once before saving or clearing a branch handoff. If the check still fails or exceeds the [inspection limits](architecture/storage.md#private-handoffs), you can read the saved summary. The terminal keeps your draft. Choose **Refresh branch** to check again, then review the draft before saving. In the CLI, run `cairn agent handoff` again and wait for a `review` value before making changes.

A detached HEAD, a renamed branch or missing Git metadata cannot identify an earlier branch’s handoff. Use **Review earlier handoff** to inspect a pre-upgrade summary separately. **Clear earlier handoff** removes that summary after confirmation and leaves branch handoffs alone. Keep lasting decisions as memories.

To opt in to a reminder after closing a Claude Code or Codex session, enable startup first. Preview `cairn handoff reminders claude on` or `cairn handoff reminders codex on`, then repeat with `--approve CODE`. Use `off` to stop reminders. Check hook trust in the client. **Needs attention → Branch handoff** lets you draft a summary or **Dismiss reminder**. If a handoff was saved but the reminder could not be cleared, choose **Dismiss reminder**. Closing a session never replaces an approved summary. For clients without a session-end hook, use the explicit wrap-up command or the menu.

Startup refreshes the active project’s portable notes and enabled Claude topics. It can send approved preferences, a handoff notice and a search hint. This project hook leaves notes and handoffs for explicit requests. [Provider sync](#sync-to-your-providers) has its own user hook. Cairn reads no transcript. If you see **Cairn refresh incomplete**, run `cairn sync` for a full refresh and check **x** on Overview. Existing memories remain searchable.

### Project preferences

In [Switch agent](#switch-agents), enable capture (**c**) for the agent you’re teaching and startup (**s**) for each recipient. Choose **c** on both sides to teach either agent. Review each client’s hooks.

Try “When you open a PR for this project, include the test commands and their results.” Cairn saves a private suggestion. Open Cairn or press **r** on Overview to refresh the count.

Cairn looks for a single standing instruction. It skips temporary requests such as “for this conversation only” and opt-outs such as “don’t save my prompt”. Capture uses English wording patterns and can miss other phrasing. In **Switch agent**, approve startup alone to stop checking that agent’s prompts in this checkout.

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
| Set up a recipient | Enable agents in **Settings → Import sources & storage → Providers**. For **Startup off**, use **w** on Overview, select the agent and press **s**, **Enter**, **y**. Paused recipients stay approved until you replace the list. For a changed or missing hook, use **w** then **i** to inspect the files. Review commands in the agent’s `/hooks` screen. |
| Stop capture | Apply **s** in **Switch agent** to keep startup only. Re-enabling startup resumes delivery. |

Cairn checks short English requests locally. You can put a rule like “Always run tests” on the line after “Remember for this repo”. Use one rule per prompt, up to 320 bytes total. Detection is best effort. Keep sensitive details out. Your configured database (SQLite or PostgreSQL) stores up to 64 rules per checkout. Memory backups omit preferences. [Export a portable copy](#take-a-preference-to-another-machine) to reuse one elsewhere.

### Team suggestions

Open the project checkout and enable project access in **Switch agent**. The author and recipient use the same project label. Open **Settings → Team suggestions**.

1. **Offer project items** lists supported [portable preferences](#take-a-preference-to-another-machine) and [imported project files](#update-providers-from-cairn). Press **Space** or **Enter** to toggle each item, then choose **Review selected items**. Choose a new or empty folder outside your library and provider directories. Check the wording before sharing the folder.
2. **Review a folder** reads a local copy. Use **Compare another folder** to see differences between sources with distinct folder names. Rules with the same scope and selectors appear together even when their filenames or selector order differ. Cairn keeps the chosen rule’s original wording and selector order. Choose a suggestion and preview the recipient. **Esc** leaves it pending. **Keep local** records your choice on this machine for that revision.
3. Approve one document for one enabled provider or save a preference for separate recipient review. A source change requires another review. Opening Cairn and running sync leave these suggestions alone.

| Offered item | Where it can go |
| --- | --- |
| Portable project preference | A private, inactive copy. Choose recipients in [Project preferences](#project-preferences). |
| Plain project `CLAUDE.md` or `AGENTS.md` | Claude Code or Codex when native checks preserve scope and fallback. Other tools can also read `AGENTS.md`. |
| Claude `.claude/rules/NAME.md` with project-relative `paths` selectors | Claude Code only, with exactly the same selectors. Codex cannot preserve them. |

The folder contains selected v1 entries in `cairn.json`, their Markdown and any selected `projects/PROJECT/preferences.toml` copies. Use plain Markdown outside hidden subdirectories, without imports, executable bits or extra frontmatter. Cairn skips personal defaults and reads no source settings, hooks, permissions, credentials or agent approvals. Check the text for private information yourself.

For scripts, preview each change and repeat it with `--approve CODE` after review. Substitute the keys from the matching list.

```sh
cairn team list
cairn team offer KEY OTHER_KEY --output ./design
cairn team list --from ./design --from ./writers
cairn team accept design/KEY --from ./design --from ./writers --to claude
cairn team keep writers/KEY --from ./writers
cairn team accept design/PREFERENCE_KEY --from ./design
cairn team remove .claude/rules/docs.md --to claude
```

**Remove from** works without the source folder. Enter the project-relative file path. Cairn only replaces or removes a file that still matches its local approval. Move an unmanaged file aside before accepting a suggestion. If you edited a previously accepted file, move it aside, then review and approve **Remove from** for the same path and provider to clear the previous approval. You can then review the new suggestion. For example, after moving an edited `CLAUDE.md`, preview `cairn team remove CLAUDE.md --to claude` and repeat it with the approval code. Remove a saved preference in **Project preferences**.

### Personal defaults

Open **Settings** (**s**) → **Personal defaults** (**p**). Press **a** to add a habit you want to reuse. No agent receives it yet.

In each checkout, enable startup in **Switch agent**. Open **Project preferences** (**v**) → **p**, select a default and press **r** to choose recipients. Use **x** for different wording here, **r** to return to the original or **f** to turn it off here. Editing the original clears all exceptions and approvals.

Project rules take priority within each agent’s 2 KiB startup limit. In **Personal defaults**, **Skipped for** names the affected agents. Press **Enter** for details, then **Esc** and **x** to shorten the rule here. You can shorten skipped defaults one at a time. The preview names agents that will still skip other defaults. Start a new session to try again. If defaults cannot load, check **Settings → Personal defaults**.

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
| Check the current handoff | `cairn agent handoff` returns a `review` value for the current checkout, branch, commit, revision, pending reminders and working tree when available. |
| Save or replace a handoff | `cairn agent wrap-up -- REVIEW 'Migration drafted. Next run integration tests.'` with that value. |
| Clear it | `cairn agent clear-handoff REVIEW`. On a branch, both commands require the complete review value. Update older scripts that pass a revision number. |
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

If either version or the private database changed before you confirmed, reopen **x**. Check the original path, permissions and scope for unavailable or blocked sources. For a manual excerpt, reselect the original file with **i** then **f**. Use a different filename for an unrelated excerpt.

### Review from the command line

```sh
cairn conflicts
cairn conflicts KEY
cairn conflicts KEY --keep incoming
```

Use the key from the list. The list and `--json` omit private text and paths. Inspecting a key prints note text. Preview `--keep mine`, `--keep incoming`, `--keep defer` or `--merge merged.md`. To confirm a change, repeat the preview with `--approve CODE` using the code it returned.

For scripts, `cairn conflicts --report --json` returns only the pending count and sorted conflict keys. It leaves the library and sources unchanged. An empty report is `{"count":0,"keys":[]}`. Review a key separately with `cairn conflicts KEY`.

For a manual excerpt append `--from codex --file decision.md` to each command, substituting the original provider, path and `--project NAME` if applicable. For Obsidian, run `cairn vault review` separately.

## Publish a module

1. From Overview, press **b** for **Backup & automation**, then **m** for **Export → Publish module**. **New config** creates a personal configuration instead.
2. Press **Space** to select individual local memories and complete skills. The heading shows the highlighted entry’s ID so you can tell similar titles apart. Nothing starts selected. Leave the list unchecked to start an empty module.
3. Press **Enter**. Give a local directory separate from your dotfiles, a module ID such as `onboarding` and an optional licence for the README example. Reuse an ID to update that module. Unselected entries already in it stay in place.
4. Review the files, scripts, sources and sharing rights. Check each **Remove file** line when replacing a skill. Press **Esc** to cancel or **y** to write locally. For a Git repository, review the diff and commit the module before trying the subscriber command. You decide who can read the repository and when to push. Anyone with access can read every file and the Git history.

The generated README example starts new subscriptions with no agents selected. Subscribers can [choose recipients per module](#follow-a-shared-module). To share an exact commit, [generate a pinned example](community.md#publish-your-own) after committing.

For Markdown files, edits or removals, see [catalogue commands](architecture/catalogue.md#publish-a-decision). With `cairn source init`, add `--licence "Internal use"` to review usage terms and include them in the README example printed after saving. Copy the example yourself if you want to publish it.

Removing a file leaves past commits and existing copies intact. To republish a removed skill, select its bundle again. Cairn can reuse empty directories and stops if other files remain.

## Share a memory

To let others subscribe, [start with one note](../examples/source/README.md) in a separate Git repository and [publish a reviewed version](community.md#publish-your-own).

For automatic delivery, use **g** on Overview to [sync to your providers](#sync-to-your-providers). For one manual copy, highlight a note in **Memories** and press **s**.

| Destination | Result |
| --- | --- |
| **.cairn** | A portable, inactive note. Anyone with access to the library can read it. |
| **Obsidian** | A [Markdown note](providers/obsidian.md#publish-a-memory) in the connected folder. A vault sync service may share it further. |
| **e** then a provider | Explicitly export active instructions that can influence future sessions. |

Only project instruction export needs a repository directory. Check scope, activation, path and diff before pressing **y**. **Esc** cancels. Cairn backs up changes and updates only the selected block. Repeat sharing to send a later edit. Ordinary sync leaves these files alone.

Cairn remembers each confirmed destination privately. A removed block, another machine’s update or an existing block with no local record needs a fresh review. If the block was edited by hand, check the comparison and resolve the edit in the provider file first. If the file was saved but tracking failed, repeat the export and confirm the matching block without rewriting it.

| Provider | Project guidance | Personal guidance under home |
| --- | --- | --- |
| Antigravity | `.agents/rules/cairn.md` | `.gemini/config/rules/cairn.md` |
| Claude Code | `.claude/rules/cairn.md` | `.claude/rules/cairn.md` |
| Codex | `AGENTS.md` | `.codex/AGENTS.md` |
| Cursor | `.cursor/rules/cairn.mdc` | Unsupported |
| Kiro v3 | `.kiro/steering/cairn.md` | `.kiro/steering/cairn-personal.md` |

Other clients may read project `AGENTS.md`. Cursor requests always-on attachment. Check activation in your client. Directory-specific notes and incompatible targets are excluded. Personal Claude and Codex writes require default profile paths.

### Retire a memory

**Remove on this machine** leaves the portable copy available elsewhere. **Retire from my library** stops future startup delivery, recall and search on this machine. It removes the managed copy and records the retirement in `.cairn`. For a subscribed memory, use **Exclude**.

Run `cairn memory retire ID` to check the revision, startup recipients, project recall and portable copy. Repeat with `--approve CODE` after review. Include `--clear-history` in both commands to clear this machine’s private revision history. You can also use that option after retirement.

Run `cairn sync` with the original library to retry an interrupted cleanup. If you switch to another copy of the library, Cairn keeps the retired memory hidden. It only removes a matching file on refresh if you have approved automatic copies to that library on this machine.

If you enabled [two-way Git sync](backup.md#sync-two-machines), the next sync can publish the retirement. Otherwise share the updated library as usual. Offline machines keep their copies until they receive and sync the updated library. Existing conversations, original agent files, Git history and old backups remain.

If an independent edit holds up a retirement in Git sync, use `cairn repo sync review --diff entry/ID`. Save the edit as a separate memory if you want to keep it, then [choose which version to keep](backup.md#sync-two-machines). Use `cairn conflicts` for edits already in your local library.

### Restore on another machine

If you use 0.1.0, follow its [restore steps](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md#restore-on-another-machine). Switch agent requires a newer version.

1. Share each note you want to keep to **.cairn**. Press **Enter** on the note to check **Matches .cairn** for each source. Investigate missing, different or unverifiable copies before moving. This checks the local files only.
2. Restore the trusted `~/.cairn` directory on the new machine. Run `cairn` and use **/** to verify a decision. The original agent can be absent.
3. Press **g** to review the receiving providers on this machine. For separate checkout access, press **w** and select the project with **p** before granting access. Use **m** on Overview to review [managed files](#update-providers-from-cairn) and establish local approvals.

Portable settings, notes, rules, skills and selected preferences travel in `.cairn`. Handoffs, machine paths and approvals stay behind. Use a [separate backup](architecture/storage.md#transfer-and-recovery) for private notes. [Git backup and two-way sync](backup.md) each need separate approval.

From Overview, press **b** for **Backup & automation**. Choose **g** for a direct Git branch or **h** for a [GitHub pull request](backup.md#review-a-backup-on-github). Saving the destination stays local. Press **u** to preview the branches and files. Confirm with **y** to publish or press **Esc** to cancel.

To recover from Git, set the same repository and branches on the new machine. If the backup uses a custom folder, repeat your original `cairn repo set` command with the same `--path` first.

Choose **Restore Git backup** and select **Working branch** or **Base branch**. Choose the base after a merge if the working branch was deleted. Enter a new or empty directory and check the repository, branch, commit and files. Press **y** to restore or **Esc** to cancel. If the branch moves, review it again. Your current library and agent approvals stay unchanged.

### Take a preference to another machine

1. Press **v** on Overview. Select a saved project preference and press **b**. Check the wording and source for private details before confirming with **y**. Anyone with the file can read it.
2. [Restore your dotfiles](#restore-on-another-machine) and connect the matching project in **Switch agent**. Press **v** → **o** on Overview. Choose a copy with **Enter** and confirm with **y**. It returns as a private suggestion.
3. Press **r** to choose agents with startup enabled. Future edits stay local. To remove a portable copy, press **d** in **Portable preferences**. Local rules, other checkouts and Git history remain.

[Full exports and one-way Git backups](backup.md) include these inactive copies. Two-way Git sync skips them.

For scripts, preview `cairn preferences export ID REVISION`. Use `cairn preferences portable` to find a key for `cairn preferences restore KEY` or `cairn preferences revoke KEY`. Repeat each change with `--approve CODE` after review.

## Connect an optional Obsidian folder

Press **s** on Overview, then **o**. Choose a folder such as `~/Notes/Work/Decisions` and select notes with **Space**. Personal scope is the default. For agent search, press **p**, enter `.` for this checkout and enable **g**. Review paths and access with **r** and confirm with **y**.

The database receives complete Markdown, including properties. **x** on Overview includes [vault changes](providers/obsidian.md#review-changes-at-the-end-of-the-day). Choosing **Local** there can write to the vault. See [Obsidian setup and recovery](providers/obsidian.md) for CLI previews, publication and disconnect.

When you move a note, [relink its missing path](providers/obsidian.md#review-changes-at-the-end-of-the-day) to keep its ID. You can then select a new note at the old path. Reconnecting the same vault preserves reviewed moves and leaves deleted copies pending until you choose to restore them.

## Update providers from Cairn

1. Press **a** on Overview to **Adopt configuration** from personal files and the bound project or nearest Git repository. **n** shows discovery details. All files start selected. Inspect with **Enter**, toggle individual files with **Space** or press **s** for skills only. Check the selected count, review with **r** and save with **y**. Adoption records the source as the first destination.
2. Press **m** on Overview for **Managed files**. Edit plain guidance with **e**, **Ctrl+S** and **y**. For rules and skills, **Enter** shows the portable source. Preserve [activation conditions](providers/README.md#editing-conditional-rules) and bundle layout.
3. Press **d** to choose destinations. Toggle with **Space**, review with **Ctrl+S** and confirm with **y**. Clearing all destinations detaches the file and leaves existing copies in place. Disabling a provider pauses updates.
4. Press **r** on a file to review changes for its **entire scope**. Check shared paths, executable assets and skipped items before confirming with **y**. The first approval on a new machine records matching files locally.

When upgrading from 0.4, check the project directory before approving files marked **0.4 copy**. Cairn records their fingerprints for this checkout and leaves those files unchanged. Press **r** again to review changes from the portable library. Cairn skips files you edited locally.

Cairn can create new files after review. It skips incompatible rules, unsupported clients, external edits, removed managed files and existing files without a matching approval. Resolve differences and review again. See [provider compatibility](providers/README.md#moving-between-agents).

## Try it offline

Use a disposable profile with the default SQLite store and a fresh directory. These commands save a private note and verify a separate backup.

Backup and restore stop if two notes resolve to the same file. If names differ only by case or Unicode spelling, choose a filesystem that keeps the original names distinct and make a fresh backup.

```sh
cairn memory add --project demo "Seed the test database before integration tests."
cairn memory search --project demo --json seed
cairn memory backup --project demo ./demo-backup
cairn memory restore --database ./restored.sqlite ./demo-backup
cairn memory list --database ./restored.sqlite --project demo
```

Without `--project`, list, search and backup select personal notes. Use `cairn memory show ID` for the current revision. [Restore](architecture/storage.md#transfer-and-recovery) validates the whole batch before writing. Restoring into a separate SQLite file leaves the active library’s agent approvals intact. A note backup contains no skills or settings.

Each backup covers one exact scope. For notes restricted to `docs`, run `cairn memory backup --project demo --directory docs ./docs-backup` separately. Check the reported note and retirement counts. Restoring preserves the directory restriction.

If the database records a local deletion or another note owns the same portable path, including case and Unicode variants across backups, Cairn rejects the whole restore. Inspect the backup in a new database with `cairn memory restore --driver sqlite --database ./review.sqlite ./demo-backup`, then run `cairn memory list --driver sqlite --database ./review.sqlite --project demo`.

## Preferences that travel with you

`~/.cairn/settings.toml` contains the schema version, theme, ordered provider list and optional `claude_topics` setting. Older settings import topics when Claude is in the provider list. An explicit import choice is independent of project access.

In **Settings**, press **Enter** to edit or **r** to reset. To choose another library, press **c** on Overview, enter its directory, select providers with **Space**, then **Ctrl+S** and **y**.

Resetting **Providers** pauses project access. On a machine with previous checkout approvals, connecting agents for startup sync or importing privately keeps that access paused. To resume it, explicitly select the project providers in **Settings**.

| Task | Command |
| --- | --- |
| See effective settings | `cairn settings list --json` |
| Set the theme | `cairn settings set theme heather` supports `auto`, `heather`, `ocean` or `plain`. |
| Replace the provider list | `cairn settings set providers kiro,cursor,antigravity` |
| Stop automatic provider delivery | `cairn sync --to none --apply` |
| Pause project access for all providers | `cairn settings set providers none` writes an empty list. An explicit Claude topic choice stays in effect. Version 0.1.0 rejects the empty list. See [rollback guidance](architecture/storage.md#rolling-back). |
| Stop both startup delivery and Claude topic import | `cairn sync --to none --claude-topics=false --apply` |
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
- A conflict blocks the selection. The report keeps each item’s action and marks new items and duplicates as `pending conflict review` in the reason. Resolve conflicts or deselect affected items and rescan. When satisfied, repeat the dry run without `--dry-run`. Cairn rechecks the source and library and backs up changed manifests locally.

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

If the terminal editor would change the original formatting, such as expanding a tab in a Makefile recipe, Cairn leaves the note untouched. Use `cairn memory update` with the exact replacement text for a local note. For a module entry, preview `cairn module correct ALIAS/MODULE/ENTRY --text TEXT` and approve the private correction.

Choose an inactive note ID from `cairn inventory`. Replace `1` with the current revision from `show`.

```sh
cairn memory pull ID
cairn memory show ID
cairn memory update --revision 1 ID "Use the local database for integration tests."
cairn memory push --dry-run ID
```

After checking the preview, run `cairn memory push ID` to put this inactive note in the library. Pull and push accept `--root` and never contact a Git remote. A deletion or conflicting edit stops the transfer. [Compare both versions](#review-a-memory-conflict) before retrying.

Push, pull and automatic refresh treat filenames that differ only in case or Unicode normalization as the same portable path. If two IDs claim one path, refresh reports the conflict and continues with unrelated notes. Rename one source file and reimport it with `--keep-duplicates` using the original provider and scope. Verify the new copy before retiring the old ID.
