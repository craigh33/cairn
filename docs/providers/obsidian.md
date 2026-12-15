# Obsidian notes

Cairn can read selected Markdown files while Obsidian is closed. This optional integration works without an Obsidian account, plugin, API key or background process. Skip it and Cairn will never look for a vault. Obsidian stays out of first launch and the agent provider list.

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

Cairn reads UTF-8 `.md` files and preserves raw Markdown, including aliases, tags, callouts, block IDs and links. It never follows embeds, executes queries or writes to the vault. It requires no particular configuration directory. Hidden folders, common attachment and trash folders, VCS metadata, symlinks, Canvas and Bases files, invalid YAML, binary data and likely credentials are skipped. The sensitive text check is a heuristic. Choose a narrow folder and review its contents.

A preview accepts up to 2,048 notes, 256 KiB per file and 32 MiB in total. Choose a smaller subfolder for larger collections. The library, private profile and SQLite file must remain separate from the selection.

Verification uses synthetic Markdown trees and the local CLI and terminal app. See Obsidian’s [vault storage](https://help.obsidian.md/Files+and+folders/How+Obsidian+stores+data), [properties](https://help.obsidian.md/properties) and [internal links](https://help.obsidian.md/links) documentation. No running client is required to reproduce the file tests.
