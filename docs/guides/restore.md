# Back up and restore a library

[Documentation](../README.md) · [Task index](../usage.md)

Before an upgrade, [back up the database and matching files together](../architecture/storage.md#upgrades-and-concurrent-edits). A portable library contains only selected data. [Git backup and sync](backup.md) need separate approval.

## Restore on another machine

If you use 0.1.0, follow its [restore steps](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md#restore-on-another-machine). Switch agent requires a newer version.

1. Share each note you want to keep to **.cairn**. Press **Enter** on the note to check **Matches .cairn** for each source. Investigate missing, different or unverifiable copies before moving. This checks the local files only.
2. Restore the trusted `~/.cairn` directory on the new machine. Run `cairn` and use **/** to verify a decision. The original agent can be absent.
3. Press **g** to review the receiving providers on this machine. For separate checkout access, press **w** and select the project with **p** before granting access. Use **m** on Overview to review [managed files](configuration.md#update-providers-from-cairn) and establish local approvals.

Portable settings, notes, rules, skills and selected preferences travel in `.cairn`. Handoffs, machine paths and approvals stay behind. Use a [separate backup](../architecture/storage.md#transfer-and-recovery) for private notes. [Git backup and two-way sync](backup.md) each need separate approval.

From Overview, press **b** for **Backup & automation**. Choose **g** for a direct Git branch or **h** for a [GitHub pull request](backup.md#review-a-backup-on-github). Saving the destination stays local. Press **u** to preview the branches and files. Confirm with **y** to publish or press **Esc** to cancel.

To recover from Git, set the same repository and branches on the new machine. If the backup uses a custom folder, repeat your original `cairn repo set` command with the same `--path` first.

Choose **Restore Git backup** and select **Working branch** or **Base branch**. Choose the base after a merge if the working branch was deleted. Enter a new or empty directory outside your active library. Use `~/copy` under your home directory, `./copy` under the current directory or an absolute path.

Check the full destination at the top of the review, then the repository, branch, commit and files. Press **y** to restore or **Esc** to cancel. If the branch moves, review it again. Your current library and agent approvals stay unchanged.

### Undo a misplaced copy

Anyone with read access to the destination can read the exported or restored files. If you chose the wrong directory, check the full path against your active library before using the copy. Remove only the files Cairn created there, then repeat the export or restore with the intended destination. If the copy is inside a Git checkout, check `git status` before committing.

## Try it offline

On macOS or Linux with `cairn` on PATH, paste this **whole block** into your shell. It runs one temporary session with an empty home and the default SQLite store. You need no agent, account or source checkout. Running just the inner commands would use your normal profile and its sharing settings.

```sh
env -i PATH="$PATH" sh -eu <<'DEMO'
HOME=$(mktemp -d)
export HOME
cd "$HOME"
echo "Trial folder $PWD"
cairn memory add --project demo "Seed the test database before integration tests."
cairn memory search --json seed
cairn memory search --project demo seed
cairn memory backup --project demo ./demo-backup
cairn memory restore --database ./restored.sqlite ./demo-backup
cairn memory list --database ./restored.sqlite --project demo
DEMO
```

After the trial folder, expect the following sequence. The ID varies but should match on all three rows.

```text
71eb9981-dc63-45ce-be55-29b38670798c  r1  Seed the test database before integration tests.
[]
71eb9981-dc63-45ce-be55-29b38670798c  r1  Seed the test database before integration tests.
backed up · notes 1 · retirements 0
restored
71eb9981-dc63-45ce-be55-29b38670798c  r1  Seed the test database before integration tests.
```

**Why the empty result?** The first search covers personal notes. With `--json`, no matches print as `[]`. The second search puts `--project demo` before the search word and finds the project note. Project searches exclude directory-restricted notes. Use **/** on Overview to search across scopes in your own library.

The temporary session ends at `DEMO`. Delete only the printed trial folder when finished. Rerun the full block for a fresh trial.

### What a note backup includes

Backup and restore stop if two notes resolve to the same file. If names differ only by case or Unicode spelling, choose a filesystem that keeps the original names distinct and make a fresh backup.

Without `--project`, list, search and backup select personal notes. Use `cairn memory show ID` for the current revision. [Restore](../architecture/storage.md#transfer-and-recovery) validates the whole batch before writing. Restoring into a separate SQLite file leaves the active library’s agent approvals intact. A note backup contains no skills or settings.

Each backup covers one exact scope. For notes restricted to `docs`, run `cairn memory backup --project demo --directory docs ./docs-backup` separately. Check the reported note and retirement counts. Restoring preserves the directory restriction.

A subscribed note can appear in `memory list` while the backup reports zero notes. Subscriptions are separate. Restore the portable library and [approve sources on that machine](modules.md#follow-a-shared-module), or use **Copy to Local** before backup to keep an independent note.

If the database records a local deletion or another note owns the same portable path, including case and Unicode variants across backups, Cairn rejects the whole restore. Inspect the backup in a new database with `cairn memory restore --driver sqlite --database ./review.sqlite ./demo-backup`, then run `cairn memory list --driver sqlite --database ./review.sqlite --project demo`.
