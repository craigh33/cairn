# Back up and refresh Cairn

[Documentation](../README.md) · [Task index](../usage.md)

Open **Settings → Backup & automation** or press **b** on Overview. The list shows your position and the current section. Use **Page Up** and **Page Down** to move through it or **Home** and **End** for the first and last entries. Press **Enter** to open the selected action.

| Section | What you can do |
| --- | --- |
| **Publish** | Export a separate local configuration, publish a module or refresh shared pins. |
| **Back up** | Choose a Git destination, preview a one-way snapshot or configure two-way sync. Publishing to Git is off by default. |
| **Restore** | Review the source branch, commit and files before writing to a new or empty directory. The active library stays unchanged. |
| **Schedule** | Review the background sync status, change the interval, run once, pause, resume or disable the schedule. |

Press **l** in the main backup list to see the last successful backup push for the current destination, including its UTC time, working branch and repository folder. Cairn [records this locally](../architecture/storage.md#git-backup-history) when a push creates or advances a branch, even if the new branch matches the base files. Previewing a backup, saving the same destination again or leaving the branch unchanged preserves the time. For GitHub, check the pull request separately to see whether it was created or merged.

| Goal | Start with |
| --- | --- |
| Save the whole database before upgrading | [Full backup and rollback](../architecture/storage.md#upgrades-and-concurrent-edits) |
| Move selected portable files and references | [Export a configuration](#export-a-new-configuration) |
| Share specific module versions | [Pin sources](#share-pins-in-a-team-pull-request) and [review them in a checkout](#review-a-checkouts-sources) |
| Protect the portable library in Git | [One-way backup](#back-up-to-a-git-branch) and [recovery](#recover-on-another-machine) |
| Exchange updates with a second machine | [Two-way sync](#sync-two-machines) |
| Refresh while Cairn is closed | [Background schedule](#opt-into-background-sync) |

## Export a new configuration

Choose **Export → New config**. The selection starts empty. Use **Space** to select individual memories, complete local skills, settings and references. **l** selects the local portable entries. **a** also includes settings. **x** clears the selection. Select references, private notes and detached corrections individually. If a selected private note or correction changes, Cairn clears the selection. Press **e** to review the latest copies.

Press **Enter** and choose a new or empty directory. For both export and Git restore, `~/copy` means a folder under your home directory, even when you start Cairn in a checkout. Use `./copy` for a folder in the current directory or enter an absolute path. Check the full destination, file list and audience, then press **y** to write or **Esc** to cancel. If you chose the wrong directory, [undo the misplaced copy](restore.md#undo-a-misplaced-copy).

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
| `--pin-for-sharing` | Only the explicitly named module references at their accepted Git commits |
| `--all` | All portable entries, settings, exported project preferences and references |
| `--private ID` | Make a private note portable in the new library. With `--all` or `--module local`, its private revision replaces the older portable copy there. |
| `--correction ALIAS/MODULE/ENTRY` | Detach a correction as an attributed local copy. The original stays private. |

Only `--all` includes project preferences you explicitly exported. Preview the command without `--apply` to check each `projects/PROJECT/preferences.toml` path. Anyone who can read the copy can read those rules. Private suggestions and local approvals stay on this machine.

A reference can expose a private repository name. Anyone with the exported directory can read the selected files. Review them before sharing. Cairn checks for suspected secrets and unsafe paths, validates the staged library and leaves the current profile, Git index and agents alone. To distribute an original collection as a module, use `cairn source --help`.

A skill includes its whole directory. Move separate manifest entries outside that directory and update their paths before exporting the skill.

## Share pins in a team pull request

Choose **Export → New config**, select each reference with **Space**, then select **Pin for sharing**. Choose a new `.cairn` directory in the team's checkout. A Git address cannot establish visibility. Check that everyone who can read the pull request may see the repository names, paths, project labels, module and entry IDs, and intended agents. Even names can disclose confidential work.

```sh
cairn config export ./team/.cairn --pin-for-sharing --module handbook/style --module ops/deploys
cairn config export ./team/.cairn --pin-for-sharing --module handbook/style --module ops/deploys --apply
```

Review `.cairn/cairn.json` in the pull request. Its v2 `plugins` list holds one full commit per alias and the requested selections. No private text, credentials, local folders or grants travel with it. Prefer a Git remote accessible to each teammate. A local Git alias requires each reader to supply their own folder. Plain folders have no commit to pin.

After accepting updates locally, use **Backup & automation → Refresh shared pins** or run the following commands. The refresh keeps the same sources and access. Changes to either require a fresh export.

```sh
cairn config refresh-pins ./team/.cairn
cairn config refresh-pins ./team/.cairn --approve CODE
git -C ./team diff -- .cairn/cairn.json
```

Review the old and new commits in Git. Routine sync leaves shared pins alone. Revert the declaration in Git to withdraw an advertised change. Each reader controls their own connection.

## Review a checkout's sources

Choose **Local → Review sources** and enter the checkout directory. Review the proposed host, repository path, full commit, selection and intended agents before contacting the host. **Esc** cancels. Choose an available source to fetch, review the contents and recipients, then confirm. Repeat for each source. Disabled declarations, unpinned refs and conflicting local choices stay inactive.

```sh
cairn source review --from ./team
cairn source review handbook/style --from ./team --fetch HOST_CODE
cairn source review handbook/style --from ./team --fetch HOST_CODE --approve REVISION_CODE
```

Use the current codes from each preview. Add `--folder /absolute/path` to both fetch commands for a local Git alias. Cloning alone grants no access. Cairn reads only the direct declaration and stops if the pin is unavailable or the selection changes. Existing connections keep their own settings. To withdraw access, open the module and choose **Source & updates → Disable**.

To adopt a new commit for an existing pin, verify the pull request, then give the same repository, alias and all its subscribed modules. Previously approved modules that you disabled stay off. Leave access flags off. Review the old and new commits before approval. Private corrections and exclusions stay local. Resolve pending changes before updating. A change of repository, folder or scope requires a separate review.

```sh
cairn source add acme/handbook --as handbook --module style --ref FULL_COMMIT
cairn source add acme/handbook --as handbook --module style --ref FULL_COMMIT --approve CODE
```

## Recover a personal configuration

Use `config export` with `--pin` and your chosen local entries, settings and references. Keep it private. On another machine, select the restored library and [review saved sources](modules.md#follow-a-shared-module) one at a time. Configure each provider locally. Back up private notes and corrections separately.

## Back up to a Git branch

Choose a repository you control. Use a private one for personal material. Configure SSH or HTTPS credentials through Git. Omit tokens and passwords from the URL. Replace the example remote with your own.

For backups and two-way sync, Cairn checks that Git fetches from and pushes to the configured address. If Git redirects either operation, remove the conflicting URL rule or configure the exact address, then preview again.

```sh
cairn repo set git@example.org:me/dotfiles.git --base main --branch cairn --path .cairn
cairn repo push --dry-run
```

Review the remote, branch, file changes and repository references. The backup includes manifest entries, their files, validated portable settings and exported project preferences. Anyone with repository access can read them and their history. It excludes unrelated dotfiles, upstream snapshots, unexported corrections, databases, local paths, approvals, hooks and schedule state. The destination stays in the local user profile. `cairn memory push` only writes to the local library.

Git backup and restore allow up to 8 MiB per file and 128 MiB of portable files in total. The Git fetch also has a 128 MiB limit including unrelated repository content. If an existing file conflicts with a backup path, even by case alone, move it or choose another backup path.

The preview prints a command for a direct push to the working branch. Use its approval code only after review.

```sh
cairn repo push --approve CODE_FROM_PREVIEW
```

For listed removals, add `--allow-delete`. Deleting a file leaves its Git history readable. Use `--json` for a machine-readable review without file bodies. A changed local selection or remote tip requires a fresh preview.

Cairn creates the working branch from the base or starts it in an empty repository. It works in a temporary bare repository, keeping your checkout, staged edits and unrelated files intact. It never force-pushes or updates the configured base. A direct Git backup ends at the working branch.

If another client advances the working branch, inspect and reconcile its changes before repeating `cairn repo set` and previewing again. For authentication failures, repair Git access and retry the preview. Local recall remains available.

### Review a backup on GitHub

Sign in to GitHub.com with `gh auth login` and configure Git access to your dotfiles. Choose an existing base and a dedicated, unprotected working branch. The base can be protected. If Git rewrites the destination, use the exact GitHub HTTPS or SSH address and remove conflicting URL rules.

```sh
cairn repo set --github me/dotfiles --base main --branch cairn
cairn repo push --dry-run
```

The preview lists paths added, changed or removed on the working branch and across the whole PR. Inspect the corresponding files in your local library for private content before running the printed approval command. It pushes and opens a pull request. Further approved changes update the existing PR. Review decisions, checks and merging stay on GitHub. Use `--json` for the `pull_request` URL, head SHA, state and review decision.

Keep the branch and PR target unchanged during publication. Git push and GitHub PR updates are separate operations. If someone changes the target between checks, the push or PR may already exist. Inspect the head and base on GitHub before retrying. To switch back to branch-only backups, repeat `cairn repo set` without `--github`.

Use `--base` or `--branch` on both preview and approval for a one-off change. If PR creation fails after the push, preview and approve again using the same branches. Cairn reuses the commit. After a merge, a deleted working branch can start again from the current base. For a closed, diverged or unexpectedly changed branch, inspect GitHub and choose a fresh branch.

Cairn checks up to 100 commits and 128 MiB of distinct backup file revisions, including the proposed update. Changes outside the selected backup, even if later reverted, stop the review. The destination and branch history stay in your local profile. This mode runs only when requested.

## Recover on another machine

To recover only the portable library, repeat `cairn repo set` on the new machine with the original repository, branches and folder. In **Backup & automation → Restore Git backup**, choose **Working branch** or **Base branch**. Enter a new or empty directory outside your active library, such as `~/recovered/.cairn`. Check the full destination at the top of the review, then the branch, commit and files. Press **y** to restore or **Esc** to cancel. The restored copy starts without agent access. Anyone with read access to the destination can read the selected files. [Undo a misplaced copy](restore.md#undo-a-misplaced-copy) before using it.

### After merging a backup

If the working branch was deleted after merge, choose **Base branch**. On the command line, preview the configured base explicitly and use the approval code from that preview or its JSON `approval` field.

```sh
cairn repo restore "$HOME/recovered/.cairn" --from base
cairn repo restore "$HOME/recovered/.cairn" --from base --apply --approve CODE
```

The code pins the repository, branch, commit, folder, portable files and destination. A changed selection or branch tip requires another preview. Cairn never switches branches during restore.

### From the working branch

The default source is the working branch. Use the full commit from the preview or its JSON `commit` field.

```sh
cairn repo restore "$HOME/recovered/.cairn"
cairn repo restore "$HOME/recovered/.cairn" --apply --commit COMMIT_FROM_PREVIEW
```

With `--github`, Cairn checks the fetch address before preview and restore. Remove any Git URL rewrite that redirects the source. You can still recover a working branch after the base advances.

If the working branch moves, the pinned restore stops before writing. Review the new preview. Using `--apply` alone restores the latest working branch commit.

To inspect the whole repository, clone the working branch into a fresh directory.

```sh
git clone --branch cairn git@example.org:me/dotfiles.git "$HOME/recovered"
cairn init --root "$HOME/recovered/.cairn"
cairn inventory --root "$HOME/recovered/.cairn"
```

### Use the recovered library

Set the root to the directory containing the restored `cairn.json`, then refresh. If you chose another destination, use its absolute path in the first command.

```sh
cairn settings set root "$HOME/recovered/.cairn"
cairn sync
cairn memory search KEYWORD
cairn module list
```

Exported project preferences stay inactive. Connect the matching project and use `cairn preferences portable` to review the copies. Preview `cairn preferences restore KEY` to add a private suggestion or `cairn preferences revoke KEY` to remove a copy. Confirm with the displayed approval code. Choose recipients separately.

Local memories are available offline. Disabled modules stay off. Run `cairn source review ALIAS/MODULE` to check the saved host and selection before fetching. Follow the printed command to review the revision. For a local source, supply its folder on the new machine. Approve the source, then review `cairn sync --to PROVIDERS` before using `--apply` on this machine. Start a new provider session to check delivery.

## Sync two machines

Two-way sync leaves exported project preferences on each machine and preserves any copies already on the branch. Use `cairn config export DIR --all` or a reviewed one-way Git backup to transfer them.

On each machine, open **Backup & automation → Two-way Git sync → Connect a repository**. Choose the same repository, base, sync branch and folder on both. Use a dedicated branch you control. Anyone with repository access can read your portable files and Git history.

Review **Receive**, **Publish**, the local agents and any pending conflicts before enabling. A new machine needs its own agent and source approvals. On a machine you’ve used before, incoming provider settings can resume approved project access, startup and capture. The preview also shows when Claude topic import will start or stop. Local overrides, credentials, databases, downloaded modules and access grants stay on each machine.

```sh
cairn repo sync enable git@github.com:you/dotfiles.git --branch cairn --path .cairn
cairn repo sync enable git@github.com:you/dotfiles.git --branch cairn --path .cairn --approve CODE
cairn repo sync status
cairn repo sync run
```

Opening Cairn, running `cairn sync` or a scheduled refresh can now publish future portable notes and retirements. Agent startup stays local. Independent edits travel both ways. Changes to settings, skills, module references or restrictions need review. Each item keeps its last agreed version so unrelated edits can still sync.

If another machine updates a module you pinned locally, review the new commit with `cairn source add --ref` as shown above. If the same change disables a module, run the suggested `cairn module disable` command locally first. Include every subscribed module when updating the pin, approve the change, then rerun sync. Unrelated notes can sync while the pin is pending.

If two machines edit the same note, choose **Compare conflicting edits**. Inspect the differences, choose a version, then confirm the new preview. Leaving a conflict pending keeps each copy in place. To keep an independent edit of a retired memory, save it under a new ID first.

If both machines set the same date and time independently, choose either version. Cairn keeps the published expiry identifier and any expiry already observed on this machine. Different deadlines and Git events still require a separate expiry review.

If different entries need the same path, even with different capitalisation or Unicode spelling, Git sync lists both keys under **Path conflict**. Compare each with `--diff`. Save any text you need under a new name before retiring a conflicting note on its original machine. Sync again to receive the remaining entry. Unrelated changes and retirements continue to sync.

```sh
cairn repo sync review
cairn repo sync review --diff entry/ID
cairn repo sync review --remote entry/ID
cairn repo sync review --remote entry/ID --approve CODE
```

Use `--local` to keep this machine’s version. The selected diff can contain private text. A changed remote or local library requires a new review. After an interrupted transfer, restore access and run sync again.

**Pause Git sync** (`cairn repo sync pause`) stops automatic transfers and keeps pending retries. Review and approve `cairn repo sync review` to resume. **Disconnect Git sync** (`cairn repo sync disconnect`) forgets the local connection and pending retries. Status, pause and disconnect use this machine’s settings, even when the portable settings file is unreadable. Repair the file before exchanging changes.

If Cairn has started applying changes, Pause and Disconnect wait until that attempt succeeds or stops on an error. A failed install can stop before the push or local refresh. Check the last sync result and run `cairn repo sync status` before disconnecting. Resolve any pending retry first. Neither action deletes remote history, disables a local timer or revokes an agent’s existing access.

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

With Homebrew, the timer follows the installed formula’s `opt` link across upgrades. If a previous timer stopped after an upgrade, run `cairn schedule enable --every 15m` with your preferred interval. This resumes the schedule and replaces a matching older Cairn job. Custom jobs stay untouched. Before switching between `cairn` and `cairn-rc`, run `cairn schedule disable` and enable it again after the switch.

If macOS unloads the old job but cannot start the new one, `cairn schedule status` shows background sync is off and gives the command to enable it again. Check your login session and retry that command. `resume` only works for an enabled schedule.

Status shows the last attempt, last success, pending review count and next attempt. Changes include accepted module updates and retired memories. Pending reviews include edited skills that Cairn cannot safely replace.

With background sync active, **Needs retry** schedules another attempt after 1, 2, 4, 8 and then 16 minutes, capped at the selected interval. Each attempt reads the current selections and approvals. **Refresh already running** leaves the active run and its history alone.

**Needs review** keeps the normal interval. Check conflicts in Cairn and missing or changed startup hooks under **Agents**. Other agents can still receive updates. **Copied** counts updates to `.cairn`. [Compare agents](delivery.md#compare-two-agents) to see which revisions reached their startup hooks.

Pause keeps the last approved view and stops scheduled retries. **Run now** works while paused or disabled. On an active schedule it resets the next attempt. Disable removes the user timer. After switching libraries, review and enable the schedule again to start a fresh run history. Manual `cairn sync` remains available.
