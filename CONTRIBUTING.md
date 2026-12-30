# Contributing to Cairn

Start from `main` and work on a branch. Keep each pull request focused on one change. Use [Conventional Commits](https://www.conventionalcommits.org/) for commits and the squash title so Release Please can prepare the changelog.

New to the codebase? [Build and test in isolation](docs/development/README.md) or follow a [project memory from import to agent search](docs/architecture/README.md#a-transfer-through-the-system) or [trace a provider reader](docs/architecture/README.md#adding-a-provider) with two fixture tests. The [package diagram](docs/architecture/README.md#dependency-direction) shows where each change belongs.

## Local setup

On macOS, run `brew bundle install`. On other systems, install Go as specified by `go.mod`, Make, pre-commit, Gitleaks, golangci-lint v2 and GoReleaser v2. CI and the pre-commit lint hook use golangci-lint v2.13.2.

```sh
make pre-commit-install
make lint
make test
make build
pre-commit run --all-files
```

Run `./bin/cairn` after building. The [discovery example](examples/discovery/main.go) runs without a database via `go run ./examples/discovery /path/to/project`.

Install both hook stages before contributing. The hooks check whitespace, final newlines and YAML, prevent direct commits to main, lint changed Go code, scan staged changes for secrets and check commit messages. CI runs the complete Go lint and test suite and builds a release snapshot.

## Review

- Use synthetic fixtures. Keep private memories, credentials and personal dotfiles out of the repository and logs.
- Add tests beside the implementation. Document changes to public Go APIs, CLI behaviour and provider support.
- For user-facing changes, update the relevant [task in the guide](docs/usage.md). Verify the steps from a fresh profile. Say what changes, who can read it and how to undo it. Link to [provider details](docs/providers/README.md) for client-specific limits.
- Describe the change, its compatibility impact and how you verified it. Resolve review threads, check CI and squash merge with a Conventional Commit title.

## Maintainers

Run `make snapshot` to build the release packages locally. On Linux amd64, run `python3 scripts/check_archives.py` with Python 3.10 or newer to verify the six archives and run the extracted CLI in a temporary home. CI repeats the check against the release tag before uploading. The Linux archive and native macOS and Windows jobs install the executable in a temporary home, remove the original and exercise SQLite. Synthetic profiles check Claude topic sync, reviewed imports for the other four providers, private edits, conflicts and a second machine restored from only `.cairn`. These checks run without agent clients or accounts. Update [the packaged quick start](docs/releases/README.md) when changing CLI examples. Review the version and changelog in the Release Please PR. Merging that PR publishes a GitHub release and attaches the archives and checksums.

### Releases

The [macOS workflow](.github/workflows/macos.yaml) checks native installation on pull requests that change Cairn, its dependencies or the installation tests. You can also run it manually. Release builds run the Linux and Windows checks and cross-compile both Mac binaries.

Maintainers should enable **Allow GitHub Actions to create and approve pull requests** in Settings → Actions → General for the default workflow token. CodeQL runs automatically on public repositories for Go and GitHub Actions. On a private repository with code scanning enabled, set the Actions variable `ENABLE_CODEQL` to `true`.

Each successful push to `main`, including documentation changes, builds a candidate from the pushed commit. Each candidate’s changelog links the tagged commit and its merged pull request. A direct push shows the commit and its subject. Only a stable release changes the root version in `.release-please-manifest.json`. Leave this file to Release Please. Review its PR for the version, changelog and green checks before merging. A stable merge publishes only the stable tag and binaries.

The first series starts at `v0.1.0-rc.1`. The suffix counts first-parent commits since the last stable manifest update, starting with the introduction of the candidate workflow. Multiple commits in one push or failed checks can leave gaps. The next series starts at 1. Fixes and documentation target the next patch, features target the next minor and breaking changes target the next major (minor before 1.0). A stable `Release-As` footer overrides that target. The stable changelog continues from the last stable manifest version, ignoring candidate tags.

Use the original Actions run to retry a failed build. The same commit computes the same candidate tag. A tag pointing elsewhere fails the run. An interrupted draft upload can resume. Published candidate assets stay unchanged. Dispatching CI Release on main rechecks the current commit. Check the candidate release on GitHub and use the SHA-256 checksums in its assets.

If the original workflow cannot start and a verified candidate tag already exists, dispatch **CI Release** on `main` with `recover_tag` set to that tag. Cairn checks the main first-parent history and validates the candidate number against its original commit. This recovers the tagged binaries and changelog without refreshing the stable PR or proposing an older formula.

### Homebrew release reviews

The [Cairn tap](docs/releases/homebrew.md) lives in this repository. After verified binaries are published, CI Release calls the Homebrew workflow. It checks the tag target and release digests, generates one formula and tests it on Linux with read-only permissions. Only the proposal job can push a review branch and open or update its pull request. The repository's default Actions token is sufficient. No cross-repository token is required.

Each candidate gets its own branch, such as `automation/homebrew-cairn-v0.2.0-rc.59`. Expect one commit from `main` changing only `Formula/cairn-rc.rb`. Once a newer verified candidate has an open PR or has landed on `main`, the workflow closes older, unmodified bot PRs. It leaves drafts, forks and maintainer edits for manual review. Stable releases keep `automation/homebrew-cairn`.

Check the linked release, verification run and file list before approving a bot run or merging. For tap changes, CI regenerates both formulas from the verified releases once. Linux and macOS then install both channels from that exact Git revision. For each changed formula they also test the upgrade from the PR base when that version exists. A push changing only `Formula/` still publishes a candidate. It skips the automatic formula refresh to prevent an endless sequence of release PRs.

To retry a failed handoff, dispatch **Homebrew** from `main` with the published tag. For example, use `gh workflow run homebrew.yaml --ref main -f tag=v0.1.0-rc.5` while that candidate is current. This verifies the release again without republishing it. A retry reuses the same candidate branch and open PR. A newer version on `main` or in review blocks a downgrade.

## Database checks

CI runs a separate race-enabled job with a temporary PostgreSQL service. To reproduce it, export `CAIRN_TEST_POSTGRES` with a connection string for a disposable database and run `go test -race -count=1 ./...`. The account needs schema creation privileges. The suite creates synthetic records and drops its temporary schema. Keep real credentials out of fixtures, logs and Git.
