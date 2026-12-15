# Cairn

## Homebrew

After [installing with Homebrew](https://github.com/craigh33/cairn/blob/main/docs/releases/homebrew.md), run `cairn`. Use Homebrew for upgrades and removal. `cairn install` refuses to copy a Homebrew-managed executable or install alongside a Homebrew copy on your PATH, even with `--replace`.

## Manual installation

Run Cairn directly from the extracted folder or use `cairn install` to copy the executable to your user bin directory. Both use the same library and private notes. You can delete the extracted folder after copying the executable.

### Choose a download

Open [GitHub Releases](https://github.com/craigh33/cairn/releases) and choose a release. Select `darwin` for macOS, `linux` for Linux or `windows` for Windows. Choose `arm64` for Apple silicon or other ARM64 machines and `amd64` for Intel or AMD PCs and Intel Macs.

Compare the archive’s SHA-256 hash with `checksums.txt` from the same release. Use `shasum -a 256` on macOS, `sha256sum` on Linux or `Get-FileHash -Algorithm SHA256` in PowerShell. Extract the archive and open a terminal in that folder.

| Platform | Run directly | Optional manual install | Default destination |
| --- | --- | --- | --- |
| macOS or Linux | `./cairn` | `./cairn install` | `~/.local/bin/cairn` |
| Windows PowerShell | `.\cairn.exe` | `.\cairn.exe install` | `%LOCALAPPDATA%\Programs\Cairn\cairn.exe` |

The installer prints the full path. Run `cairn` if the directory is on your PATH, or use the printed path. To install into a directory already on PATH, add `--dir PATH` to the install command. Cairn leaves your shell configuration unchanged.

## First launch

Choose providers with **Space** and save with **Enter**. Cairn remembers your choices and refreshes supported memories automatically. Leave all providers unchecked to start with just your library. From Overview in a repository, press **w** to [switch agents](https://github.com/craigh33/cairn/blob/main/docs/usage.md#switch-from-claude-code-to-codex), **/** to search memories or **a** to review existing skills and configuration.

In Switch agent, press **m** to include project memory access. After you review and approve, adapt the sample prompt in a fresh session with `$cairn` in Codex or `/cairn` in Claude Code or Antigravity. For Antigravity, open the repository root and check `/skills` and `/hooks` after review.

For optional [project preferences](https://github.com/craigh33/cairn/blob/main/docs/usage.md#project-preferences), use **c** in Switch agent to capture suggestions, then **v** on Overview to review recipients. Back up your database before upgrading if you may need to return to schema 5.

Open **Memories**, press **a**, write a note and press **Ctrl+S** to review. Press **y** to save or **Esc** to cancel. From Overview, press **i** to find existing agent context, **?** for help or **q** to quit.

If sync flags conflicting memories, press **x** on Overview to [compare versions](https://github.com/craigh33/cairn/blob/main/docs/usage.md#review-a-memory-conflict). Use `cairn conflicts` for agent and portable sources. Resolving these conflicts changes your private memory only.

For optional [Obsidian notes](https://github.com/craigh33/cairn/blob/main/docs/providers/obsidian.md), press **s** then **o** from Overview or preview a folder with `cairn vault connect FOLDER`. To publish one memory, use **Memories → s → Obsidian** or preview with `cairn vault publish ID`. After `cairn sync`, use `cairn vault review` to resolve conflicting edits or review a move.

## Update or remove a manual installation

Close the app. From a newly verified download, run the install command again with `--replace` and the same optional `--dir`. Check the installed copy with `cairn --version`. To uninstall, remove only the installed executable. Your library, preferences and private notes stay in your user account.

[User guide](https://github.com/craigh33/cairn/blob/main/docs/usage.md) · [Storage and recovery](https://github.com/craigh33/cairn/blob/main/docs/architecture/storage.md)
