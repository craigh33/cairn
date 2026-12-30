# Cairn package guide

[Developer guide](../development/README.md) · [Storage](storage.md) · [Manifest](manifest.md) · [Catalogue](catalogue.md)

To [add a provider reader](#adding-a-provider), start with a fixture and a focused test. To change how memories travel, follow one project decision from [import](#a-transfer-through-the-system) to [agent search](#what-an-agent-can-see).

## Dependency direction

Arrows point from a Go package to a package it imports. This map shows the two entry paths, one example provider and both database drivers.

```mermaid
flowchart TD
    Main["cmd/main.go"] --> TUI["internal/tui"]
    Main --> CLI["internal/cli"]
    Main -->|openStore| Drivers["sqlite or postgres"]
    TUI --> CLI
    Drivers --> Repo["internal/repository"]
    CLI --> Repo
    CLI --> Service["pkg/service"]
    CLI --> Provider["pkg/provider/kiro"]
    Repo --> Service
    Provider --> Mapper["internal/mappers/kiro"]
    Mapper --> Models["pkg/models"]
    Service --> Models
```

* **Command or screen.** [main](../../cmd/main.go) passes the [Bubble Tea launcher](../../internal/tui/model.go) to [Cobra](../../internal/cli/settings.go). Running `cairn` opens the terminal app. The app uses `cli.SyncOverview` to count pending suggestions on the same connection as the memory refresh. The `cairn sync` command uses `cli.SyncMemories`. See the [routing](../../internal/cli/settings_test.go) and [terminal refresh](../../internal/tui/sync_test.go) tests.
* **Shared behaviour.** [Services](../../pkg/service/memory.go) define the small interfaces they consume, such as `Store`. Keep [identity](../../pkg/models/record.go) and [scope validation](../../pkg/models/example_test.go) independent of clients and storage. Public provider methods expose public types so [Go callers](../../examples/discovery/main.go) can use a reader without opening a database.
* **Storage.** `openStore` chooses [SQLite](../../internal/repository/sqlite) by default or [PostgreSQL](../../internal/repository/postgres) when configured. Both return `*repository.Notes` and use [internal/database](../../internal/database/database.go) for [migrations](../../db/migrations). The [dotfiles repository](../../internal/repository/dotfiles) handles the [portable manifest](manifest.md) and its files.
* **Skill bundles and file writes.** [internal/agentskills](../../internal/agentskills) validates shared skill formats. [filesystem.Plan](../../internal/filesystem/plan.go) confines file access to a root and checks for edits between preview and apply.

## A transfer through the system

In [TestProjectMemoryAccess](../../internal/cli/switch_test.go), the `garden` checkout has a memory topic called `decision.md` containing “Migration uses cedar”. Follow that decision through a refresh. Dotted arrows are separate actions the user chooses.

```mermaid
flowchart TD
    Topic["decision.md"] -->|Topic mapper| Note["Project note"]
    Note --> Compare{"CompareMemory"}
    History["Private note and last agreement"] --> Compare
    Compare -->|Unchanged| Keep["Keep local version"]
    Compare -->|Safe change| Save["CommitComparison"]
    Compare -->|Diverged| Review["cairn conflicts"]
    Save --> DB[("Private database")]
    DB -.->|memory push| Copy["Inactive .cairn copy"]
    Copy -.->|Approved user hooks| Context[Startup memories across projects]
    DB -.->|Export instructions| Active["Active guidance"]
```

1. [SyncMemories](../../internal/cli/sync.go) reads portable notes and, when Claude Code is enabled, its supported project topics. [SyncTopics](../../pkg/provider/claude/memory.go) uses the [Topic mapper](../../internal/mappers/claude/memory.go) to preserve the origin, scope and bytes. Cairn skips suspected secrets and constructs an inactive `models.Memory`. A [reviewed Markdown file](../../internal/cli/conflict_file.go) requires explicit selection for each import.
2. [observe](../../internal/cli/conflicts.go) calls [CompareMemory](../../pkg/service/conflict.go) with the incoming note, private version and last agreement for that source. An unchanged source adds no duplicate and preserves local edits. Divergent edits require [review](../guides/refresh.md#review-a-memory-conflict). A change of scope or restrictions blocks the write.
3. [CommitComparison](../../internal/repository/history.go) saves the change and agreement in one transaction. A stale revision rolls it back. See the [comparison](../../pkg/service/conflict_test.go) and [transaction](../../internal/repository/history_test.go) tests.

For manual imports, [PrepareImport](../../pkg/service/private_import.go) compares the selection in order. The [private report](../../internal/cli/private_report.go) and terminal share those decisions. A `PrivateImportConflictError` exposes each selected ID’s status and leaves the batch without a writable plan.

[Push a note](../../internal/cli/exchange.go) to make it portable or [share a copy](../../internal/cli/share.go) as active provider guidance. The private original stays inactive. [Comparison history](storage.md#memory-comparisons) stays in the database.

## What an agent can see

[Automatic provider sync](../../internal/cli/provider_sync.go) is a machine-wide opt-in. [PortableSync](../../internal/cli/portable.go) publishes eligible notes and confirms baselines before any hook becomes active. The private grant binds the selected providers, storage and exact revisions to this machine. [Delivery](../../internal/cli/delivery.go) rechecks the local grant, current copies and user hook before emitting labelled records across projects. Receipts record revision fingerprints after writing the response. They cannot attest to model behaviour. This mechanism gives no write access.

### Optional checkout access

[Switch agent](../providers/switching.md) supports Claude Code, Codex and Antigravity. [PrepareProjectSetup](../../internal/cli/project_setup.go) stages one checkout grant, deduplicates shared skill files and records separate hook choices for each client. It rechecks the entire selection before writing. This example connects a second agent to the `garden` checkout. The skill calls Cairn locally when the agent needs a decision.

```mermaid
sequenceDiagram
    participant D as Developer
    participant C as Cairn
    participant A as Agent
    D->>C: Preview switch with memory
    C-->>D: Project, files and count
    D->>C: Approve with --apply
    C->>C: Recheck plan and install skill
    opt Approved startup hook
        A->>C: Start session
        C-->>A: Approved preferences and hints
    end
    A->>C: Search for migration
    C-->>A: Migration uses cedar
    D->>C: Disconnect
    A->>C: Search again
    C-->>A: Access denied
```

* [PrepareSwitch](../../internal/cli/switch.go) previews `--with-memory`. Applying installs the skill and records approval for the checkout, project and library on this machine. Any process able to run Cairn there can use the grant. A hosted model may receive the results.
* On clients that support hooks, `--on-start` also installs a [startup hook](../../internal/cli/startup.go). `--capture` adds prompt capture to that setup. Cairn rechecks the receiving provider’s approval before returning preferences and any search or handoff hints. Note and handoff text require separate requests. See the [revocation](../../internal/cli/startup_test.go) and [Antigravity hook](../../internal/cli/antigravity_test.go) tests.
* [Agent search](../../internal/cli/agent.go) checks the [local grant](../../internal/cli/preferences.go) and returns at most five eligible project matches. Personal notes and other projects stay private. [Optional vault excerpts](../../internal/cli/vault_recall.go) require an approved, still-current source. `cairn agent disconnect` revokes access and hook approvals. Installed files and private notes remain.

## Private discussions

```mermaid
flowchart LR
    A[Selected paste or v1 export] --> B[Select and redact]
    B -->|Approve| C[(Private project discussion)]
    C --> D[Search and read]
    C -->|Select turns and anchor| E[Review question and payload]
    E -->|Check checkout, branch and approval| F[Plain text on stdout]
    F -->|User copies| G[Fresh agent session]
    G -->|Paste visible reply| H[Review speaker and parent]
    H -->|Approve| C
    C -->|Review one decision| M[Separate project memory]
    C -->|Review export| X[Private JSON file]
    C -->|Confirm deletion| T[Empty deletion marker]
```

The terminal app calls `internal/cli` for the current project and the review of a specific revision. [Thread and Turn](../../pkg/models/thread.go) describe the visible messages, attribution and parent links. [AppendTurns](../../pkg/service/thread.go) checks replays and prepares the next revision. The same service validates the [versioned JSON](../../pkg/service/testdata/thread.json) on import and export.

[SaveThread](../../internal/repository/thread.go) writes one complete revision using the same [schema](../../db/migrations/011.sql) on SQLite and PostgreSQL. Discussion search reads the project's current records directly. It never feeds ordinary memory search, provider startup or automatic preference capture. See [retention and backup limits](storage.md#private-discussions).

[Transfer review](../../internal/cli/thread_resume.go) runs in memory. An approved copy goes to standard output and has no delivery queue. [Decision promotion](../../internal/repository/thread_decision.go) checks the approved source and inserts the new note in the same transaction. Neither action copies other turns into the memory store. A [branch handoff](../../internal/cli/handoff.go) is an independent record with separate permissions.

## How a preference travels

```mermaid
flowchart TD
    A[Project memory] -->|Review| B[Private suggestion]
    P[Explicit request] -->|Capture enabled| B
    B -->|Choose recipients| C[Approved startup rule]
    B -->|Export| D[Inactive copy in .cairn]
    C -->|Export| D
    D -->|Review and restore| E[Suggestion on new machine]
    E -->|Choose recipients again| F[Approved startup rule there]
```

[Capture](../../pkg/service/preference_capture.go) recognises a single scoped instruction. Corrections start as private suggestions. [Review](../../internal/tui/project_preferences.go) pairs a suggestion with an approved rule. [Saving](../../internal/cli/preferences.go) rechecks access and revision before replacing the text for the same recipients.

[Transfer commands](../../internal/cli/preference_portable.go) check the checkout and revision before each write. The [portable format](../../internal/repository/dotfiles/preferences.go) excludes private IDs, note contents and recipients. See [storage](storage.md#project-preferences) for limits.

## Adding a provider

Start with a read-only capability. To see how Cairn reads Kiro steering files, run these tests from the repository root. They use temporary directories and need no agent installation.

```sh
go test -count=1 -run '^TestPersonalAndWorkspace$' ./pkg/provider/kiro
go test -count=1 -run '^TestKiroModes$' ./internal/cli
```

1. **Define the input.** [TestPersonalAndWorkspace](../../pkg/provider/kiro/provider_test.go) copies [personal](../providers/testdata/kiro/personal.md.txt) and [workspace](../providers/testdata/kiro/workspace.md.txt) fixtures into separate roots. The same filename must yield distinct IDs and scopes. For a new reader, add sanitised samples and an adjacent test for this boundary.
2. **Read and map.** Follow [Instructions](../../pkg/provider/kiro/provider.go) through [Inventory](../../internal/mappers/markdown/inventory.go) to [Mode](../../internal/mappers/kiro/steering.go). Put native fields in [internal/models](../../internal/models/kiro/steering.go), pure conversions in `internal/mappers/<tool>` and file discovery in `pkg/provider/<tool>`. Pass the caller’s context through I/O.
3. **Preserve restrictions.** Trace the [fileMatch fixture](../providers/testdata/kiro/match.md.txt) in [TestKiroModes](../../internal/cli/providers_test.go). Check that a valid pattern keeps its `fileMatch` activation and an invalid mode stays `unresolved` with a warning. Skip any write that would widen its scope. Keep rendering separate until the destination can preserve the rule.
4. **Connect the reader.** Implement the relevant [reader interface](../../pkg/service/import.go). The CLI uses [`transfer.reader`](../../internal/cli/import.go) to build an inventory and expects both instruction and skill readers.
5. **Make the provider discoverable.** For a new tool, add its name to [`config.Providers`](../../internal/config/settings.go). Define its supported capabilities and file markers in [discovery](../../internal/discovery/detect.go). Test [detection](../../internal/discovery/detect_test.go) separately from reading files. Record client versions and limitations in the [provider guide](../providers/README.md).

## Refresh and startup

On first launch, [the terminal](../../internal/tui/onboarding.go) collects the user's choices and displays the review. [`cli.StartProviders`](../../internal/cli/provider_sync.go) rechecks the plan, saves preferences, refreshes the local library and prepares the Overview before it connects any recipients. A private start skips the connection. If a refresh is already running or the database is unavailable, the user must review setup again.

The [startup planner](../../internal/cli/startup_context.go) chooses eligible records in order. The [response encoder](../../internal/cli/startup_response.go) measures whole records in the client's format and supplies the output bytes for delivery. Kiro receives text and the other clients receive JSON. A receipt requires a successful write.

```mermaid
flowchart LR
    T[Launch, manual sync or schedule] --> S[SyncMemories]
    N[Claude topics and portable notes] --> S
    G[Approved Git catalogues] --> S
    S --> D[(Private store)]
    D -->|Eligible local notes| P[.cairn]
    D -->|Accepted modules| F[Provider filters]
    P --> F
    F --> A[Local approvals and last good copy]
    A --> H[Startup hook]
    H --> R[Delivery receipts]
    S -->|After memories| K[Reconcile approved skills]
    P -->|Explicit approval| B[Git backup]
```

The [catalogue reader](catalogue.md) verifies one Git revision for the requested modules. [ModuleState](../../pkg/service/module.go) applies compatible updates and holds conflicts for review. [Delivery filters](../../pkg/service/delivery.go) narrow access by source, project and entry. Hook delivery and the [optional command](../providers/command.md) are separate. Startup never fetches Git data. [Backup and export](../guides/backup.md) select portable entries and references independently of runtime grants.

## Command contract

After [building](../../CONTRIBUTING.md#local-setup), run `./bin/cairn --help`. Keep JSON on stdout and diagnostics on stderr. Return 0 for success, 1 for an operational or validation error and 2 for invalid syntax. Redact credentials.

[Settings](../../internal/config/settings.go) resolve explicit overrides before environment values, then the machine profile and defaults. Portable settings contain the schema version, theme, ordered provider list and optional Claude topic import preference. Keep database connections and repository bindings local.
