# Cairn

Cairn keeps your coding agent instructions, skills and notes in a portable checkout. The executable in this directory runs offline. You can start with the bundled CLI and its built-in SQLite support.

## Check the download

Compare the archive's SHA-256 digest with the matching line in `checksums.txt` from the same GitHub release. Use `sha256sum` on Linux, `shasum -a 256` on macOS or `Get-FileHash -Algorithm SHA256` in PowerShell. Run the commands below from the extracted directory.

## Open the app

Run `./cairn` in a terminal or `.\cairn.exe` in PowerShell. Choose a checkout and providers. Press **Ctrl+S** to review setup and **y** to confirm. From Overview press **p** for project scope, **s** for settings and **?** for help. Use **Esc** to go back and **q** to quit. Scripted commands also work without a terminal.

## Try a project note

On macOS or Linux, run the following commands.

```sh
./cairn --version
./cairn --help
./cairn init
./cairn memory add --project demo "Seed the database before integration tests."
./cairn memory search --project demo seed
```

On Windows, use PowerShell.

```powershell
.\cairn.exe --version
.\cairn.exe --help
.\cairn.exe init
.\cairn.exe memory add --project demo "Seed the database before integration tests."
.\cairn.exe memory search --project demo seed
```

By default, Cairn uses `.cairn/` and `.local/state/cairn/cairn.sqlite` under your home directory. Use `cairn settings set root /absolute/path/to/dotfiles/.cairn` to remember your checkout. Set `sqlite_path` the same way for a private database. Theme and provider order travel in `.cairn/settings.toml`. Local paths stay in `.local/state/cairn/profile.toml` under your home directory. Use `cairn settings list` to check settings and any environment overrides. Keep the database outside your dotfiles. Project notes stay private until you explicitly export them, and they never become agent instructions.

## Explore a project

From the extracted directory, run `./cairn scan --from claude --project demo --repo /path/to/project` with your project path. In PowerShell, use `.\cairn.exe` and a Windows path. A scan lists candidates without changing the project. Review the source and use `import --dry-run` with a candidate ID before importing. Use `diff` to preview output in a separate staging directory.

See the [source guide](https://github.com/craigh33/cairn#readme) for transfer commands and the [provider guides](https://github.com/craigh33/cairn/tree/main/docs/providers) for tested client versions and limitations.
