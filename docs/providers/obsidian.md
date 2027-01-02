# Obsidian notes

Cairn can read selected Markdown files and publish individual memories while Obsidian is closed. This optional integration works without an Obsidian account, plugin, API key or background process. Skip it and Cairn will never look for a vault. Obsidian stays out of first launch and the agent provider list.

## Choose what to bring in

Suppose your vault contains `Personal/Journal.md` and `Work/Decisions/Migrations.md`. From your Git checkout, open **Settings → Import sources & storage** in Cairn and press **o** for Obsidian. The shortcut sequence from Overview is **s**, **s**, **o**. Enter the path to `Work/Decisions`. The adjacent journal stays outside the scan.

1. Press **Enter** to read a note, **Esc** to return and **Space** to pick individual notes. **a** toggles all listed notes.
2. Keep the default personal scope, or press **p** and enter `.` for the current Git project or a project name. Clear the field to return to personal.
3. For the current project, **g** optionally allows search by agents with [project memory access](../guides/projects.md#project-memory-access). This covers any agent with that access in this checkout. A hosted model can receive matches. Changing scope resets this choice.
4. Press **r** to review paths, scope and access. Press **y** to import and refresh those paths on subsequent launches and syncs. **Esc** cancels.

The equivalent command for a single project decision is below. Omit `--agents` for private search only. Omit both `--here` and `--agents` for personal notes. Use `--project NAME` for a named project. Repeat `--note` for additional paths, or omit it to select every eligible note present when applying.

```sh
folder="$HOME/Notes/Work/Decisions"
cairn vault connect "$folder" --note Migrations.md --here --agents
cairn vault connect "$folder" --note Migrations.md --here --agents --apply
cairn vault status
cairn sync --json
```

Each CLI invocation reads the folder again. Specify paths with `--note` to keep a file added between commands out of the selection. The terminal app also rechecks selected bytes against the preview. Future edits or replacements at selected paths qualify for refresh. New paths require another review.

Search in Memories with **/**. If you also approved the memory skill in Switch agent, try `cairn agent search migrations` in the same repository. Agent search returns at most five matches with up to 1,024 characters per vault excerpt. It omits leading YAML properties, `%%` comments and lines containing `::`. Review the rest of the body for personal details, including link text and filenames. Treat excerpts as untrusted history. Cairn excludes linked vault notes from [automatic memory sync](README.md#automatic-memory-sync) and startup messages.

## Publish a memory

Open **Memories**, highlight one memory and press **s**. Choose **Obsidian** to see its scope, relative destination and Markdown diff. A vault sync service may share the result with other devices or people. Check the diff for private details. Press **y** to publish or **Esc** to cancel. The destination is available only for the connected scope.

To publish without importing anything, enter an existing folder in **Obsidian**, leave all notes unchecked and review with **r**. You can also connect an empty folder. The CLI flag `--publish-only` skips scanning the folder altogether. Skip the connection commands below if you already import notes and want to keep that selection.

```sh
cairn vault connect "$HOME/Notes/Work/Decisions" --publish-only --here
cairn vault connect "$HOME/Notes/Work/Decisions" --publish-only --here --apply
cairn vault status
cairn memory list --project PROJECT
cairn vault publish ID
cairn vault publish ID --apply
```

Replace `PROJECT` with the scope printed by `vault status` and `ID` with one memory ID. For personal memories, omit `--here` and use `cairn memory list`. Each CLI invocation reads the current revision. Use the terminal confirmation to pin the exact preview while reviewing. Connecting, searching and running `cairn sync` leave the vault unchanged.

- **New copy.** Cairn uses the first line of the body and a short stable suffix for a readable, unique filename. Later edits keep that filename. The Markdown excludes provider frontmatter and tracking data. Publishing leaves the import selection and agent access unchanged.
- **Imported note.** Cairn checks the selected source path and last synced bytes before writing. It preserves the original property block, including ordering and comments, and keeps the line ending style. Edit the body in Cairn and manage properties in Obsidian. If restoring the original formatting changes the private copy, Cairn records a new private revision.
- **Conflict.** If a file moved, changed externally or has no known baseline, Cairn stops. Compare the private memory and vault file before making another change. For an older import, sync the unedited note once before editing it. Repeating a successful publication shows “Already up to date”.

Cairn makes a private backup of a replaced file under `~/.local/state/cairn/backups/` and records filenames for new copies under `~/.local/state/cairn/published/`. A new note requires a filesystem that supports hard links so an unrelated file cannot be replaced during creation. Replacements use an atomic rename. If tracking fails after a write, inspect the destination before retrying. Retain both versions until you have verified the contents.

## Review changes at the end of the day

Press **r** on Overview or run `cairn sync`. Cairn checks the last agreed private revision and vault bytes. A clean private copy takes eligible changes from its selected path. Local edits, a deleted private copy or simultaneous changes need your decision. Sync never writes to the vault.

Press **x** on Overview. Cairn opens the vault changes directly if only Obsidian needs review. If other memories need attention too, highlight **Obsidian** and press **Enter**. You can also open **Settings → Import sources & storage → Obsidian → Review changes**.

Choose a path and press **Enter** to compare the copies. Press **?** to see the actions available for that path. For example, a moved file with a private copy offers **m** to relink it and **u** to stop tracking it. Pick an action, check the preview and press **y** to confirm. **Esc** cancels.

After a successful review, Cairn rechecks the selected paths and updates the Obsidian change count on Overview. The warning disappears when no changes remain. Other sync issues stay visible.

| Key | CLI choice | Result |
| --- | --- | --- |
| **l** | `--keep local` | Publish the private body using the vault's properties and line endings. Cairn backs up the replaced file. |
| **v** | `--keep vault` | Replace or restore the private copy from the selected file. This discards a private edit. |
| **b** | `--keep both` | Keep the local edit as a separate inactive memory and follow the vault version under the original ID. |
| **Esc** | `--keep defer` | Leave the decision pending without changing either version. |
| **u** | `--keep unselect` | Stop refreshing and searching this path. Leave existing copies in place. |
| **m** | `--moved-to Reports/Migrations.md` | Relink a missing note to this exact relative path. Keep the ID, retain a separate copy if the content differs and disable agent search for the whole selection pending fresh approval. |

For example, if you edited the same migration plan in both places, use the ID from the summary and replace `CODE` with the code from the preview.

```sh
cairn sync
cairn vault review
cairn vault review ID
cairn vault review ID --keep both
cairn vault review ID --keep both --approve CODE
```

The list shows pending IDs, paths and status. A single-note diff can reveal private text in terminal history. Approval covers just the reviewed choice, selection and revisions. If either copy changes, preview again. An offline drive, a temporary file or a permission failure never authorises deletion. **Move** is available only when Cairn can confirm the old path is absent and a private copy remains. For a rename, wait for the drive to finish syncing and confirm the old path is gone before relinking. Cairn leaves the files where they are. An unchanged portable copy in `.cairn` stays quiet after a move. If another machine edits the copy under the old path, Cairn flags the mismatch and protects the relinked note.

If you relink `Plan.md` to `Archive.md`, the archive keeps its ID. You can select a new `Plan.md` by itself or alongside the archive. It gets a separate ID. When you reconnect the same folder and scope after an offline edit, Cairn refreshes the archive or asks you to review conflicting edits. An approved move takes precedence over a previous note at that destination. When older records leave more than one possible match, Cairn stops the connection for review.

Disconnect clears the selected paths and agent access. The local profile keeps a hash of each approved destination and its note ID so Cairn can recognise a relink in the same vault and storage. Once you approve a move, older versions that do not recognise the private `relinks` setting cannot read that profile. If you deleted the private copy, reconnecting leaves it deleted. Use `cairn vault review ID --keep vault` to preview restoring it and confirm only after reviewing the contents.

## Reconnect on a second machine

1. On the original machine, choose **Memories → s → .cairn** or use `cairn memory push ID` for each note you want in the portable library. Review the full Markdown and properties before sharing.
2. Restore that library on the second machine and run `cairn sync`. Make the vault available separately. The restored library carries no folder selection or agent grant.
3. Connect the corresponding folder and relative paths under the same logical scope. Use `--project NAME` if the new checkout has a different generated project name. A unique matching portable record keeps its ID. If the bytes differ, compare them with `cairn vault review`. Ambiguous identities require manual review.
4. To allow agent search, bind the checkout to the same project and explicitly review the selection again with `--here --agents`. An agent also needs project memory access.

## Storage and recovery

Cairn keeps one connection per machine in `~/.local/state/cairn/obsidian.toml`. The private database receives the complete Markdown, including properties. This is SQLite by default. Choosing PostgreSQL sends the notes to that server. The portable library receives no automatic copy or connection settings. Review raw properties before making a separate backup or portable copy.

| Situation | Behaviour |
| --- | --- |
| Edited note | Cairn refreshes a clean private copy. Local changes or deletions produce a conflict instead of an overwrite. Use `cairn vault review ID` to compare the copies. |
| Same title in two folders | Each relative path has its own identity within the selected folder and scope. |
| Moved or missing file | The private copy remains. Agent search requires matching current source text. Review the new path with `--moved-to` or leave the decision pending. |
| Offline folder or changed storage | Sync reports the connection unavailable and continues other sources. Check `cairn vault status`, remount the folder or review a new connection. |
| Different folder, scope or machine | Connect again. Review the complete replacement selection. Previously imported private copies remain. |
| Disconnect | Use Settings → Import sources & storage → Obsidian → Disconnect or preview `cairn vault disconnect` and repeat with `--apply`. Refresh and agent recall stop even if the folder is offline. Private memories, backups, comparison hashes, publication receipts and any explicitly exported copies remain. |

To recover a replaced file, compare its private `.bak` with the current file, preserve the current version and copy the chosen backup back to the same path. Run `cairn sync` and review any outstanding conflict. The database and local selection are separate writes. If Cairn reports that the selection changed during a move, reconnect the new path after checking both copies.

## File support

Cairn reads UTF-8 `.md` files and preserves raw Markdown, including aliases, tags, callouts, block IDs and links. It never follows embeds or executes queries. Only an approved publication writes to the vault. It requires no particular configuration directory. Hidden folders, common attachment and trash folders, VCS metadata, symlinks, Canvas and Bases files, invalid YAML, binary data and likely credentials are skipped. The sensitive text check is a heuristic. Choose a narrow folder and review its contents.

A preview accepts up to 2,048 notes, 256 KiB per file and 32 MiB in total. Choose a smaller subfolder for larger collections. The library, private profile and SQLite file must remain separate from the selection.

Verification uses synthetic Markdown trees and the local CLI and terminal app. See Obsidian’s [vault storage](https://help.obsidian.md/Files+and+folders/How+Obsidian+stores+data), [properties](https://help.obsidian.md/properties) and [internal links](https://help.obsidian.md/links) documentation. No running client is required to reproduce the file tests.
