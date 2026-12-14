# Cairn

Run Cairn directly from the extracted folder, or install a copy for your user. Both use the same local library and private notes. You can delete the extracted folder after installation.

## Choose a download

Open [GitHub Releases](https://github.com/craigh33/cairn/releases) and choose a release. Sign in if the repository is private. Select `darwin` for macOS, `linux` for Linux or `windows` for Windows. Choose `arm64` for Apple silicon or other ARM64 machines and `amd64` for Intel or AMD PCs and Intel Macs.

Compare the archive’s SHA-256 hash with `checksums.txt` from the same release. Use `shasum -a 256` on macOS, `sha256sum` on Linux or `Get-FileHash -Algorithm SHA256` in PowerShell. Extract the archive and open a terminal in that folder.

| Platform | Run directly | Install | Default destination |
| --- | --- | --- | --- |
| macOS or Linux | `./cairn` | `./cairn install` | `~/.local/bin/cairn` |
| Windows PowerShell | `.\cairn.exe` | `.\cairn.exe install` | `%LOCALAPPDATA%\Programs\Cairn\cairn.exe` |

The installer prints the full path. Run `cairn` if the directory is on your PATH, or use the printed path. To install into a directory already on PATH, add `--dir PATH` to the install command. Cairn leaves your shell configuration unchanged.

## First launch

Press **Enter** to start with the local defaults. Open **Memories**, press **a**, write a note and press **Ctrl+S** to review. Press **y** to save or **Esc** to cancel. From Overview, press **i** to find existing agent context, **?** for help or **q** to quit.

## Update or remove

Close the app. From a newly verified download, run the install command again with `--replace` and the same optional `--dir`. Check the installed copy with `cairn --version`. To uninstall, remove only the installed executable. Your library, preferences and private notes stay in your user account.

[User guide](https://github.com/craigh33/cairn/blob/main/docs/usage.md) · [Storage and recovery](https://github.com/craigh33/cairn/blob/main/docs/architecture/storage.md)
