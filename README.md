<p align="center">
  <img
    src="docs/images/readme-header.jpg"
    alt="Cairn — a stack of stones overlooking a Scottish loch at sunset"
    width="100%"
  />
</p>

# Cairn

Cairn is a Go library and CLI for carrying instructions, memories and skills between coding agents.

The first goal is to move from Claude Code to Codex and back without losing project-specific guidance. Pick the instructions and skill bundles you want to keep, review them in your dotfiles, then preview what another agent will load. A note about one repository should stay with that repository.

**Early development.** Cairn manages local notes and stages selected Claude Code and Codex guidance and skills. Check the [provider guides](docs/providers/README.md) for compatibility limits.

## Build from source

Use Go 1.26.6 or newer and Make.

```sh
make build
./bin/cairn --help
./bin/cairn --version
```

## Open the terminal app

Run `./bin/cairn` in a terminal. On first launch choose a new or existing `.cairn` directory, select providers and review the paths before pressing **y**. SQLite works offline with no environment setup. An existing checkout with a manifest opens directly at Overview.

| Screen | What to do |
| --- | --- |
| Overview | Move with the arrow keys or **j** and **k**. Press **Enter** to open, **?** for help, **Esc** to go back and **q** to quit. |
| Project (**p**) | Pick a name and repository, or clear the name for personal scope. Cairn remembers this choice on this machine. Scripted commands still require explicit project flags. |
| Memories | Press **a**, **e** or **d** to add, edit or delete a private note. **Ctrl+S** reviews an edit. Use **/** to filter. |
| Providers | Scan one provider in the active scope. Press **Enter** to inspect a candidate, **Space** to select and **r** to review the import. |
| Library | Browse imported skills, guidance, rules and notes. Select with **Space**, press **r** and choose a destination and separate staging directory. Review the diff, then press **Enter** and **y** to write. |
| Settings (**s**) | Inspect each setting and its source. Press **Enter** to edit or **r** to reset. In the provider picker, **Space** toggles a provider and **Ctrl+S** reviews the order. |

**Esc** cancels a preview. Cairn checks for conflicting edits before writing. Cursor output is preview-only. The terminal uses Kiro v3 and Antigravity CLI. Use the commands below for other client options, backups and explicit note exchange. Cairn leaves installation and Git pushes to you.

Run `./bin/cairn --help` for scripts. Without an interactive input and output terminal, bare `cairn` prints help. Generate completion scripts with `cairn completion bash`, `zsh`, `fish` or `powershell`.

## Try it offline

```sh
./bin/cairn init
./bin/cairn memory add --project demo "Seed the test database before integration tests."
./bin/cairn memory search --project demo --json seed
./bin/cairn memory backup --project demo ./demo-backup
./bin/cairn memory restore --database ./restored.sqlite ./demo-backup
./bin/cairn memory list --database ./restored.sqlite --project demo
```

Without `--project`, list, search and backup select personal notes only. Use `memory show ID` to inspect a note, then `memory update --revision 1 ID "New text"` or `memory delete --revision 1 ID` with its current revision. IDs refer to a single record across scopes. Use `--json` before positional arguments for machine-readable output. Notes stay inactive.

See [storage and recovery](docs/architecture/storage.md) for PostgreSQL, private paths, migration and conflict handling.

## Import instructions, skills and reviewed notes

Run these from a project that has a `.claude/skills/` directory. Replace ID with a candidate from the scan.

```sh
./bin/cairn scan --from claude --repo . --project demo
./bin/cairn import --from claude --repo . --project demo --dry-run ID
./bin/cairn import --from claude --repo . --project demo ID
```

Scans include Claude guidance and rules. Use `--from codex` for AGENTS files and `.agents/skills/`. Add `--directory services/api` to inspect guidance at a nested working directory. Omit both project flags to select your home directory. Use `--file review.md` instead of a provider to bring in an explicitly reviewed note. Add `--project demo` to keep that note project-specific.

### Using a dotfiles repository

Cairn keeps portable files in `~/.cairn/`. In a repository that mirrors your home directory, put `.cairn/` beside `.config/` and `.zshrc`. Point Cairn directly at that directory in your clone.

```sh
./bin/cairn settings set root "$HOME/src/dotfiles/.cairn"
./bin/cairn init
./bin/cairn inventory
```

Replace `$HOME/src/dotfiles` with your clone's location. The manifest is `.cairn/cairn.json`. Review the files before committing them, especially in a public repository. Keep SQLite and backups under `~/.local/state/cairn/` outside the portable directory.

Use `--root` for one command. It takes precedence over `CAIRN_ROOT`, then the local profile and finally `~/.cairn`. For the previous location, run `cairn settings set root "$HOME/.dotfiles/cairn"`. Switching roots leaves existing files in place.

### Preferences that travel with you

```sh
./bin/cairn settings set theme heather
./bin/cairn settings set providers codex,claude
./bin/cairn settings get theme
./bin/cairn settings list --json
./bin/cairn settings reset theme
```

The first two commands create a portable `.cairn/settings.toml` like this one.

```toml
version = 1
theme = "heather"
providers = ["codex", "claude"]
```

Choose `auto`, `heather`, `ocean` or `plain`. The first provider appears first in the menu. A cloned checkout cannot select a database or Git remote. Unsupported keys and versions stop settings changes. Saving rewrites the selected TOML file and backs up its previous contents locally.

The private profile at `~/.local/state/cairn/profile.toml` stores the checkout path, active project binding, database driver, SQLite path and optional PostgreSQL service name. For example, `cairn settings set project "demo=$HOME/src/demo"` remembers a repository for the app. Use `cairn settings reset project` for personal scope. Keep the profile, database and backups out of Git.

### Reviewing imports

Scan and dry run are read-only. Dry run shows text as quoted strings, while JSON mode lists planned paths. Review private content and scripts before importing. The credential check catches common patterns only. Cairn never runs the scripts or stages changes in Git. Divergent reimports require manual reconciliation. Existing skill directories must match the complete bundle, including executable bits. Check additions and removals before retrying. Original manifests are backed up under `~/.local/state/cairn/backups`.

See the [Claude topic workflow](docs/providers/claude.md#cairn-reader) and [Codex excerpt workflow](docs/providers/codex.md#cairn-reader) for memory import and limitations.

### Additional providers

```sh
./bin/cairn scan --from cursor --repo . --project demo
./bin/cairn scan --from kiro --repo . --project demo
./bin/cairn scan --from antigravity --client cli --repo . --project demo
```

Use the same options with `import` and one or more IDs. Kiro uses native skills by default. Add `--client cli-3.7.1+` for shared Kiro CLI roots. Use [`--agent NAME`](docs/providers/kiro.md#check-a-custom-agent) to check a Kiro agent’s resource declarations without changing its configuration. Choose `--client app` for Antigravity App. Cursor requires a project. A reviewed note can use `--from cursor --file excerpt.md --project demo`. Unresolved controls stay restricted. These readers use synthetic fixtures and their output is excluded from cross-client rendering.

## Restore into a staging directory

Use a separate empty directory for each project or personal profile. Choose IDs from the inventory. Replace ID below with an instruction or skill ID.

```sh
./bin/cairn init
./bin/cairn inventory
stage=$(mktemp -d)
./bin/cairn diff --project demo --to codex --output "$stage" ID
./bin/cairn apply --project demo --to codex --output "$stage" ID
./bin/cairn diff --project demo --to codex --output "$stage" ID
```

For personal records omit `--project`. Use `--to claude` for the other direction. The final diff should be empty. Review the staged files before moving them to a client. Staging checks files in the selected directory only. Shared paths can expose a skill or guidance to multiple clients.

`init` creates the manifest if needed and rebuilds private metadata and checksums from the checkout. Rerun it to refresh that snapshot after changes. Inventory, diff and apply use the checkout directly. Use the explicit transfer commands below to exchange a database note. A note cannot become guidance through apply.

Existing different files, unsupported activation and scope changes stop the entire selection. Use a fresh staging directory to compare both versions. Claude path rules stay Claude-only. Explicit-only skill invocation is translated for the two tested layouts. [Provider evidence](docs/providers/README.md) tracks live client checks.

A memory backup contains notes only. Restore checks the complete batch before saving. It rejects links, invalid text and note paths outside their declared personal or project notes directory. Use `init` and selective `memory pull` for a mixed dotfiles checkout.

### Edit a reviewed note locally

Select an inactive note ID from `cairn inventory`. Use the revision shown by `memory show` in place of 1 below.

```sh
./bin/cairn memory pull ID
./bin/cairn memory show ID
./bin/cairn memory update --revision 1 ID "Use the local database for integration tests."
./bin/cairn memory push --dry-run ID
./bin/cairn memory push ID
```

Pull copies one reviewed note into your database. Push writes one selected note to the checkout, including a new note from `memory add`. Both accept `--root`. These commands never contact a Git remote. Repeat transfers keep the same ID and scope. A changed destination, deletion or conflicting edit stops the transfer. Keep both versions and compare them before retrying. Private comparison hashes stay in your database. A note always remains inactive.

### Native staging limits

| Provider | Target flags | Staged output |
| --- | --- | --- |
| Claude Code | `--to claude` | Guidance, native path rules, compatible skill bundles |
| Codex | `--to codex` | Guidance and compatible skill bundles |
| Kiro | `--to kiro --client v3` | Native steering and skills only |
| Antigravity | `--to antigravity --client app` or `--client cli` | Original client and default locations only. Manual rules require App |
| Cursor | `--to cursor` | Project MDC rules and skills in `diff` only, pending client verification |

Use the same staging commands and replace the target flags as needed. The fixture suite checks file contents and rescans. Verify effective discovery in the target client before installation. The CLI skips unresolved references conservatively.

## Development

See [Contributing](CONTRIBUTING.md) for the toolchain and required Git hooks.

| Command | Purpose |
| --- | --- |
| `make test` | Run the Go tests without cached results |
| `make lint` | Run golangci-lint v2 |
| `make snapshot` | Build local archives and checksums in `dist/` with GoReleaser v2 |
| `make pre-commit-install` | Install pre-commit and commit message hooks |

The entry point is in `cmd/main.go`. CLI behaviour lives in `internal/cli`. Public Go APIs live in `pkg/provider`, with shared models in `pkg/models` and orchestration in `pkg/service`.

The [standalone discovery example](examples/discovery/main.go) runs without a database. Try `go run ./examples/discovery /path/to/project` for Claude instructions and rules.

## Releases

Every successful push to `main` publishes a [GitHub prerelease](https://github.com/craigh33/cairn/releases) with its own tag, such as `v0.1.0-rc.1`. The exception is merging the reviewed [Release Please](https://github.com/googleapis/release-please) PR, which publishes the stable release instead. Candidates leave GitHub’s latest stable release unchanged.

To install a candidate, select a tag on the releases page. For example, on an Apple Silicon Mac with the GitHub CLI signed in, download and verify the archive in an empty directory.

```sh
tag=v0.1.0-rc.1
archive="cairn_${tag#v}_darwin_arm64.tar.gz"
gh release download "$tag" --repo craigh33/cairn --pattern "$archive" --pattern checksums.txt
grep -F "  $archive" checksums.txt | shasum -a 256 -c - &&
  tar -xzf "$archive" && ./cairn --version
```

Use the matching archive for macOS, Linux or Windows on amd64 or arm64. See [release maintenance](CONTRIBUTING.md#releases) for versioning and retries.

Maintainers should enable **Allow GitHub Actions to create and approve pull requests** in Settings → Actions → General for the default workflow token. For private repositories with code scanning enabled, set the Actions variable `ENABLE_CODEQL` to `true` to scan Go and workflow files.

## Licence

Cairn is licensed under the [Apache License 2.0](LICENSE).
