# Refresh sources and resolve conflicts

[Documentation](../README.md) · [Task index](../usage.md)

Refresh brings changes into Cairn. [Startup delivery](delivery.md) determines which agents receive the results.

## Automatic memory sync

Launch, **r** on Overview and `cairn sync` refresh the private database across projects. The project you select limits new notes and manual scans. You can still search all scopes from Overview.

| Source | What refreshes |
| --- | --- |
| Trusted `.cairn/cairn.json` | Inactive notes in the portable library |
| [Claude Code](../providers/claude.md#learned-memory), when enabled | Local project topics, including files missing from the index. Each store gets a project label with a short digest. Moving the Claude profile preserves local deletions. Review changed copies with `cairn conflicts`. |
| Approved modules | Enabled, unpaused branches refresh into private snapshots. Pinned Git revisions stay fixed. |
| [Obsidian](imports.md#connect-an-optional-obsidian-folder), if connected | Only the paths you selected |
| [Codex](../providers/codex.md), [Cursor](../providers/cursor.md), [Kiro](../providers/kiro.md) and [Antigravity](../providers/antigravity.md) | Bring in reviewed Markdown excerpts manually. Generated stores, session histories and JSONL exports stay outside the scan. |

A changed source updates a clean copy. Portable changes require a newer revision. Missing files never delete notes. A private edit or deletion survives refresh when its source and location are unchanged.

**Moving `.cairn` while keeping your database?** Deleted notes stay deleted when the portable copy is unchanged. If it has changed, [review the conflict](#review-a-memory-conflict). Choose **Mine** to keep the deletion or **Incoming** to restore the note. A fresh database imports the portable copy normally.

If an older release already brought back a note, select it in **Memories**, press **d**, review the text and confirm with **y**. The portable file stays in place.

For scripts, `cairn sync --json` reports new, updated, unchanged and skipped inputs. Check `conflicts` for IDs and `vault_conflicts` for the Obsidian count. Help and detection leave memories alone.

## Review a status or retry sync

On Overview, select the issue count and press **Enter** to read each problem and its remedy from the last refresh. Use **↑↓**, **PgUp** or **PgDn** to scroll. Press **Esc** to return. The row stays available when you leave Overview and return. Press **r** on Overview to refresh the list after fixing a problem.

If the first refresh fails before Overview opens, press **Enter** on the issue count to read every remedy. Press **Esc** to close the list and **r** to try opening the library again.

Press **F2** to read a full status message, including while editing. **Esc** closes the message and keeps your draft or pending approval intact.

**Saved locally · Sync failed** means your change is already in the private database. Read the error with **F2**, correct the problem, then return to Overview and press **r**. This retries sync under your existing sharing settings. Saving another copy could create a second note.

**Pending · Earlier sync** means a later save succeeded while an earlier change still needs a check. Press **r** on Overview to refresh the publication results.

**Withheld from .cairn** counts private notes that did not publish. Some notes are ineligible by design. If you expected an update, [check the copy in Memory details](delivery.md#copy-one-note) and review conflicts with **x**. If a previously synced copy is missing, restore the file and its manifest entry together from a trusted backup before pressing **r**.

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

If either version or the private database changed before you confirmed, reopen **x**. Check the original path, permissions and scope for unavailable or blocked sources. Press **i** on Overview to reselect the original file. Choose **Markdown file…** for a manual source. For a named source, highlight that provider and press **f**. Use a different filename for an unrelated excerpt.

### Review from the command line

```sh
cairn conflicts
cairn conflicts KEY
cairn conflicts KEY --keep incoming
```

Use the key from the list. The list and `--json` omit private text and paths. Inspecting a key prints note text. Preview `--keep mine`, `--keep incoming`, `--keep defer` or `--merge merged.md`. To confirm a change, repeat the preview with `--approve CODE` using the code it returned.

For scripts, `cairn conflicts --report --json` returns only the pending count and sorted conflict keys. It leaves the library and sources unchanged. An empty report is `{"count":0,"keys":[]}`. Review a key separately with `cairn conflicts KEY`.

For a [manual import](imports.md#review-a-file-or-select-specific-topics) with no provider, run `cairn conflicts --file ferry.md` from the original folder. Keep `--file ferry.md` on every command, including approval. If you imported with a named provider, include the original `--from` as well. Keep `--project NAME` for project notes. For Obsidian, run `cairn vault review` separately.
