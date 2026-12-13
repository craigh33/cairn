# Cairn

Cairn keeps your coding agent instructions, skills and notes in a portable checkout. The executable in this directory runs offline. You can start with the bundled CLI and its built-in SQLite support.

## Check the download

Compare the archive's SHA-256 digest with the matching line in `checksums.txt` from the same GitHub release. Use `sha256sum` on Linux, `shasum -a 256` on macOS or `Get-FileHash -Algorithm SHA256` in PowerShell. Run the commands below from the extracted directory.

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

By default, Cairn uses `.cairn/` and `.local/state/cairn/cairn.sqlite` under your home directory. Set `CAIRN_ROOT` and `CAIRN_DATABASE` before running `init` to choose a different checkout and SQLite file. For a repository that mirrors your home, point `CAIRN_ROOT` at the clone’s `.cairn/` directory beside `.config/`. To keep an older checkout, set `CAIRN_ROOT` to its existing path. Keep the database outside your dotfiles. Project notes stay private until you explicitly export them, and they never become agent instructions.

## Explore a project

From the extracted directory, run `./cairn scan --from claude --project demo --repo /path/to/project` with your project path. In PowerShell, use `.\cairn.exe` and a Windows path. A scan lists candidates without changing the project. Review the source and use `import --dry-run` with a candidate ID before importing. Use `diff` to preview output in a separate staging directory.

See the [source guide](https://github.com/craigh33/cairn#readme) for transfer commands and the [provider guides](https://github.com/craigh33/cairn/tree/main/docs/providers) for tested client versions and limitations.
