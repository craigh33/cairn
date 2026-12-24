# Back up and refresh Cairn

Open **Settings → Backup & automation** on Overview. Export creates a separate local library. Git backup publishes your current portable library to a working branch. Background sync refreshes local copies and approved subscriptions. Only an explicitly approved Git backup publishes to your repository.

## Export a new configuration

Choose **Export → New config**. The selection starts empty. Use **Space** to select individual memories, complete local skills, settings and references. **l** selects the local portable entries. **a** also includes settings and references. **x** clears the selection. Private notes and detached corrections each need a separate selection. Press **Enter**, choose a new or empty directory, review the file list and audience, then press **y** to write or **Esc** to cancel.

```sh
cairn config export ./team/.cairn --entry NOTE_ID --module team/style --settings
cairn config export ./team/.cairn --entry NOTE_ID --module team/style --settings --apply
```

| Selection | Result |
| --- | --- |
| No selection flags | An empty manifest |
| `--module local` | All portable local entries, including complete skills. Add settings or external references separately. |
| `--entry ID` | A portable entry with its original scope, restrictions and relative files |
| `--settings` | The validated version, theme and provider list |
| `--references` or `--module ALIAS/MODULE` | All references or just the selected modules, preserving enabled flags and intended recipients |
| `--pin` | Pin the selected references to accepted commits. Each repository needs a consistent reviewed revision with no pending changes. |
| `--all` | All portable entries, preferences and references |
| `--private ID` | Make a private note portable in the new library. With `--all` or `--module local`, its private revision replaces the older portable copy there. |
| `--correction ALIAS/MODULE/ENTRY` | Detach a correction as an attributed local copy. The original stays private. |

A reference can expose a private repository name. Anyone with the exported directory can read the selected files. Review them before sharing. Cairn checks for suspected secrets and unsafe paths, validates the staged library and leaves the current profile, Git index and agents alone. To distribute an original collection as a module, use `cairn source --help`.

A skill includes its whole directory. Move separate manifest entries outside that directory and update their paths before exporting the skill.

## Back up to a Git branch

Choose a repository you control. Use a private one for personal material. Configure SSH or HTTPS credentials through Git. Omit tokens and passwords from the URL. Replace the example remote with your own.

```sh
cairn repo set git@example.org:me/dotfiles.git --base main --branch cairn --path .cairn
cairn repo push --dry-run
```

Review the remote, branch, file changes and repository references. The backup includes manifest entries, their files and validated portable settings. It excludes unrelated dotfiles, upstream snapshots, unexported corrections, databases, local paths, approvals, hooks and schedule state. The destination stays in the local user profile. `cairn memory push` only writes to the local library.

Git backup and restore allow up to 8 MiB per file and 128 MiB of portable files in total. The Git fetch also has a 128 MiB limit including unrelated repository content. If an existing file conflicts with a backup path, even by case alone, move it or choose another backup path.

The preview prints a command for a direct push to the working branch. Use its approval code only after review.

```sh
cairn repo push --approve CODE_FROM_PREVIEW
```

For listed removals, add `--allow-delete`. Deleting a file leaves its Git history readable. Use `--json` for a machine-readable review without file bodies. A changed local selection or remote tip requires a fresh preview.

Cairn creates the working branch from the base or starts it in an empty repository. It works in a temporary bare repository, keeping your checkout, staged edits and unrelated files intact. It never force-pushes or updates the configured base. For a GitHub review, open a pull request from the working branch to the base. Further approved pushes to that branch update the same review.

If another client advances the working branch, inspect and reconcile its changes before repeating `cairn repo set` and previewing again. For authentication failures, repair Git access and retry the preview. Local recall remains available.

## Recover on another machine

Clone the working branch into a fresh directory and inspect the library.

```sh
git clone --branch cairn git@example.org:me/dotfiles.git ./recovered
cairn init --root "$PWD/recovered/.cairn"
cairn inventory --root "$PWD/recovered/.cairn"
```

To recover just the portable library, repeat `cairn repo set` on the new machine. Choose an empty destination outside the current library. Review the files and use the full commit from the preview or its JSON `commit` field.

```sh
cairn repo restore ./recovered/.cairn
cairn repo restore ./recovered/.cairn --apply --commit COMMIT_FROM_PREVIEW
```

If the working branch moves, the pinned restore stops before writing. Review the new preview. Using `--apply` alone restores the latest working branch commit.

To use the recovered library, set its path locally and refresh.

```sh
cairn settings set root "$PWD/recovered/.cairn"
cairn sync
cairn memory search KEYWORD
cairn module list
```

Local memories are available offline. Disabled modules stay off. Run `cairn source review ALIAS/MODULE` to check the saved host and selection before fetching. Follow the printed command to review the revision. For a local source, supply its folder on the new machine. Approve the source, then review `cairn sync --to PROVIDERS` before using `--apply` on this machine. Start a new provider session to check delivery.

## Opt into background sync

```sh
cairn schedule enable --every 15m --dry-run
cairn schedule enable --every 15m
cairn schedule status
cairn schedule pause
cairn schedule run
cairn schedule resume
cairn schedule disable
```

Choose a whole number of minutes from `1m` through `24h`. The per-user LaunchAgent on macOS, systemd user timer on Linux or scheduled task on Windows checks once per minute while available. The timer runs the installed executable with `schedule tick`. Use persistent machine settings and noninteractive Git access because login jobs may lack your shell environment.

Status shows the last attempt, last success, pending review count and next attempt. Changes include accepted module updates and retired memories. Pending reviews include edited skills that Cairn cannot safely replace.

With background sync active, **Needs retry** schedules another attempt after 1, 2, 4, 8 and then 16 minutes, capped at the selected interval. Each attempt reads the current selections and approvals. **Refresh already running** leaves the active run and its history alone.

**Needs review** keeps the normal interval. Check conflicts in Cairn and missing or changed startup hooks under **Agents**. Other agents can still receive updates. **Copied** counts updates to `.cairn`. [Compare agents](usage.md#compare-two-agents) to see which revisions reached their startup hooks.

Pause keeps the last approved view and stops scheduled retries. **Run now** works while paused or disabled. On an active schedule it resets the next attempt. Disable removes the user timer. After switching libraries, review and enable the schedule again to start a fresh run history. Manual `cairn sync` remains available.
