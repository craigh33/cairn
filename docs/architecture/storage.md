# Local storage and recovery

Cairn creates a private SQLite file at `~/.local/state/cairn/cairn.sqlite` by default. Use `cairn settings set sqlite_path /absolute/path/to/cairn.sqlite` to change the default. Keep this file outside your dotfiles checkout. New directories are owner-only and new files use mode 0600 where supported. Existing files retain their permissions. The database is unencrypted. Protect backups as carefully as the source.

For PostgreSQL, configure a service in `~/.pg_service.conf` and keep authentication in your PostgreSQL credentials file. Select it with `cairn settings set postgres_service myservice` and `cairn settings set driver postgres`. To return to SQLite, use `cairn settings reset driver`. Changing drivers or files leaves your old database in place.

`CAIRN_DRIVER` and `CAIRN_DATABASE` override the local profile. The settings display masks an external connection. Use a dedicated database with permission to create tables and indexes. Never commit credentials. Explicit `--driver` and `--database` flags override environment values. Use a path for SQLite and a DSN for PostgreSQL. The CLI reports generic connection errors.

## Git backup history

The private file `~/.local/state/cairn/repo.json` binds [one-way Git backups](../guides/backup.md) to this machine's library and database. Keep it out of Git. When a backup creates or advances a working branch, Cairn records two optional fields in this file.

| Field | Value |
| --- | --- |
| `pushedAt` | The push completion time as a Unix timestamp in whole seconds since 1970-01-01 00:00 UTC. |
| `pushedBranch` | The branch that received the push, including any one-off `--branch` override. |

Saving the same binding retains the last push. Saving a binding with a different library, database, repository, folder, base branch, working branch or GitHub review mode clears it. This record covers the Git push only. Check GitHub separately for pull request creation or merge.

Older bindings without these fields still work. Cairn shows no recorded push until the next branch update. If the binding is unreadable or belongs to a different library, Cairn reports that the history is unavailable. Older versions that understand the binding ignore the extra fields and may drop them when rewriting the file.

## Subscriptions and startup delivery

Schema 8 adds a store identity and versioned module records keyed by library, repository alias and module. A single database transaction checks the expected versions of all records in a refresh batch. Accepted entries, the previous version, local corrections and pending items stay in private state. The private profile contains local approvals, last approved content and hook receipts. Protect this directory like the database. Keep both out of Git.

A startup hook reads local permissions and the latest approved revision for the calling agent. A database outage permits a verified local copy. A changed identity, missing approval or mismatched content prevents delivery. Local edits withdraw affected records after the database accepts the changes and before commit. A rejected revision leaves approval intact. An interrupted commit or publication can withhold a note until the next successful refresh. Changes on other machines only become visible after reconnection.

After a successful hook response, the private delivery receipt records the fingerprint and revision number per qualified entry for that agent and approval generation. Older fingerprints still identify a current revision. If an old fingerprint differs and no number was recorded, the previous revision is unknown.

Project setup saves a private checkout hint with the project label and checkout and storage identities. Cairn can use it to recognise a returning checkout. Access still requires a matching grant and active local binding. The hint and receipts stay outside the portable library.

## Memory comparisons

