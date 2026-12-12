# Working on Cairn

Read [Contributing](CONTRIBUTING.md) and the [package guide](docs/architecture/README.md) before changing the CLI or library.

- Work on a branch off main. Use Conventional Commits, a focused PR and a squash title that describes the change. Check the Actions result before merging.
- Install both Git hooks with `make pre-commit-install`. Run `make test`, `make lint`, `make build` and `pre-commit run --all-files`. Check `make snapshot` when build targets or dependencies change.
- Prefer concrete Go types. Define small interfaces where consumed and pass context through I/O. Keep public signatures usable outside the module. Document exported identifiers, format with golangci-lint fmt and check returned errors.
- Pair source with adjacent `*_test.go` files. Use external test packages, parallel tests with isolated temporary directories and local fakes. Keep sanitised fixtures under `testdata/`. Never run imported scripts or use a developer’s live agent state for tests.
- Preserve origin, scope and activation. If a provider cannot represent a restriction, explain the mismatch and skip that write. Update the relevant provider guide when evidence changes.
- Keep private notes, local bindings, credentials, databases and generated releases out of Git. Record acceptance evidence and remaining gaps in Linear.
