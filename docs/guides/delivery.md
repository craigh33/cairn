# Control startup delivery

[Documentation](../README.md) · [Task index](../usage.md)

After [saving your first note](README.md#save-your-first-note), decide whether to copy it once or keep sharing future changes. Anyone with access to your `.cairn` folder can read its copies. [Checkout access](projects.md#project-memory-access) and [instruction export](configuration.md#share-a-memory) are separate decisions.

| Goal | What goes into `.cairn` | Who receives notes at startup |
| --- | --- | --- |
| Keep a new note private with sync off | No copy | No one |
| [Copy one note](#copy-one-note) with sync off | The reviewed revision | No one |
| [Sync to .cairn only](#your-local-module) | All eligible local notes, including future changes | No one |
| [Connect agents](#preview-one-recipient) | All eligible local notes, including future changes | Each selected agent can receive matching notes |

[Subscribed modules](modules.md#follow-a-shared-module) keep their downloaded notes in private snapshots. Only their references and selections travel in the portable manifest. Delivery still requires local approval.

## Copy one note

With automatic sync off, start with [the cedar note](README.md#save-your-first-note). To follow the two-note example, add “Survey oaks in May.” to the `hill` project with `cairn memory add --project hill "Survey oaks in May."` in the same private profile.

In **Local → Memories**, highlight the cedar note and press **s**. Choose **.cairn** and press **Enter**. Review the path and diff. Press **Esc** to cancel or choose **Apply** to save the copy.

![The cedar note shows Private + .cairn. The oak survey in the hill project remains Private.](../images/portable-note.png)

Press **Enter** on the cedar note. **Matches .cairn** confirms the current revision is in both places. The oak note in this example has no copy. Copying a note does not set up Git backup or connect an agent.

### Check a later edit

Suppose you change Tuesday to Friday with automatic sync still off. The list now says **Private** for the new revision. Open the note to see whether an older copy exists.

![Memory details show the new Friday wording at revision 2 and Stored locally · Differs from .cairn.](../images/portable-revision.png)

**Differs from .cairn** means the two copies differ. Here, the file still says Tuesday. **No copy in .cairn** means there is no portable copy. To update the file, review **s** again from the list. To withdraw the note from the library, [retire it](memories.md#retire-a-memory). Removing the local note alone leaves the file in place.

## Preview one recipient

This walkthrough starts with sync off and no connected agents. Use the two notes in the first screenshot, before the later edit. The cedar note is already portable. The oak survey is private. Both are eligible for sync.

1. Press **g** on Overview. Check **Codex** with **Space** and leave the other boxes clear.
2. Highlight **Codex**, press **c** and open **Only entries**. Select the cedar note with **Space**.

   ![Only entries for Codex with the cedar note checked and the oak survey unchecked.](../images/recipient-filter.png)

3. Press **Enter** to finish the selection and **Esc** to return to the provider list. Press **Enter** to review. Compare the recipient count with the copy count.

Look for these lines in **Enable automatic memory sync?** Your ID will differ. The filter is still a draft in the terminal app. A separate CLI preview uses the last saved settings.

```text
Sync to codex
codex · Only entries 64608dd5-75f6-4169-ae28-16d1574c261b · 1 selected · 1 filtered out · Memory excluded 1
Active recipients get future matches in every session, across projects.
2 eligible memories · 1 to copy · 0 skipped
```

**Only the cedar note is selected for Codex. Both notes would be in `.cairn`.** The filter excludes the oak survey from Codex delivery. If the survey must stay out of `.cairn`, press **Esc** and leave automatic sync off. Otherwise, review the remaining destinations, hooks and future access before choosing **Apply**.

![Both notes now show Private + .cairn. Only the cedar note shows Ready for codex.](../images/ready-for-codex.png)

**Ready for codex** means the note is waiting. Check hook trust, start a fresh session and press **r** in **Agents**. Check the [delivery labels](#sync-to-your-providers) for that revision.

To stop all startup sharing, choose **Agents → Stop sharing**. Review **Stop delivery and new copies?** and select **Apply**. Existing files, imports, earlier sessions and separate checkout grants remain. [Review import settings separately](#automate-delivery).

## Sync to your providers

On first launch, open **Review sharing** to choose who should **Receive at startup** and what to **Import into Cairn**. On an existing installation or a restored machine, open **Agents → Manage sharing**. This works from any directory.

Press **r** on **Agents** to refresh connections and filters. If another session changes recipients while you are choosing, reopen **Manage sharing** and select any agent you want to reconnect. Review the entire list before applying. Clearing a connected recipient disconnects it. For an existing connection, finishing a filter change opens a separate review. **Esc** cancels that review.

On first launch, clearing Claude also turns off topic import unless you already chose an import setting. To send Claude Code topics only to Codex and Antigravity, select those two agents, leave Claude unchecked and tick **Import Claude Code topics** on the last row. Check the incoming count before connecting. Press **p** to review private import instead. Choose **Apply** on the private review to save without delivery.

1. Choose who receives memories on **this machine**. Press **Space** to toggle. Each agent starts with all eligible notes across projects. To limit one, press **c**, open **Only projects**, select with **Space** and press **Enter**. Press **Esc** to return.
2. Press **Enter** to review the selection and count for each agent. **y** connects them and includes future matches. **Esc** goes back. Cairn saves all eligible local notes to your dotfiles, even those filtered out for an agent. Anyone with access to your dotfiles can read the copies. Hosted models may receive the notes sent to their clients.
3. Keep `cairn` on PATH. Check [hook support and trust](../providers/README.md) in each client. In Codex, open `/hooks` and review the user hook. Start a fresh session. Older sessions keep the context they already have.
4. Reopen **Memories** or press **Enter** on a note to check delivery. **Source** identifies the original provider. **Private + .cairn** means the current revision also exists in your dotfiles. **Ready for** means the hook is configured and waiting. **Sent to** means Cairn passed this revision to that provider's startup hook. A client can save or shorten long output and the model may ignore a memory.

Cairn copies eligible local notes into your dotfiles first, preserving project and source labels. Provider sync leaves project files and generated memories alone. [Two-way Git sync](backup.md#sync-two-machines) can publish library changes if enabled separately. Approval stays local. Cairn checks the private record and portable copy against the approved revision on every delivery. An edit clears the old delivery status. Deleting a private note stops future delivery from this database. A portable copy can still be restored on a new machine.

Cairn skips notes with directory or recipient restrictions, suspected secrets, conflicts, unsafe destinations and linked vault notes. A note in the list may therefore stay private. Use **g** → **c** for a narrower startup selection. Choose projects, sources or individual memories from the list. To type a future match, press **e** on a filter row. On **All synced notes** or **Pause memory delivery**, use **Enter** to change the setting. Use a project label or `@personal`, a tool name or `alias/module` for a source, or the full ID from a memory’s details for an entry. Exclusions win. These choices also apply to future matches. Use [Switch agent](projects.md#switch-agents) for checkout-specific access.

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

Cairn publishes eligible changes on refresh and when saving a memory. Future sessions use the latest synced copies. Choose **Agents → Stop sharing** and review before applying. This stops startup delivery and new automatic copies for all agents. Your import settings, existing copies and inactive hooks remain. You can remove the `cairn agent portable` entries in [your provider settings](../providers/README.md).

To change imports as well, use **Manage sharing**. Clearing Claude turns off topic import by default. Check **Import Claude Code topics** before applying. In the CLI, preview `cairn sync --to none` and read the import line. If you want to keep importing Claude topics, specify `--claude-topics`. To stop both, specify `--claude-topics=false`. Repeat your chosen preview with `--apply`. Project access has separate controls.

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

Connecting agents keeps eligible local notes in your dotfiles. With sync off, choose **Local → Sharing → Sync to .cairn only** to keep copying all eligible current and future local notes without startup delivery. For a single note, [review a manual copy](#copy-one-note). **Agent access** applies across modules. Review changes to connected agents carefully. The command below stops delivery to existing recipients. Git backup and two-way Git sync each need separate approval.

```sh
cairn module list --json
cairn sync --to local
cairn sync --to local --apply
```

To stop automatic copies, [preview the import setting](#automate-delivery) with `cairn sync --to none` before adding `--apply`. Your existing copies stay in place. Cairn remembers the choice and opens your library the next time you start it.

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