Schema 9 records accepted versions in `cairn_revisions` in the same transaction as the note or subscription. A module’s private sequence is independent of its published revision. The upgrade starts with each existing local note and leaves the store identity unchanged. A subscription starts with its approved snapshot. Private history stays out of Git, search, startup responses and ordinary note backups. Full database backups include it. [Review or clear previous versions](../guides/memories.md#review-memory-history) before removing a subscription.

Schema 7 adds a private history row per source and memory. Existing comparison hashes still protect private changes. Cairn records a full base when the two copies agree, a safe refresh succeeds or you approve a version.

The private database holds the accepted source text, identity, fingerprint and review revision. It keeps independent records for the portable checkout, Claude topics and manually selected Markdown files. Explicit file imports store a hash of the location. Deletion removes the base text and retains the fingerprint and revision to suppress unchanged imports. A conflict decision updates the private memory and agreement in one transaction. History stays out of portable exports, agent results and note backups.

Explicit provider exports use separate history channels outside automatic import. Each record binds the memory and provider to a hash of the store identity, destination path, directory identity and scope. Cairn checks the marked block against the last approved digest and rechecks the whole file under a temporary `.cairn-guidance.lock` directory. It confirms the private agreement after verifying the written bytes. If an export stops unexpectedly, check that no export is running before removing an empty lock directory and reviewing again.

`memory pull` uses the same comparison as `sync`. If the checkout is unchanged, sync quietly preserves a private edit or deletion. Pull reports a conflict so the user knows the requested copy was not restored. A successful pull commits the note, source agreement and checkout fingerprint together. A failed write leaves all three unchanged for retry.

If you move the portable library and keep the private database, Cairn checks deleted note IDs against fingerprints from earlier checkouts. An exact match stays deleted. A different version of the same note requires [review](../guides/refresh.md#review-a-memory-conflict). This check gives the new checkout no authority to update a live note. A fresh database has no deletion history and imports the portable copy normally.

After upgrading from 0.1.0, Cairn uses the saved checkout fingerprint to recognise a deleted copy. That version did not retain the deleted private revision. A private edit can still appear under **Needs review** even when the portable copy is unchanged. Choose **Mine** to retain the edit and acknowledge that copy.

After conflict review, the private revision may be ahead of the checkout revision. Cairn compares incoming revisions with the last accepted checkout revision. An older checkout requires review even if the text matches. If the text matches and the checkout revision is newer than the private revision, Cairn brings the private revision up to date so the next edit can be pushed.

## Library retirement

Schema 10 records each retired ID and any unfinished portable cleanup in the same transaction that removes the owned memory. An insert reserves the same ID until its transaction completes. Local removal leaves the portable entry intact. [Retirement](../guides/memories.md#retire-a-memory) also replaces the portable entry with a record and removes the checked file. Interrupted cleanup resumes on `cairn sync` with the original library. Keep the database and portable library together when upgrading or rolling back.

Note backups carry retirement records for their scope. A restore also checks the current library and private database. A machine with only a pre-retirement backup cannot recognise a later retirement until it receives a current library. The private revision stream stays out of portable backups.

## Personal defaults

Personal defaults, checkout exceptions and recipients share a revisioned record in `cairn_preferences` in the configured database. A random ID in `~/.local/state/cairn/defaults/` selects the record for that storage profile. Keep this directory private. Copying only `.cairn` or connecting a new machine to the same database leaves defaults behind. Switching back to the original profile restores access.

Each approval includes the project, library, checkout path and directory identity. A replacement checkout needs fresh approval. Disconnecting pauses delivery. Reconnecting startup resumes it unless you turn the default off in that checkout.

## Project preferences

Schema 6 adds a revisioned list per checkout, project and library binding in SQLite and PostgreSQL. Read-only previews of schema 5 report an empty list.

A single conditional write checks the previous revision. An edit clears recipients. Removing the last item keeps the revision to reject stale approvals. The configured database is trusted and contains the rule text, source agent and approved recipients. Protect write access because approved rules can reach a model with developer priority. Local grants control startup and capture per provider. Memory backups omit preferences.

An explicit export writes one inactive copy to `.cairn/projects/<project>/preferences.toml`. Each entry contains wording, source and optional correcting provider. The file accepts up to 64 rules and 64 KiB. It sits outside the note manifest, search and automatic imports. Restore creates a private suggestion without recipients. An existing match retains its original approvals. Removing a copy leaves local rules and Git history intact.

Opening Project preferences checks up to 128 project notes in ID order. It skips oversized records and groups matching suggestions in memory. Saving or hiding a suggestion records a private digest of the wording for that checkout in `cairn_note_baselines`. This keeps a reviewed suggestion from resurfacing. Selecting a note in Memories still allows manual review.

Exports and removals briefly reserve the library with an empty `.cairn-preferences.lock` directory. A competing writer must preview again. After an interrupted write, check that no preference write is still running, inspect the saved copies and remove the empty lock directory before retrying.

## Private handoffs

The schema 5 handoff table stores each branch under a digest of its checkout approval and full local branch ref. Each record includes the revision, short summary, base commit and a worktree digest when comparison succeeds. Clearing a handoff preserves the revision to reject stale writes. Legacy summaries remain separate for explicit local review. If Git metadata is unavailable, explicit commands use a separate unassigned checkout record.

Cairn compares staged entries, tracked files and untracked files outside repository ignore rules. For a tracked relative symlink to a tracked regular file in the same index, Cairn compares the link text without following it and counts those bytes towards the shared limit. For each Git submodule it compares the recorded commit, the checked-out commit and the same file state recursively. Empty and absent submodule directories are distinct. The checkout and all submodules share a limit of 2,048 entries and 16 MiB of file data. Startup allows 250 ms. Explicit review, save and clear retry a timed-out comparison once with a two-second budget. An incomplete comparison or unsafe link leaves the handoff readable and prevents a branch update. No paths or diffs are saved.

Handoffs stay out of ordinary search, portable notes, note backups and Git. Anyone with access to the database can read them. Startup advertises only the current branch's availability and any comparison warning.

## Private discussions

Schema 11 stores one current record per project and thread UUID. Each turn has a stable UUID, a one-based position, a speaker (`user` or `agent`), an origin and visible text. A parent points to an earlier turn, so different replies can share a parent. The original stream label (`source_id`), one-based source position and RFC 3339 timestamp (`at`) are optional. Cairn leaves missing timestamps unset. Supplied source positions must increase within each origin and stream.

The [v1 JSON export](../../pkg/service/testdata/thread.json) holds one thread, including its revision and code blocks. Limits are 160 UTF-8 bytes for the title, 64 KiB per turn, 256 turns and 1 MiB for the complete encoded record. Review exports as private data. Identical replays preserve local question status and redactions. Changed or reordered messages require review. A write replaces the entire record only at the expected revision.

For an inferred project name, the private row also stores a digest of the checkout path and directory identities. A different checkout needs an explicit project binding to see that discussion. The digest stays out of exports. A reviewed import sets the receiving checkout's scope.

Discussions stay in the database until deleted. Cairn keeps no searchable history of edited titles or redacted content. Redaction replaces the text with `[redacted]` and retains its identity and links. Deletion clears the payload and retains only the scope, ID and revision to prevent replay. Neither operation securely erases database pages, transaction logs, prior exports or backups.

Full database backups include private discussions. Ordinary note backups, portable `.cairn` files, Obsidian, handoffs and automatic agent access exclude them. Any separately shared or promoted text has its own lifecycle.

## Managed configuration

The portable manifest stores provider names in `cairn.managed` separately from activation and target restrictions. Machine-local SHA-256 hashes under `~/.local/state/cairn/managed/` identify the last approved content for each library, scope, destination, record and path. Absolute paths and previous content stay out of the manifest. Approved replacements save the original bytes under `~/.local/state/cairn/backups/`. Treat this directory as private.

Adoption records identical source files locally. Restoring a library on a new machine requires approval before establishing trust. If the active files were written but the hashes could not be saved, repeat the review to approve the matching files.

## Upgrades and concurrent edits

**Back up the full database and matching library before upgrading or changing channels.** A normal launch or `cairn sync` can apply the upgrade automatically. Schema 12 indexes deletion checks by memory ID. Private discussions require schema 11. Versions 0.4 and 0.5 use schema 10, version 0.3.0 uses schema 8 and version 0.1.0 uses schema 4. Version 0.2.0 uses schema 7 and rejects manifest v2. Older versions cannot open a newer schema. To go back, restore the matching database, library and settings from before the upgrade.

1. Close Cairn and pause agent hooks and other writers. Check `cairn --version` and `cairn settings list` for the active driver, database and library. Check any masked connection override separately.
2. Keep private copies of your portable library and machine settings, including `profile.toml` and `defaults/` under `~/.local/state/cairn/` if present.
3. Back up the database as described below. A [note export](#transfer-and-recovery) covers one scope and omits comparison history, preferences, handoffs and discussions. Some builds, including 0.2.0-rc.52, can upgrade the database when you run `cairn memory backup`.

### SQLite

Run these commands in a new private directory outside Git with SQLite 3.27 or later. Substitute your configured path if it differs.

```sh
sqlite3 -readonly "$HOME/.local/state/cairn/cairn.sqlite" "VACUUM INTO 'cairn-before.sqlite'"
sqlite3 -readonly cairn-before.sqlite 'PRAGMA integrity_check; SELECT MAX(version) FROM cairn_schema; SELECT COUNT(*) FROM cairn_notes;'
```

Check for `ok`, the expected schema version and the total note count across all projects and personal notes. Keep the snapshot untouched.

### PostgreSQL

Use [pg_dump](https://www.postgresql.org/docs/current/app-pgdump.html) in custom format on the dedicated database. Restore with [pg_restore](https://www.postgresql.org/docs/current/app-pgrestore.html) into a new, empty database. Check for errors and compare the schema version and note count with the original using the two `SELECT` queries above.

### Rolling back

Preserve the upgraded database and library. They contain changes made since the backup.

1. In a separate profile, restore the pre-upgrade library and settings. Version 0.1.0 rejects the empty provider list newer versions allow. If the older binary predates the light and dark themes, [reset the theme](../guides/configuration.md#preferences-that-travel-with-you) with the newer binary before switching.
2. Set `sqlite_path` to a working copy of the snapshot or `postgres_service` to the restored database. Check the target with `cairn settings list`, including any environment overrides.
3. Use the older binary to verify a familiar note in each scope before resuming work.

When rolling back to 0.1.0 or 0.2.0-rc.66, keep the portable library at its original absolute path. Those versions can reimport deleted notes after a move. If you cannot preserve that path, verify the restored notes with `memory list` and `memory search` before opening the terminal app or running `sync`.

### Concurrent edits

Each writable open applies pending embedded SQL scripts in one transaction. An unsupported newer schema or failed migration stops the operation. PostgreSQL uses a transaction advisory lock to serialise schema changes. SQLite uses one connection per process with a five-second lock wait. PostgreSQL uses the server's transaction and lock settings. Updates and deletes compare the supplied revision in the write itself. If another writer wins, inspect the new record before retrying.

A preference suggested from a memory keeps a copy of the rule, its source and the reviewed note ID and revision. Approval and later edits belong to the preference. Older release candidates may reject unfamiliar sources or discard this history when saving preferences.

## Transfer and recovery

Use `memory backup [--project NAME [--directory PATH]] NEW_DIRECTORY` once per exact scope. The target must be new. Check for the final `cairn.json` before relying on a backup. Remove any incomplete directory only after inspecting it. Copy the complete tree to the destination. Run `memory restore DIRECTORY` with an empty database, or one without overlapping IDs. The reader accepts v1 notes, leaves files alone and inserts the complete batch transactionally. On any conflict, inspect the destination and retry with a fresh database. Verify project notes with `memory list --project NAME --json` and directory-restricted notes with `memory show --json ID` before replacing any original data.

Run `go test -race -count=1 ./...` with `CAIRN_TEST_POSTGRES` set to a disposable database to exercise the same CRUD and rollback contract as SQLite, plus bidirectional transfer. Tests create tables and synthetic data. Local runs without the variable use SQLite only. CI runs the complete suite against a disposable PostgreSQL 18 service and SQLite, including six simultaneous schema initialisers.
