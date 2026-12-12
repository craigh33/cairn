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

**Early development.** The CLI currently supports help and version reporting. Import, export and provider integrations are planned.

## Build from source

Use Go 1.26.6 or newer and Make.

```sh
make build
./bin/cairn --help
./bin/cairn --version
```

## Development

See [Contributing](CONTRIBUTING.md) for the toolchain and required Git hooks.

| Command | Purpose |
| --- | --- |
| `make test` | Run the Go tests without cached results |
| `make lint` | Run golangci-lint v2 |
| `make snapshot` | Build local archives and checksums in `dist/` with GoReleaser v2 |
| `make pre-commit-install` | Install pre-commit and commit message hooks |

The entry point is in `cmd/main.go`. CLI behaviour lives in `internal/cli`. As providers land, their public Go APIs will live in `pkg/provider`, with shared models in `pkg/models` and orchestration in `pkg/service`.

## Releases

Use [Conventional Commits](https://www.conventionalcommits.org/) for changes to `main`. A `feat:` or `fix:` commit contributes to the next version. [Release Please](https://github.com/googleapis/release-please) maintains a pull request with the version and changelog. Merging it creates the tag and GitHub release. GoReleaser then builds macOS, Linux and Windows archives for amd64 and arm64 and attaches them with SHA-256 checksums.

Maintainers should enable **Allow GitHub Actions to create and approve pull requests** in Settings → Actions → General for the default workflow token. For private repositories with code scanning enabled, set the Actions variable `ENABLE_CODEQL` to `true` to scan Go and workflow files.
