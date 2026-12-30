# Module catalogues

A team can publish a decision such as [add columns before removing old ones](../../internal/repository/modules/testdata/catalogue/modules/go-standards/memories/decision.md).
A subscriber can search it locally and share it with selected providers.
Skills are optional.

[Try a pinned source or copy a one-note starter](../guides/community.md).

## Publish a decision

Start a clean repository for the audience you intend. Anyone with Git access can read all files and history, including modules they never select. Keep personal dotfiles in another repository.

```sh
cairn source init ./team --module go-standards --file decision=./migration.md --licence "Internal use"
cairn source init ./team --module go-standards --file decision=./migration.md --licence "Internal use" --approve CODE
cairn source check ./team --repo acme/team --author "Engineering" --licence "Internal use" --description "Team decisions"
```

The first command previews the destination, paths, contents, origins, restrictions and optional licence. Review scripts, redistribution rights and any detached content. Repeat the same command with the approval code. Changing or dropping the licence requires a fresh preview.

After saving, Cairn prints a README example for that module. The licence applies only to the example. Cairn leaves the README and Git history untouched. Commit the reviewed files before trying the setup command in a Git checkout. Use `source check` to generate an example for the entire catalogue with a repository address. The `--json` review omits the directory, licence and file contents.

* Omit content flags to create an empty module. Change `--module` to add a sibling.
* Use `--file [ID=]PATH` for Markdown, `--bundle DIR` for a complete skill and `--project NAME` to scope these inputs. Select individual portable entries with `--memory ID` or `--skill ID`. Select private notes explicitly with `--private ID`.
* Keep the same entry ID on edits. For a hand-edited file, preview `cairn source init ./team --module go-standards --repair`. Repair updates the changed revision after review. Adding a missing `extensions["cairn.content"]` checksum preserves the revision and timestamp of an unchanged entry.
* Use `--remove ID` to remove an entry. Replacing a skill also removes files missing from the new bundle. Review each `Remove file` path before approving. The `--json` preview reports the count in `removed_file_count` when files will be removed.
* `cairn source check . --json` reads the working tree, including uncommitted changes. It exits unsuccessfully on errors and reports problems without printing note bodies. Use `--path catalogues/team` to check a subdirectory and `--ref v1` to include a ref in the example.

## Subscribe

```sh
cairn source add acme/team --as team
cairn source add acme/team --as team --module go-standards,onboarding --to claude,codex
cairn module list
cairn module disable team/go-standards
cairn module enable team/go-standards
```

The first command lists modules. Preview the selection, then repeat with `--approve CODE` from that review. Enabling and disabling each use their own approval. Connect the providers separately with `cairn sync --to claude,codex --apply`. Review the clients' startup hooks when prompted. An approved provider may send memories to a hosted model.

Use a GitHub shorthand, credential-free HTTPS or SSH address, or explicit local path. Git uses existing credentials and SSH host verification. A Git path reads the committed revision. A plain folder reads the selected files and identifies them by digest. Only its local alias travels. Branches follow accepted updates. A tag or full commit pins the revision. Review the resolved branch and exact commit before approval.

One fetch serves the selected modules at a revision. Cairn reads Git objects without checking out the repository, running its scripts or loading submodules or LFS assets. The Git operation has a 90 second deadline and a 128 MiB object budget. History checks use at most 100,000 commits. The reader allows up to 256 modules, 4,096 files, 4 MiB per file and 64 MiB total. A skill also has limits of 1,024 files and 32 MiB.

## Format and ownership

The [catalogue schema](catalogue.schema.json) describes `cairn.modules.json`. The [example](../../internal/repository/modules/testdata/catalogue/cairn.modules.json) contains a memory-only module, a mixed module and a skills-only module.

```json
{
  "version": 1,
  "modules": [
    {"id": "go-standards", "name": "Go standards", "path": "modules/go-standards"},
    {"id": "onboarding", "name": "Onboarding", "path": "modules/onboarding"}
  ]
}
```

