# Portable manifests

Use UTF-8 JSON in `cairn.json` and keep content in separate editable files. JSON has a strict grammar, a standard Go decoder and a small reviewable schema. This replaces the draft YAML filename. A checkout can be restored without a database server. SQLite is the default private index.

The [schema](manifest.schema.json) describes the wire format. See the [valid checkout](testdata/valid/cairn.json) and [invalid rule](testdata/invalid.json). Validate the complete manifest before reading its paths. Reject unknown versions, duplicate IDs or paths, unrecognised fields outside extensions, absolute paths, traversal and links escaping the root. IDs are stable across edits. Paths use slash separators. An empty scope object means personal. An optional project is a logical identifier bound to a checkout on each machine. A directory narrows that project. Never promote an unbound project to personal.

## Project recognition

The optional `projects` array in v1 and v2 contains unique pairs of a `project` label and a `remote` fingerprint. Each fingerprint is a 64-character lowercase hexadecimal digest of the normalised Git host, non-default port when present and case-sensitive repository path. The manifest omits checkout paths, credentials and remote URLs. Complete library backups include the pairs. Selected configuration exports omit them. Older readers reject this field.

[Project recognition](../guides/projects.md#recognise-a-project) checks local Git configuration without fetching. A match suggests a label. Confirmation, skipped suggestions, checkout access and hook approvals stay on the local machine.

## Subscriptions in v2

A v1 library keeps working in place. Adding a [module](catalogue.md) backs up the existing manifest and changes the subscriber format to v2. The local entries and IDs stay in place. Each `plugins` declaration stores a repository alias, address, optional subdirectory, Git ref and selected modules. A local folder uses `local:ALIAS` with a separate machine binding. An empty provider list keeps the module private. Changing declarations cannot grant a machine access.

```json
{
  "version": 2,
  "entries": [],
  "plugins": [{
    "id": "team",
    "repo": "example/decisions",
    "ref": "refs/heads/main",
    "modules": [
      {"id": "build", "enabled": true, "providers": ["codex"]},
      {"id": "style", "enabled": false}
    ]
  }]
}
```

Use `cairn module list --json` to inspect status. The Go validators also check repository syntax, refs, unique aliases and selections. Publisher catalogues keep v1 entry manifests. External entries stay in private snapshots and never enter the subscriber's `entries` array during sync.

## Translation

An owned note can carry one optional `expiry` condition. Use an absolute `at` timestamp with zone, a local `release` tag, or a `branch` and distinct `target` in the note’s project. Cairn records a new `generation` when an operator changes the condition. The manifest retains the note for archive and backup. Checkout paths, verified Git objects, approvals and observed expiry state stay on this machine. A restored Git condition needs a new checkout review. Older clients that reject unknown fields cannot use a manifest containing temporary notes.

A project CLAUDE.md and an AGENTS.md in the same project can each produce an instruction with the same scope and content. Keep both origins until review. A Claude paths rule and a Kiro fileMatch rule both become a rule carrying its original activation, base and native metadata. Skip rendering when activation would change. Notes have no activation. A skill path represents a whole directory including SKILL.md, references, scripts and assets. Preserve file bytes and modes. Do not execute helpers.

The optional targets list restricts rendering. Absence leaves destination selection to the user. Tags support search. Keep untranslatable, safe provider metadata as namespaced string extensions and preserve portable source bytes. Keep raw private originals, local hashes, absolute paths, account identifiers, checkout bindings and credentials out of Git.

## Reconciliation and recovery

The optional `retired` array in v1 and v2 records owned note IDs, scope fingerprints, the last reviewed revision and fingerprints of known versions. It contains no note text, source paths or revision bodies. An ID can appear only once across active and retired entries. Complete backups carry these records. Selected exports omit them. Upgrade all readers before retiring a note. Older readers reject the unfamiliar field.

Match by ID and compare the last common content hash with both sides. Identical content is a no-op. Increment revision and UTC updated time on accepted changes. Reject stale writes. Divergent edits require explicit resolution, even if one timestamp is newer. Missing files do not imply deletion. An explicit removal must refer to the intended revision. Preserve native precedence and order within the recorded scope. Warn when another source would shadow the output.

To rebuild on a new machine, validate the manifest and relative content, bind each project, read selected files, then insert their IDs, revisions, origins and content into an empty local store in one transaction. A failed rebuild leaves the checkout untouched. Migrate future formats only with an explicit converter, a backup and validation of the complete result. Older readers reject unknown versions before writing.
