# Cairn

Use Cairn to [import a decision](#first-launch), find it later and choose when to share it. On a new machine, restore your trusted [portable library](https://github.com/craigh33/cairn/blob/main/docs/guides/restore.md#restore-on-another-machine) as `~/.cairn` before launch.

**Upgrading?** Keep your library in place and [back up the full database and matching library](https://github.com/craigh33/cairn/blob/main/docs/architecture/storage.md#upgrades-and-concurrent-edits) first. A normal launch can upgrade the database to schema 12 for faster deletion checks. Earlier versions cannot open the upgraded database.

## Homebrew

After [installing with Homebrew](https://github.com/craigh33/cairn/blob/main/docs/releases/homebrew.md), run `cairn`. Use Homebrew for upgrades and removal. `cairn install` refuses to copy a Homebrew-managed executable or install alongside a Homebrew copy on your PATH, even with `--replace`.

## Manual installation

Run Cairn directly from the extracted folder or use `cairn install` to copy the executable to your user bin directory. Both use the same library and private notes. You can delete the extracted folder after copying the executable.

### Choose a download

Open [GitHub Releases](https://github.com/craigh33/cairn/releases) and choose a release. Select `darwin` for macOS, `linux` for Linux or `windows` for Windows. Choose `arm64` for Apple silicon or other ARM64 machines and `amd64` for Intel or AMD PCs and Intel Macs.

Download `checksums.txt` from the same release. Run the command for your platform in the download folder, using the exact archive filename. These examples use 0.7.0.

| Platform | Example |
| --- | --- |
| macOS on Apple silicon | `shasum -a 256 cairn_0.7.0_darwin_arm64.tar.gz` |
| Linux on x86-64 | `sha256sum cairn_0.7.0_linux_amd64.tar.gz` |
| Windows PowerShell on x86-64 | `Get-FileHash -Algorithm SHA256 .\cairn_0.7.0_windows_amd64.zip` |

Compare the result with the line for that file. If the values differ, stop. Otherwise extract the archive and open a terminal in that folder.

| Platform | Run directly | Optional manual install | Default destination |
| --- | --- | --- | --- |
| macOS or Linux | `./cairn` | `./cairn install` | `~/.local/bin/cairn` |
| Windows PowerShell | `.\cairn.exe` | `.\cairn.exe install` | `%LOCALAPPDATA%\Programs\Cairn\cairn.exe` |

When running directly from that folder, replace `cairn` in the examples with `./cairn` or `.\cairn.exe`. The installer prints the full path. Run `cairn` if the directory is on your PATH, or use the printed path. To install into a directory already on PATH, add `--dir PATH` to the install command. Cairn leaves your shell configuration unchanged.

## First launch

Run `cairn` in a terminal. On first launch, select **Start empty** to leave agent imports and delivery off. Choose **Import privately** to review incoming sources without sharing, or **Review sharing** to choose startup recipients. With saved settings, Cairn immediately refreshes portable notes and any enabled topic imports.

If the automatic colours are hard to read, run `cairn settings set theme light` for a light background or `cairn settings set theme dark` for a dark one. Run `cairn settings reset theme` to restore automatic detection before using these settings with an older version.

1. **Save a personal note.** Open **Local → Memories → Add memory**. Type “Water the cedar on Tuesdays.” and press **Ctrl+S**. Check the review. Press **→** to move from **Cancel** to **Apply**, then **Enter** to save.
2. **Find it.** Return to Overview with **Esc**. Press **/**, type `cedar` and press **Enter**. With sync off, the new note stays in the private database. To remove this example, open it, press **Enter** for actions and review **Remove on this machine**. This deletes its private history too.

Prefer the shell? With sync off, run `cairn memory add "Water the cedar on Tuesdays."` once if you skipped the app example. Run `cairn memory search cedar` for personal notes or `cairn memory search --project garden cedar` for the Garden project. See [the illustrated guide](https://github.com/craigh33/cairn/blob/main/docs/guides/README.md#save-your-first-note) or [try a backup in a temporary home](https://github.com/craigh33/cairn/blob/main/docs/guides/restore.md#try-it-offline).

### Bring in a file

For a project note, press **p** on Overview to set a project. Cursor requires one. Open **Local → Import files**. Choose **Markdown file…** for a manual source. To keep an enabled provider as the source, highlight it and press **f**. Enter an absolute path or a home-relative path such as `~/ferry.md` to a [reviewed Markdown file](https://github.com/craigh33/cairn/blob/main/docs/guides/imports.md#review-a-file-or-select-specific-topics). Select with **Space**, review with **r** and save with **y**. In the shell, preview a manual file with `cairn import --private --file ferry.md --report` from its folder. For a Claude Code excerpt, include `--from claude` to record its origin without enabling topic import. Check your sharing settings and omit `--report` to save.

### Optional sharing and checkout access

With automatic sync off, highlight a note and press **s** to [copy one revision](https://github.com/craigh33/cairn/blob/main/docs/guides/delivery.md#copy-one-note) to **.cairn**. Anyone with access to the library can read it. Removing the local note leaves the file in place. To withdraw a portable note, choose **Retire from my library** directly.

To try a project note alongside the personal example, run `cairn memory add --project hill "Survey oaks in May."` with sync off. Previewing `cairn sync --to codex` shows the current filter and how many notes automatic sync would copy.

Review [automatic memory sync](https://github.com/craigh33/cairn/blob/main/docs/guides/delivery.md#sync-to-your-providers) on first launch or press **g** on Overview. Approval saves all eligible local notes in `.cairn`, including [notes filtered out for an agent](https://github.com/craigh33/cairn/blob/main/docs/guides/delivery.md#preview-one-recipient), and installs user hooks. By default, connected providers can receive eligible personal and project notes in new sessions. Use **g** → **c** to customise each selection. On Overview, choose **Add source** to subscribe, open a module to manage it or press **b** for backups and scheduling. Check hook trust in each client, then reopen **Memories** to see where each revision went. To stop, preview `cairn sync --to none`. Check the import setting before repeating with `--apply`.

Run `cairn` from the Git checkout with the executable on PATH. Enable the target first. On Overview, open **Settings → Import sources & storage → Providers** and review the selection. Enabling Claude may refresh topics across projects. After saving, return to Overview, press **w**, choose [Antigravity, Claude Code or Codex](https://github.com/craigh33/cairn/blob/main/docs/guides/projects.md#switch-agents) and press **m** for project memory access. Press **Enter** to review before confirming with **y**. Any local process in that checkout can then search and change eligible project notes, and a hosted model may receive results. For Antigravity, open the project root as the only workspace and check `/skills`. Try the suggested prompt in a fresh session. Revoke access with `cairn agent disconnect` in the same checkout.

Automatic recall is experimental. To look up a decision directly, run `cairn agent search -- migrations` in the approved checkout. Replace `migrations` with a word from your note.

When testing [delivery to different agents](https://github.com/craigh33/cairn/blob/main/docs/guides/delivery.md#automate-delivery), check the selection before connecting. A filter with `--only-project garden` includes just Garden. A filter with `--project garden` excludes Garden.

Press **a** on Overview to review skills and configuration, **x** to [compare conflicts](https://github.com/craigh33/cairn/blob/main/docs/guides/refresh.md#review-a-memory-conflict) or **?** for help. [Project preferences](https://github.com/craigh33/cairn/blob/main/docs/guides/preferences.md#project-preferences) and [Obsidian sync](https://github.com/craigh33/cairn/blob/main/docs/providers/obsidian.md) are optional.

[Preview a single community note](https://github.com/craigh33/cairn/blob/main/docs/guides/community.md#inspect-a-published-example) at a pinned commit. You can inspect the selection before subscribing or sharing with any agent.

To [publish a module](https://github.com/craigh33/cairn/blob/main/docs/architecture/catalogue.md#publish-a-decision), preview the destination and selected files with `cairn source init`. Optional `--licence` terms appear in the review and the printed README example. Cairn leaves the README and Git history untouched.

## Update or remove a manual installation

Close the app. From a newly verified download, run the install command again with `--replace` and the same optional `--dir`. Check the installed copy with `cairn --version`. To uninstall, remove only the installed executable. Your library, preferences and private notes stay in your user account.

[Documentation](https://github.com/craigh33/cairn/blob/main/docs/README.md) · [Task index](https://github.com/craigh33/cairn/blob/main/docs/usage.md) · [Storage and recovery](https://github.com/craigh33/cairn/blob/main/docs/architecture/storage.md)