Each declared directory owns a [v1 content manifest](manifest.md) named `cairn.json`. Entries use `note` for a Markdown file and `skill` for a complete directory with `SKILL.md`. Paths are relative to that module. Settings, hooks and recursive subscriptions do not belong in these manifests. The reader checks distinct module IDs, disjoint directories, safe paths, case collisions and bundle references. It rejects links. A broken catalogue blocks that repository. An invalid skill can be skipped independently of a valid memory.

Without an index, exactly one `cairn.json` at the root or under [`.cairn/`](../../internal/repository/modules/testdata/legacy/.cairn/cairn.json) supplies a single `default` module. An explicit index takes precedence.

A subscriber's writable local library keeps its own entries. Its v2 manifest holds declared module choices under `plugins`. Identity is `alias/module/entry`. The same entry ID can occur in two modules. Snapshots, corrections, grants and provider installation receipts stay private. A restored configuration needs fresh approval before accessing a source.

## Optional skill delivery

Include `--skills` in the source preview to review the skill audience and capabilities. Only eligible personal bundles can install. Module and provider approvals, the skill's targets and each provider's filters must cover every client sharing that directory. If a client cannot preserve the scope or invocation policy, Cairn skips that destination. The name `cairn` is reserved.

| Personal directory | Required recipients |
| --- | --- |
| `.claude/skills` | [Claude Code](https://code.claude.com/docs/en/skills) and [Cursor](https://cursor.com/docs/context/skills) |
| `.agents/skills` | [Codex](https://developers.openai.com/codex/skills/), Cursor, [Kiro](https://kiro.dev/docs/skills/) and [Antigravity](https://antigravity.google/docs/skills/) |
| `.cursor/skills` | Cursor |
| `.kiro/skills` | Kiro |
| `.gemini/config/skills` | Antigravity |

Cairn checks ownership and file digests before updating or withdrawing a bundle. Pending replacements leave the accepted installation in place while approval still applies. Conflicts, edits or unexpected assets can require manual cleanup. A running session may need a reload. Manual copies are outside Cairn's control.

The [loopback check](../providers/check_recall.py) with `--modules-only` observed Claude Code 2.1.352 advertise a reviewed skill, read updated decisions and withdraw the skill in a fresh session after offline disable. Codex 0.179.0 received the permitted subset without that skill. Disposable filesystem tests cover all five provider paths. Discovery in other clients and model adherence remain unverified.

## Check a subscriber restore

Run the [subscriber walkthrough](../../internal/cli/source_test.go) from the repository root with Git on your path. It creates temporary homes and local Git remotes. SQLite runs by default. To run both stores, set `CAIRN_TEST_POSTGRES` to a [disposable database](../../CONTRIBUTING.md) with permission to create schemas.

```sh
go test -count=1 -v -run '^TestSourceModules$' ./internal/cli
```

1. Check first recall. The subscriber gets one local memory and two selected decisions. Only the subscription declaration changes in the portable checkout.
2. Refresh twice, then take the source offline. The updated decision stays available once per session. A new entry appears in `cairn module list --json` under `pending` and stays out of search and startup. The last approved skill survives a broken replacement. The backup has no changes.
3. Compare a [new config, backup restore and clean clone](../guides/backup.md). Local search works offline. A disabled module stays off. Approving the source alone or the agent alone cannot install a skill. After both approvals, check the permitted decision revision and the reviewed skill files.

These checks exercise startup responses and installed files. Client discovery and model behaviour need separate checks. For an independent trial, use the [first-use and returning-user walkthrough](../development/memory-walkthrough.md).

## Optional pull request check

Use a Cairn release that includes the source commands. This job validates the checkout without persisting Git credentials or publishing files.

```yaml
on: pull_request
permissions:
  contents: read
jobs:
  check:
    runs-on: macos-latest
    steps:
      - run: brew install craigh33/cairn/cairn
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - run: cairn source check . --json
```
