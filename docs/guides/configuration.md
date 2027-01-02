# Settings, instructions and skills

[Documentation](../README.md) · [Task index](../usage.md)

Choose where Cairn keeps your settings, share an instruction or review a provider configuration before installing files.

## Preferences that travel with you

`~/.cairn/settings.toml` contains the schema version, theme, ordered provider list and optional `claude_topics` setting. Older settings import topics when Claude is in the provider list. An explicit import choice is independent of project access.

On Overview, open **Settings** or press **s**. Both open **Settings & tools**. Choose **Import sources & storage** or press **s** again. **Appearance** and **Sources** use the portable `settings.toml`. **Storage** and **Projects** use the local `profile.toml`.

Use **↑** and **↓** to move between fields, or press **Home** for the first field and **End** for the last. The status line shows the exact key and the source of the current value. For example, **Database file** shows `sqlite_path`. Press **Enter** to edit or **r** to reset. Review the value and destination before applying, or press **Esc** to cancel.

If the footer shows **Enter Explain**, an environment variable controls that field. Press **Enter** for the variable name. Unset it and reopen Cairn to edit or reset the saved value.

To choose another library, press **c** on Overview, enter its directory, select providers with **Space**, then **Ctrl+S** and **y**.

Resetting **Providers** pauses project access. On a machine with previous checkout approvals, connecting agents for startup sync or importing privately keeps that access paused. To resume it, explicitly select the project providers in **Settings → Import sources & storage → Providers**.

| Task | Command |
| --- | --- |
| See effective settings | `cairn settings list --json` |
| Set the theme | `cairn settings set theme light` supports `auto`, `light`, `dark`, `heather`, `ocean` or `plain`. |
| Replace the provider list | `cairn settings set providers kiro,cursor,antigravity` |
| Stop automatic provider delivery | `cairn sync --to none --apply` |
| Pause project access for all providers | `cairn settings set providers none` writes an empty list. An explicit Claude topic choice stays in effect. Version 0.1.0 rejects the empty list. See [rollback guidance](../architecture/storage.md#rolling-back). |
| Stop both startup delivery and Claude topic import | `cairn sync --to none --claude-topics=false --apply` |
| Set the active project locally | `cairn settings set project "demo=$HOME/src/demo"` |
| Return to personal scope | `cairn settings reset project` |

The active project, library path and [database settings](../architecture/storage.md) live in `~/.local/state/cairn/profile.toml`. Keep this profile, database and backups out of Git. Saving settings backs up the previous file. An explicit `--root` takes precedence over `CAIRN_ROOT`, then the saved path and finally `~/.cairn`.

### Choose terminal colours

The default `auto` theme adapts to the terminal background. The `ocean` and `heather` accents also adapt. If detection gets it wrong or the terminal does not report a background, set `light` for a light background or `dark` for a dark one. The choice travels with your portable settings. Run `cairn settings reset theme` to restore automatic detection before using the library with an older version.

On a 16-colour terminal, Cairn uses the terminal’s own colours and reverses the selected row. The adaptive themes (auto, ocean and heather) also use this fallback while waiting for a background reply. Use `plain` or start with `NO_COLOR=1 cairn` for text artwork and a **›** selection marker. The environment variable affects only that launch.

## Share a memory

To let others subscribe, [start with one note](../../examples/source/README.md) in a separate Git repository and [publish a reviewed version](community.md#publish-your-own).

For automatic delivery, use **g** on Overview to [sync to your providers](delivery.md#sync-to-your-providers). For one manual copy, highlight a note in **Memories** and press **s**.

| Destination | Result |
| --- | --- |
| **.cairn** | A [portable memory](delivery.md#copy-one-note). Anyone with access to the library can read it. Connected agents can receive eligible notes through startup delivery. This writes no instruction file. |
| **Obsidian** | A [Markdown note](../providers/obsidian.md#publish-a-memory) in the connected folder. A vault sync service may share it further. |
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

## Update providers from Cairn

Codex, Cursor, Kiro and Antigravity may discover skills under `.agents/skills/`. Check the clients that share this directory and any aliases before choosing a bundle. Discovery depends on each client's configuration.

1. Press **a** on Overview to **Adopt configuration** from personal files and the bound project or nearest Git repository. **n** shows discovery details. All files start selected. Inspect with **Enter**, toggle individual files with **Space** or press **s** for skills only. Check the selected count, review with **r** and save with **y**. Adoption records the source as the first destination.
2. Press **m** on Overview for **Managed files**. Edit plain guidance with **e**, **Ctrl+S** and **y**. For rules and skills, **Enter** shows the portable source. Preserve [activation conditions](../providers/README.md#editing-conditional-rules) and bundle layout.
3. Press **d** to choose destinations. Toggle with **Space**, review with **Ctrl+S** and confirm with **y**. Clearing all destinations detaches the file and leaves existing copies in place. Disabling a provider pauses updates.
4. Press **r** on a file to review changes for its **entire scope**. Check shared paths, executable assets and skipped items before confirming with **y**. The first approval on a new machine records matching files locally.

When upgrading from 0.4, check the project directory before approving files marked **0.4 copy**. Cairn records their fingerprints for this checkout and leaves those files unchanged. Press **r** again to review changes from the portable library. Cairn skips files you edited locally.

Cairn can create new files after review. It skips incompatible rules, unsupported clients, external edits, removed managed files and existing files without a matching approval. Resolve differences and review again. See [provider compatibility](../providers/README.md#moving-between-agents).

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
| Antigravity | `--to antigravity --client app` or `--client cli` | Original client and default locations. Manual rules require App. A [same-name workflow](../providers/antigravity.md#workflow-collisions) blocks skill staging up to the nearest Git root, even when `--output` points inside the checkout. |
| Claude Code | `--to claude` | Guidance, native path rules and compatible skills |
| Codex | `--to codex` | Guidance and compatible skills |
| Cursor | `--to cursor` | Project MDC rules and skills in `diff` only |
| Kiro | `--to kiro --client v3` | Native steering and skills. Resolve [incomplete or conflicting inclusion settings](../providers/kiro.md#steering) before staging. |

Verify discovery and activation in the client. [Provider checks](../providers/README.md) distinguish file tests from live client results.
