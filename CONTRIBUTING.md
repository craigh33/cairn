# Contributing to Cairn

Start from `main` and work on a branch. Keep each pull request focused on one change. Use [Conventional Commits](https://www.conventionalcommits.org/) for commits and the squash title so Release Please can prepare the changelog.

## Local setup

On macOS, run `brew bundle install`. On other systems, install Go as specified by `go.mod`, Make, pre-commit, Gitleaks, golangci-lint v2 and GoReleaser v2. CI and the pre-commit lint hook use golangci-lint v2.13.2.

```sh
make pre-commit-install
make lint
make test
make build
pre-commit run --all-files
```

Install both hook stages before contributing. The hooks check whitespace, final newlines and YAML, prevent direct commits to main, lint changed Go code, scan staged changes for secrets and check commit messages. CI runs the complete Go lint and test suite and builds a release snapshot.

## Review

- Use synthetic fixtures. Keep private memories, credentials and personal dotfiles out of the repository and logs.
- Add tests beside the implementation. Document changes to public Go APIs, CLI behaviour and provider support.
- Describe the change, its compatibility impact and how you verified it. Resolve review threads, check CI and squash merge with a Conventional Commit title.

## Maintainers

Run `make snapshot` to build the release packages locally. On Linux amd64, run `python3 scripts/check_archives.py` with Python 3.10 or newer to verify the six archives and run the extracted CLI in a temporary home. CI repeats the check against the release tag before uploading. Update [the packaged quick start](docs/releases/README.md) when changing CLI examples. Review the version and changelog in the Release Please PR. Merging that PR publishes a GitHub release and attaches the archives and checksums. See [release settings](README.md#releases) for repository configuration.

## Database checks

CI runs a separate race-enabled job with a temporary PostgreSQL service. To reproduce it, export `CAIRN_TEST_POSTGRES` with a connection string for a disposable database and run `go test -race -count=1 ./...`. The account needs schema creation privileges. The suite creates synthetic records and drops its temporary schema. Keep real credentials out of fixtures, logs and Git.
