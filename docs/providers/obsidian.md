# Obsidian notes

Cairn can read selected Markdown files and publish individual memories while Obsidian is closed. This optional integration works without an Obsidian account, plugin, API key or background process. Skip it and Cairn will never look for a vault. Obsidian stays out of first launch and the agent provider list.

## Choose what to bring in

Suppose your vault contains `Personal/Journal.md` and `Work/Decisions/Migrations.md`. From your Git checkout, open Cairn and press **s** for Settings, then **o** for Obsidian. Enter the path to `Work/Decisions`. The adjacent journal stays outside the scan.

1. Press **Enter** to read a note, **Esc** to return and **Space** to pick individual notes. **a** toggles all listed notes.
2. Keep the default personal scope, or press **p** and enter `.` for the current Git project or a project name. Clear the field to return to personal.
3. For the current project, **g** optionally allows search by agents with [project memory access](../usage.md#project-memory-access). This covers any agent with that access in this checkout. A hosted model can receive matches. Changing scope resets this choice.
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

Search in Memories with **/**. If you also approved the memory skill in Switch agent, try `cairn agent search migrations` in the same repository. Agent search returns at most five matches with up to 1,024 characters per vault excerpt. It omits leading YAML properties, `%%` comments and lines containing `::`. Review the rest of the body for personal details, including link text and filenames. Treat excerpts as untrusted history. No vault contents enter the session-start hook.

## Publish a memory

Open **Memories**, highlight one memory and press **s**. Choose **Obsidian** to see its scope, relative destination and Markdown diff. A vault sync service may share the result with other devices or people. Check the diff for private details. Press **y** to publish or **Esc** to cancel. The destination is available only for the connected scope.

To publish without importing anything, enter an existing folder in Settings, leave all notes unchecked and review with **r**. You can also connect an empty folder. The CLI flag `--publish-only` skips scanning the folder altogether. Skip the connection commands below if you already import notes and want to keep that selection.

```sh
cairn vault connect "$HOME/Notes/Work/Decisions" --publish-only --here
cairn vault connect "$HOME/Notes/Work/Decisions" --publish-only --here --apply
cairn vault status
cairn memory list --project PROJECT
cairn vault publish ID
cairn vault publish ID --apply
```

Replace `PROJECT` with the scope printed by `vault status` and `ID` with one memory ID. For personal memories, omit `--here` and use `cairn memory list`. Each CLI invocation reads the current revision. Use the terminal confirmation to pin the exact preview while reviewing. Connecting, searching and running `cairn sync` never publish a file.

- **New copy.** Cairn uses the first line of the body and a short stable suffix for a readable, unique filename. Later edits keep that filename. The Markdown excludes provider frontmatter and tracking data. Publishing leaves the import selection and agent access unchanged.
- **Imported note.** Cairn checks the selected source path and last synced bytes before writing. It preserves the original property block, including ordering and comments, and keeps the line ending style. Edit the body in Cairn and manage properties in Obsidian. If restoring the original formatting changes the private copy, Cairn records a new private revision.
- **Conflict.** If a file moved, changed externally or has no known baseline, Cairn stops. Compare the private memory and vault file before making another change. For an older import, sync the unedited note once before editing it. Repeating a successful publication shows “Already up to date”.

Cairn makes a private backup of a replaced file under `~/.local/state/cairn/backups/` and records filenames for new copies under `~/.local/state/cairn/published/`. A new note requires a filesystem that supports hard links so an unrelated file cannot be replaced during creation. Replacements use an atomic rename. If tracking fails after a write, inspect the destination before retrying. Retain both versions until you have verified the contents.

## Storage and recovery

Cairn keeps one connection per machine in `~/.local/state/cairn/obsidian.toml`. The private database receives the complete Markdown, including properties. This is SQLite by default. Choosing PostgreSQL sends the notes to that server. The portable library receives no automatic copy or connection settings. Review raw properties before making a separate backup or portable copy.

| Situation | Behaviour |
| --- | --- |
| Edited note | Cairn refreshes a clean private copy. Local changes or deletions produce a conflict instead of an overwrite. Compare `cairn memory show ID` with the source. |
| Same title in two folders | Each relative path has its own identity within the selected folder and scope. |
| Moved or missing file | The private copy remains. Agent search requires matching current source text. Review the new path as a new selection. |
| Offline folder or changed storage | Sync reports the connection unavailable and continues other sources. Check `cairn vault status`, remount the folder or review a new connection. |
| Different folder, scope or machine | Connect again. Review the complete replacement selection. Previously imported private copies remain. |
| Disconnect | Use Settings → Obsidian → Disconnect or preview `cairn vault disconnect` and repeat with `--apply`. Refresh and agent recall stop even if the folder is offline. Private copies and backups remain. |

## File support

Cairn reads UTF-8 `.md` files and preserves raw Markdown, including aliases, tags, callouts, block IDs and links. It never follows embeds or executes queries. Only an approved publication writes to the vault. It requires no particular configuration directory. Hidden folders, common attachment and trash folders, VCS metadata, symlinks, Canvas and Bases files, invalid YAML, binary data and likely credentials are skipped. The sensitive text check is a heuristic. Choose a narrow folder and review its contents.

A preview accepts up to 2,048 notes, 256 KiB per file and 32 MiB in total. Choose a smaller subfolder for larger collections. The library, private profile and SQLite file must remain separate from the selection.

Verification uses synthetic Markdown trees and the local CLI and terminal app. See Obsidian’s [vault storage](https://help.obsidian.md/Files+and+folders/How+Obsidian+stores+data), [properties](https://help.obsidian.md/properties) and [internal links](https://help.obsidian.md/links) documentation. No running client is required to reproduce the file tests.
