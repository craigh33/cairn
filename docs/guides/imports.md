# Import memories and configuration

[Documentation](../README.md) · [Task index](../usage.md)

Start with one reviewed Markdown file. Choose private storage for a decision or the portable library for files you want to reuse elsewhere.

## Bring in existing memories

Save just the decision in a separate Markdown file outside generated memory directories. Check for secrets and private paths. You can use an excerpt from [any supported agent](../providers/README.md). Cursor requires a project.

**Manual imports copy the whole file.** Approved agents can search project copies, including comments and properties. For vault notes, [connect the vault](#connect-an-optional-obsidian-folder) to keep its sharing restrictions.

### Review a file or select specific topics

**Try a single file without an agent.** In an [empty private library](README.md#open-the-terminal-app), save a new file named `ferry.md` in your home folder with the text “The last ferry leaves Birch Pier at six.” Use a new filename if that file already exists.

1. Open **Local → Import files** or press **i** on Overview. Choose **Markdown file…** with the arrows and **Enter**. Type `~/ferry.md` and press **Enter**.
2. Press **Enter** again to inspect the text. Return with **Esc**, select the row with **Space** and press **r** to review.

![Save private memories? The review shows one new personal note from the Markdown file ferry.md and says the portable library stays unchanged.](../images/file-review.png)

Check the text and scope. **Cancel** is selected. Press **→** then **Enter** to save or **Esc** to revise. Look for **1 imported**. The saved note shows **Private** and its preview reads **Source Markdown file · revision 1**. The original file stays in place. [Removing the local note](memories.md#retire-a-memory) leaves that file intact.

**For a single file from a named provider**, keep the original source without enabling a provider. For example, from the folder containing a reviewed Claude Code excerpt, run `cairn import --private --from claude --file decision.md --report`. Check the [sharing settings and report](#import-private-memories-from-a-script) before repeating without `--report` to save.

**To keep a provider available in the app**, open **Settings → Import sources & storage → Providers** from Overview. With no providers enabled, **a** on Overview also opens the provider list. Press **Space** to select a source and **Enter** to review. Saving triggers a refresh. Enabling Claude can import eligible topics across projects if you have no explicit topic preference. Choose **Apply** only if you want that refresh, or **Esc** to go back. Reopen **Import files** after saving. Return to the provider list to deselect a source. Existing notes remain.

1. Open **Local → Import files**. Check the scope with **p**. Choose **Markdown file…** for a manual source. To keep an enabled agent as the source, highlight its configuration row and press **f**.
2. Enter an absolute path or a path starting with `~/`, then press **Enter**. For individual project topics, choose **Claude Code topics…** instead or press **m**. Set a project if prompted, then return to the topics row to confirm the directory.
3. Press **Enter** to inspect the path, status, scope and text. **Esc** returns to the list. Use **/** to filter by filename, provider, scope or action. Start with nothing selected.
4. Select with **Space** and press **r** to review. Selections hidden by the filter still count. Cairn skips repeated text only when the scope and sharing restrictions match. Press **d** to include duplicates or toggle back.
5. Press **y** to confirm or **Esc** to revise. Cairn highlights the first saved note in **Memories**. An unchanged or fully skipped selection writes nothing. With provider sync enabled, eligible imports also go to your dotfiles and selected providers.

If **Claude Code topics…** shows **Automatic**, Cairn already imports eligible topics on every refresh. Press **g** to review automatic imports and sharing. To select topics individually, press **m** to open the provider list and review adding Claude Code. Return with **Esc** to leave your settings unchanged.

To see the saved notes for one provider, highlight it in **Import files** and press **n**. Editing, sharing or deleting a note keeps that provider and scope selected. Open **Search all sources** to include connected modules.

Cairn hides suspected secrets and blocks invalid topics. Fix or redact the original and press **s** in the results to rescan. This clears the selection and filter. For an unreadable file, check permissions and [open the file prompt again](#review-a-file-or-select-specific-topics). Automatic refresh leaves manual excerpts alone.

For a partial Claude Code scan, open **Scan details** to review skipped items. You can import the readable files. After fixing a problem, choose **Retry scan**. Cairn rechecks the selection and keeps only unchanged, eligible files selected. File scans run separately from memory sync.

### Review memories and skills together

Grouping requires a provider row. With no providers selected, use **r** to review the manual file on its own.

1. Select notes as above and press **b** to return to **Import files** with your picks. Nothing has been saved.
2. Highlight a provider or check several with **Space**. Press **Enter** and choose **Scan**. Select rules or skills with **Space**. Press **b** to collect another group or **r** to open **Review imports**. From **Import files**, **b** opens the same list.
3. Press **Enter** or **r** to preview one group. Check the destination, scope and changes. Notes go to **Private Memories** and configuration to **Portable Library**. Press **d** to change the duplicate policy, **y** to confirm that group or **Esc** to go back.
4. Press **t** for totals by destination. Scroll with the arrows, **PgUp** or **PgDn**. **Esc** returns to the list. Once every group is complete or removed, press **Enter** on a completed row to open its destination.

If a group fails, correct the problem and press **Enter** to retry. The new outcome replaces the old one. A conflict leaves all new items and possible duplicates in that group pending. You can still approve other groups. For a changed source, press **x** to remove the row. If other rows remain, press **Esc** to return to **Import files**. Scan again. Removing a completed row preserves its results and totals. Leaving **Import files** clears pending selections. Importing never installs a skill or pushes to Git.

## Connect an optional Obsidian folder

On Overview, open **Settings → Import sources & storage** and press **o** for Obsidian. Choose a folder such as `~/Notes/Work/Decisions` and select notes with **Space**. Personal scope is the default. For agent search, press **p**, enter `.` for this checkout and enable **g**. Review paths and access with **r** and confirm with **y**.

The database receives complete Markdown, including properties. **x** on Overview includes [vault changes](../providers/obsidian.md#review-changes-at-the-end-of-the-day). Choosing **Local** there can write to the vault. See [Obsidian setup and recovery](../providers/obsidian.md) for CLI previews, publication and disconnect.

When you move a note, [relink its missing path](../providers/obsidian.md#review-changes-at-the-end-of-the-day) to keep its ID. You can then select a new note at the old path. Reconnecting the same vault preserves reviewed moves and leaves deleted copies pending until you choose to restore them.

## Import private memories from a script

Use `cairn --help` for syntax. Put flags before positional arguments. Bare `cairn` prints help outside an interactive terminal. Generate shell completions with `cairn completion bash`, `zsh`, `fish` or `powershell`.

For the [ferry example](#review-a-file-or-select-specific-topics), you can use the CLI in place of the terminal app. Run these commands from the folder containing the file. With automatic sync on, eligible imports can become portable and reach agents. Check sharing before saving.

```console
$ cairn import --private --file ferry.md --report
4b110070b177bd21ed06d0bc  note  new  new private note
$ cairn import --private --file ferry.md
Private memories · 1 saved · 0 unchanged · 0 skipped
$ cairn memory search ferry
4b110070b177bd21ed06d0bc  r1  The last ferry leaves Birch Pier at six.
```

Stop after `--report` to preview only. Repeating the report after saving shows `unchanged` for the same file. If it says `deleted locally`, [review the conflict](refresh.md#review-from-the-command-line). Use distinct filenames for unrelated notes from the same source and scope.

For a file from a named provider, include its origin. This example uses a Kiro excerpt containing “review”.

```sh
cairn import --private --from kiro --file review.md --report --json
cairn import --private --from kiro --file review.md --json
cairn memory search review
```

The report shows `id`, `kind`, `action` and `reason` in selection order. It omits paths and note text. Use `--dry-run --json` for counts and duplicate IDs. Neither preview creates or upgrades the database.

- **new** adds a private note. **unchanged** keeps the stored copy. If Cairn kept a private edit, skip reimporting that file.
- **duplicate** skips notes with the same text, scope and sharing restrictions. A vault-only note and a separate unrestricted excerpt stay distinct. Use `--keep-duplicates` to retain matching copies.
- **conflict** blocks the whole selection. The report succeeds so scripts can inspect the affected IDs. [Review the changes](refresh.md#review-from-the-command-line) or omit those IDs before importing.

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

Use `cairn detect --repo . --project demo` to [check available sources](../providers/detection.md). Keep the same provider and scope flags for `scan` and `import`. For an inactive portable note, start with `cairn scan --file review.md`.

| Provider | Scan options |
| --- | --- |
| Antigravity | `--from antigravity --client cli` or `--client app` |
| Claude Code | `--from claude` for configuration. Add `--memory` to locate project topics. |
| Codex | `--from codex` with optional `--directory services/api` |
| Cursor | `--from cursor --repo . --project demo` for project rules and skills. Check [activation fields](../providers/cursor.md#cairn-reader) if a rule is unresolved or a skill blocks the scan. |
| Kiro | `--from kiro` for native skills. Add `--client cli-3.7.1+` for shared CLI roots or [inspect a custom agent](../providers/kiro.md#check-a-custom-agent). |
