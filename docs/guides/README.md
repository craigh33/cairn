# Get started with Cairn

[Documentation](../README.md) · [Task index](../usage.md)

Save a decision in a private library, find it after restarting and decide who should receive it.

## Choose an installation

Check `cairn --version`. This guide follows `main`. If you use 0.1.0, see the [versioned guide](https://github.com/craigh33/cairn/blob/v0.1.0/docs/usage.md). Install via [Homebrew](../releases/homebrew.md#install) or [verify a manual download](../releases/README.md#choose-a-download).

**Upgrading on this machine?** Leave your settings and library in place. [Back up the full database and matching library](../architecture/storage.md#upgrades-and-concurrent-edits) before using the new version. A normal launch can upgrade the database to schema 12 for faster deletion checks. Earlier versions cannot open the upgraded database.

### Try a release candidate

To test upcoming changes, use a [release candidate](https://github.com/craigh33/cairn/releases). If you already use the stable formula, check `brew info craigh33/cairn/cairn-rc` before you [switch channels](../releases/homebrew.md#switch-channels). The tap may still offer a candidate older than your installation.

```sh
brew tap craigh33/cairn https://github.com/craigh33/cairn.git
brew install craigh33/cairn/cairn-rc
```

## Open the terminal app

1. On a new machine, [restore your trusted library](restore.md#restore-on-another-machine) first. Run `cairn` from any directory. With a saved provider list, [refresh starts immediately](refresh.md#automatic-memory-sync).
2. If prompted, check the suggested providers. **Space** toggles each one. Press **c** to limit the highlighted agent before connecting. Leave all unchecked for a standalone library. **Enter** previews the supported directions. With no agents selected, it starts a standalone library.
3. Review [automatic sync to providers](delivery.md#sync-to-your-providers). Choose **Apply** to connect, **Private** (or press **p**) to import without delivery or **Cancel** to go back. Cairn saves the provider list in `~/.cairn/settings.toml`. Delivery approval stays on this machine.
4. Leave the project blank for personal notes. **Settings → Project** sets a project for new memories and file imports. You can browse all projects from Overview.

Use **↑ ↓** to move, **Enter** to open a row and **Space** to check a box. **Esc** returns one step or cancels a preview. On confirmation screens, scroll with **↑ ↓**, choose with **← →** and press **Enter**. **Cancel** starts selected. **?** shows help and **q** quits.

### What happens when you open Cairn

Overview lists **Local** and each external module with its source. Opening a module shows its memories, skills and sharing settings. **All memories** searches across modules. **Agents** shows what each connected agent can receive.

**Private Memories** uses a local, unencrypted SQLite database by default. If you choose PostgreSQL, that server receives the notes. **Portable Library** is the `.cairn` folder containing settings, imported configuration and the notes you choose to put there. Enabling sync installs user-level startup hooks. [Git backup and two-way sync](backup.md) each need separate approval.

## Save your first note

1. On first launch, check which topics will be imported. To start empty, clear **Import Claude topics**. Press **p** to keep imports private. On an existing installation, [check sharing first](delivery.md#sync-to-your-providers).
2. Open **Local → Memories → Add memory**. Enter “Water the cedar on Tuesdays.” Press **Ctrl+S**, check the recipients and choose **Apply**.
3. Return to Overview with **Esc**, quit with **q** and open `cairn` again. Press **/** and search for `cedar`. Open the result to check its source and delivery status.

You can now [import an existing decision](imports.md), [choose who receives it](delivery.md) or keep it private. To remove the example, open the note, press **Enter** for actions and choose **Remove on this machine**. [Retire the memory](memories.md#retire-a-memory) if you also need to withdraw a portable copy.

## Everyday tasks

If **Memory saved** appears with **Sync incomplete** or **Memories unavailable**, the note is already stored locally. Resolve any library or connection problem, then press **r** on Overview or run `cairn sync`. Saving the same draft again can create a duplicate.

| Task | From Overview |
| --- | --- |
| Save a decision | **Local → Memories → Add memory**. Write the note, press **Ctrl+S** to review sharing and choose **Apply**. If sharing changes during review, Cairn keeps your draft open and refreshes the delivery labels for saved memories. Press **Ctrl+S** to review again or **Esc** to discard the draft. |
| Find a note or skill | Press **/** and enter a phrase, project, source or recipient. |
| Edit or remove a note | Open the memory, then press **Enter** for actions. Choose **Remove on this machine** or [**Retire from my library**](memories.md#retire-a-memory). Expand identical sources before changing one copy. |
| Compare or restore a version | Open a memory in **Memories → Enter → History**. Choose an earlier version to compare or restore. |
| Check what Codex received | Open **Agents** and press **r** to refresh delivery. **Sent** counts current revisions returned by the startup hook. **Available** includes notes still waiting for a session. Open **Codex → Memories for Codex** for individual notes or **Excluded memories** for missing entries. |
| Change who receives memories | **Agents → Manage sharing** or press **g** on Overview. **Agents → Stop sharing** reviews stopping delivery to all agents. |
| Compare two agents | Open **Agents → Compare**. Choose **From** and **To**, then open a count to inspect the differences. |
| Recognise a clone or worktree | Open **Project recognition** in the checkout. [Choose its project](projects.md#recognise-a-project) before granting access. |
| Fix a broken project connection | In the affected checkout, open **Project connections** under **Needs attention**. Review the proposed repair or press **Esc** to leave it for later. |
| Check what originated in Codex | **Agents → Codex → Memories from Codex**. Generated stores stay private. Use a reviewed Markdown excerpt or the [optional command](../providers/command.md). |
| Import skills or rules | Enable the source in **Settings → Import sources & storage**. Open **Local → Import files**, select that provider and [review the scan](imports.md#import-instructions-skills-and-reviewed-notes). |
| Follow a shared collection | **Add source**. A single repository or folder can supply multiple modules. |
| Publish a shared memory | [Publish a module](modules.md#publish-a-module) and [share a pinned version](community.md#publish-your-own). |
| Refresh approved content | **Sync now**. Use **Settings → Memory conflicts** to resolve conflicting edits. |
| Set access or filters | **Agents →** choose an agent, then **Change access** or **Memory filters**. |
| Switch project agents | **Settings → Switch agent**. [Review project access](projects.md#switch-agents). |
| Leave work for another session | **Local → Branch handoff** in an approved checkout. [Review the current branch and next step](handoffs.md#wrap-up-and-resume). |
| Revisit a decision with another agent | **Local → Discussions**. [Read a private exchange and choose what to share](discussions.md#private-project-discussions). |
| Export, back up or schedule | **Settings → Backup & automation**. [Choose a destination](backup.md). |
| Change import sources | **Settings → Import sources & storage**. Review the provider selection before saving. |
