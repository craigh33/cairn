# Look after your memories

[Documentation](../README.md) · [Task index](../usage.md)

Review earlier versions, correct a note or set an end date. Check the affected agents before changing what they can see.

## Browse and edit memories

From Overview, press **/**, type a phrase or project and press **Enter**. Each result shows its title, scope and sharing status. The preview below the list shows the selected source and revision. Press **t** to switch between one and two lines per result for this session. Press **g** to expand identical notes by source.

Press **Enter** to read a note. If the source details would fill the screen, Cairn opens at the note text. Press **Home** to see the sources. The line count excludes the source details. Press **Enter** again for actions.

In a list or an open note, **PgUp** and **PgDn** move a page. **Home** and **End** jump to the top and bottom.

Press **e** on a local result to edit it. Check the project or **Personal** heading, then press **Ctrl+S** to review the text and who can receive it. The original scope stays attached even if your default project differs. **Esc** returns from review to the editor. If the text has changed, pressing **Esc** in the editor offers **Keep editing** or **Discard**. Press **→** then **Enter** to discard the changes.

If the saved note falls outside your filter, press **Enter** on **View note** to read it and **Esc** to return to the filtered results. Press **c** to clear the filter and find the saved note in the full list.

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

## Edit a reviewed note locally

If the terminal editor would change the original formatting, such as expanding a tab in a Makefile recipe, Cairn leaves the note untouched. Use `cairn memory update` with the exact replacement text for a local note. For a module entry, preview `cairn module correct ALIAS/MODULE/ENTRY --text TEXT` and approve the private correction.

Choose an inactive note ID from `cairn inventory`. Replace `1` with the current revision from `show`.

```sh
cairn memory pull ID
cairn memory show ID
cairn memory update --revision 1 ID "Use the local database for integration tests."
cairn memory push --dry-run ID
```

After checking the preview, run `cairn memory push ID` to put this inactive note in the library. Pull and push accept `--root` and never contact a Git remote. A deletion or conflicting edit stops the transfer. [Compare both versions](refresh.md#review-a-memory-conflict) before retrying.

Push, pull and automatic refresh treat filenames that differ only in case or Unicode normalization as the same portable path. If two IDs claim one path, refresh reports the conflict and continues with unrelated notes. Rename one source file and reimport it with `--keep-duplicates` using the original provider and scope. Verify the new copy before retiring the old ID.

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

## Review library health

Choose **Library health** on Overview to check all projects and modules on this machine. Or run `cairn memory health --json` for counts without private text. The check uses local rules and the last available module snapshots. It does not merge notes or change who receives them.

* **Exact duplicates** have identical text, scope and restrictions.
* **Possible conflicts** include different values for the same preference in overlapping scopes. A personal default and a project override can both be intentional.
* **Stale memories** include source changes awaiting review and notes with a line such as `Review by: 2026-06-01` once that date arrives in UTC.

Choose **View comparison** to see the reason, sources, revisions and eligible agents. **Keep both** and **Dismiss** apply to those revisions on this machine. Find them under **Reviewed** to reopen them. To change a memory, open its individual entry and press **Enter** for actions.

## Retire a memory

Open one of your notes and press **Enter** for actions. Decide which copies to withdraw before deleting anything.

![Memory actions with separate options for Remove on this machine and Retire from my library.](../images/memory-actions.png)

- **Remove on this machine** deletes the local note and its private history. Original files and portable copies remain. You can no longer retire the deleted note by its ID on this machine.
- **Retire from my library** stops future startup delivery, recall and search on this machine. It removes the managed copy and records the retirement in `.cairn`. Choose this directly if you want to withdraw the portable copy.
- For a subscribed memory, use **Exclude**.

Review the confirmation and choose **Apply** or press **Esc** to go back.

Run `cairn memory retire ID` to check the revision, startup recipients, project recall and portable copy. Repeat with `--approve CODE` after review. Include `--clear-history` in both commands to clear this machine’s private revision history. You can also use that option after retirement.

Run `cairn sync` with the original library to retry an interrupted cleanup. If you switch to another copy of the library, Cairn keeps the retired memory hidden. It only removes a matching file on refresh if you have approved automatic copies to that library on this machine.

If you enabled [two-way Git sync](backup.md#sync-two-machines), the next sync can publish the retirement. Otherwise share the updated library as usual. Offline machines keep their copies until they receive and sync the updated library. Existing conversations, original agent files, Git history and old backups remain.

If an independent edit holds up a retirement in Git sync, use `cairn repo sync review --diff entry/ID`. Save the edit as a separate memory if you want to keep it, then [choose which version to keep](backup.md#sync-two-machines). Use `cairn conflicts` for edits already in your local library.
