# Cairn package guide

Cairn is one Go module. A command line application and third-party programs use the same domain types. This is the target layout. Add packages when a capability needs them.

| Location | Owns |
| --- | --- |
| `cmd/main.go` | Read configuration, select the database, construct providers and repositories, inject them into services, run the CLI and close resources |
| `pkg/models` | Portable records, identity, scope, kind and validation |
| `pkg/service` | Discovery, selection, revisions, conflict decisions, import and export. Define small interfaces here where consumed |
| `pkg/provider/<tool>` | Concrete standalone constructors and native discovery, reading or rendering for one tool |
| `internal/cli` | Cobra command tree, flag parsing, JSON output, exit codes and shared workspace operations |
| `internal/tui` | Bubble Tea v2 event loop, Bubbles editors and Lip Gloss terminal views |
| `internal/config` | Typed TOML preferences, private profile, precedence and conflict checks |
| `internal/models/<tool>` and `internal/mappers/<tool>` | Private wire formats and pure conversions |
| `internal/agentskills` and `internal/filesystem` | Shared skill parsing and validation, confined file access, backups and atomic replacement |
| `internal/repository/{dotfiles,sqlite,postgres}` | Portable tree and local state implementations |
| `internal/database` and `db/migrations` | Connections, transaction boundaries and versioned SQL |

## Dependency direction

Services consume canonical models and small capabilities, such as a memory reader, a skill renderer or a revision store. A reader need not implement a writer. Core packages cannot import SQL drivers, the CLI or concrete providers. A public provider may use internal helpers, but its signatures must only expose accessible types. A Go caller can construct a provider without opening a database. See the [public model example](../../pkg/models/example_test.go).

## A transfer through the system

1. The CLI resolves a selected checkout and asks the Claude provider for scoped input. The provider discovers a rule file. Its mapper preserves the relative base and paths while converting native data to a canonical rule.
2. The import service checks identity and revisions. It proposes a reviewable change to the dotfiles manifest and content. The portable repository applies approved files. The local index records private source paths and hashes.
3. A Codex renderer can express unconditional scoped instructions through AGENTS.md. A Claude paths filter may have no equivalent. In that case the service reports the affected rule and skips that output. Keep the original rule for a compatible destination.
4. Diff and apply use the same plan. Apply verifies baselines again, backs up changed files outside the checkout and preserves unrelated data. Repeating a successful operation produces an empty plan.

## Command contract

Run `go run ./cmd --help` to see the available surface. The planned workflow is init, memory add/list/show/search/update, scan, import, diff, apply and doctor. Support JSON on stdout for automation. Send diagnostics to stderr. Exit 0 means success, 1 an operational or validation failure and 2 invalid syntax. Wrap errors for callers and redact credentials.

Explicit flags override environment settings, followed by the machine profile and built-in defaults. Portable settings hold only a schema version, theme and provider order. The terminal calls the same memory services and file planning code as the scripted commands. SQLite is the offline default. PostgreSQL requires an explicit driver and connection. Never take a database connection or a local checkout binding from a portable file. See the [format decision](manifest.md).

## Adding a provider

Start with a [provider guide](../providers/README.md) and inert fixtures. Implement the public reader and pure mappers separately. Add a renderer only for verified capabilities. Exercise discovery, precedence, a lossy case and repeat operations in adjacent tests. Document the client version, surface, expected readers and limitations.
