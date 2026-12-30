# Developer guide

[Documentation](../README.md) · [Task and command index](../usage.md) · [Package guide](../architecture/README.md) · [Contributing](../../CONTRIBUTING.md)

## Run a local build in isolation

Install the [build tools and hooks](../../CONTRIBUTING.md#local-setup). From the repository root, use this macOS or Linux example to save a synthetic note and read it back with a second invocation. It needs no agent, account or Git remote.

```sh
make build
(
  set -eu
  binary="$PWD/bin/cairn"
  scratch=$(mktemp -d)
  cd "$scratch"
  echo "Temporary library in $PWD"
  env -i HOME="$PWD" PATH="$PATH" "$binary" memory add --project garden "Water the cedar on Tuesdays."
  env -i HOME="$PWD" PATH="$PATH" "$binary" memory search --project garden --json cedar
)
```

Look for the cedar note under `garden`. A search without `--project garden` defaults to personal notes. The commands use a fresh home and leave out the caller’s database and library overrides. Delete the printed temporary directory after inspecting the result.

When testing interactive flows, use a disposable account or VM and synthetic agent profiles. Changing only `--root` changes the portable library. The database, machine permissions and agents have their own locations. Never point tests at everyday profiles or run imported scripts.

## Find the code for a change

The [dependency diagram](../architecture/README.md#dependency-direction) shows how the terminal app and command line share operations. For a concrete example, trace [one memory through the system](../architecture/README.md#a-transfer-through-the-system).

| Change | Implementation | Regression tests |
| --- | --- | --- |
| CLI syntax and dispatch | [Root help](../../internal/cli/root.go) and [command registration](../../internal/cli/settings.go) | [Routing](../../internal/cli/settings_test.go) |
| First launch and file review | [Onboarding](../../internal/tui/onboarding.go) and [source discovery](../../internal/tui/discovery.go) | [First choices](../../internal/tui/onboarding_test.go) and [private imports](../../internal/tui/import_notes_test.go) |
| A provider reader | [Add a provider](../architecture/README.md#adding-a-provider) and [map native files](../../internal/mappers) | [Kiro reader](../../pkg/provider/kiro/provider_test.go) and [scope checks](../../internal/cli/providers_test.go) |
| Sync and conflicts | [Refresh](../../internal/cli/sync.go), [compare](../../pkg/service/conflict.go) and [commit](../../internal/repository/history.go) | [Comparison](../../pkg/service/conflict_test.go) and [transaction history](../../internal/repository/history_test.go) |
| First connection and startup | [Terminal choices](../../internal/tui/onboarding.go), [`StartProviders`](../../internal/cli/provider_sync.go) and [response encoding](../../internal/cli/startup_response.go) | [First launch](../../internal/tui/onboarding_test.go), [connection plan](../../internal/cli/provider_sync_test.go) and [byte limits](../../internal/cli/startup_context_test.go) |
| Selection and delivery | [Filters](../../pkg/service/delivery.go), [delivery](../../internal/cli/delivery.go) and [checkout setup](../../internal/cli/project_setup.go) | [Provider sync](../../internal/cli/provider_sync_test.go) and [project access](../../internal/cli/switch_test.go) |
| Module subscriptions | [Catalogue](../../internal/repository/modules) and [module state](../../pkg/service/module.go) | [Subscribers](../../internal/cli/source_test.go) and [authoring](../../internal/cli/source_author_test.go) |
| A private discussion | [Turn validation](../../pkg/service/thread.go) and [transfer review](../../internal/cli/thread_resume.go) | [Transfer approvals](../../internal/cli/thread_resume_test.go) |
| SQLite or PostgreSQL | [Schema migrations](../../db/migrations) and [database setup](../../internal/database/database.go) | [Migration checks](../../internal/database) and [repository tests](../../internal/repository) |

## Choose a focused check

Pass a test name for a single case or a regular expression for related cases. Omit `-run` and its pattern to test the entire package.

```sh
go test -count=1 -run '^(TestFirstChoice|TestReviewedFileWithoutProviders|TestConnectAfterStartingWithoutProviders|TestPrivateImportFocusesNewlySavedNote)$' ./internal/tui
go test -count=1 -run '^(TestReviewMemorySharing|TestProjectMemoryAccess)$' ./internal/cli
go test -count=1 -run '^TestCommitComparison$' ./internal/repository
```

After `make build`, these [CI checks](../../.github/workflows/ci-build.yaml) exercise cross-provider file transfer and private discussions with synthetic data. The default invocations need no client credentials.

```sh
python3 -B docs/providers/check_profiles.py
python3 -B docs/providers/check_threads.py
```

- For database changes, use a [disposable PostgreSQL database](../../CONTRIBUTING.md#database-checks) with the race detector. Check [migrations and rollback](../architecture/storage.md#upgrades-and-concurrent-edits).
- For a change in client behaviour, separate [startup input](../providers/switching.md#user-hook-check), skill discovery and actual model responses. A scripted reply verifies the request. It cannot confirm that a model used the note.
- For setup or sharing, run the [first-use and return walkthrough](memory-walkthrough.md). Record help given during the trial.
- For community sources, [observe a first-time author](community-walkthrough.md) finding, adapting and publishing a note for a fresh subscriber.
- For packaging, follow the [archive checks and release procedure](../../CONTRIBUTING.md#maintainers). The [packaged guide](../releases/README.md) travels outside the repository and needs absolute web links.

## Update the right documentation

| If you changed | Update |
| --- | --- |
| A command, shortcut or menu | The matching [task](../usage.md). Include the effect, audience, cancellation and recovery steps. |
| A provider or import format | [Provider support](../providers/README.md), the provider page and [sanitised examples](../providers/testdata) |
| A persistent format | [Storage](../architecture/storage.md), [manifest](../architecture/manifest.md) or [catalogue](../architecture/catalogue.md), including its schema and fixtures where applicable |
| Package responsibilities | [Package guide](../architecture/README.md) and the source links above |

Prefer a link to an existing procedure over a second copy. Check relative links from the page’s directory, including heading fragments. Keep published links usable when moving a section. Run the [full checks](../../CONTRIBUTING.md#local-setup) before opening a pull request.
