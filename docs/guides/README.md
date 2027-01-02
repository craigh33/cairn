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

On a new machine, [restore your trusted library](restore.md#restore-on-another-machine) first. Run `cairn` from any directory. With a saved provider list, [refresh starts immediately](refresh.md#automatic-memory-sync).

On first launch, choose how to start.

![Welcome to Cairn with Start empty selected above Import privately and Review sharing.](../images/first-launch.png)

- **Start empty** opens a private library with agent imports and delivery off. Existing notes stay in place. If Cairn finds a portable library, it asks once before enabling refreshes from that library.
- **Import privately** (**p**) shows which sources Cairn will read now and on future refreshes. Check the Claude Code topic setting and the agent profiles to scan for configuration. **Apply** saves the list and refreshes your private library. No agent receives your notes. You can review any configuration separately.
- **Review sharing** (**g**) lets you choose who receives notes at startup. Cairn suggests detected agents. Use **Space** to check each recipient and **c** to limit their access. The last row controls incoming Claude Code topics. Press **Enter** to preview [automatic sync](delivery.md#sync-to-your-providers), including the copies in `.cairn`. **Apply** connects agents. **Private** opens the private import review. **Cancel** goes back.

Cairn saves your provider list and topic preference in `~/.cairn/settings.toml`. Delivery approval stays on this machine. To stop future imports, press **g** on Overview, clear **Import Claude Code topics** and review with **Enter**. To stop sharing too, clear the recipients. Already imported notes stay in your library.

Leave the project blank for personal notes. **Settings → Import sources & storage → Default project** sets a project for new memories and file imports outside a recognised checkout. You can browse all projects from Overview.

Use **↑ ↓** to move, **Enter** to open a row and **Space** to check a box. **Esc** returns one step or cancels a preview. On confirmation screens, scroll with **↑ ↓**, choose with **← →** and press **Enter**. **Cancel** starts selected, or **Keep editing** if you leave a changed draft. **q** quits from a menu.

Press **?** to see all available actions, including any that did not fit in the footer. Use **/** to search, **Enter** to finish typing and **Esc** to clear the search or close help. In a text field or editor, press **F1** for help so you can type a question mark.

Press **F2** to read the full status message. **?** shows the controls for scrolling through it. Close help and then the message with **Esc** to return to your selection or draft.

### What happens when you open Cairn

Overview lists **Local** and each external module with its source. Opening a module shows its memories, skills and sharing settings. **Search all sources** covers personal and project notes across modules. **Agents** shows what each connected agent can receive.

**Private Memories** uses a local, unencrypted SQLite database by default. If you choose PostgreSQL, that server receives the notes. **Portable Library** is the `.cairn` folder containing settings, imported configuration and the notes you choose to put there. Enabling sync installs user-level startup hooks. [Git backup and two-way sync](backup.md) each need separate approval.

## Save your first note

Start with the [private setup](#open-the-terminal-app) above. On an existing installation, [check sharing first](delivery.md#sync-to-your-providers). Choose one way to create the note. Running both examples creates two notes.

### In the terminal app

Open **Local → Memories → Add memory**. Type “Water the cedar on Tuesdays.” and press **Ctrl+S** to review.

![Save private memory? The cedar note appears above Cancel and Apply. Cancel is selected.](../images/save-note.png)

Press **→** to highlight **Apply**, then **Enter** to save. **Esc** returns to your draft. If the preview lists recipients you didn't expect, go back and check sharing.

Press **Esc** until you reach Overview, quit with **q** and open `cairn` again. Press **/**, type `cedar` and press **Enter**.

![Search for cedar showing “Water the cedar on Tuesdays.” as a personal note at revision 1, with Source cairn and Private below it.](../images/memory-search.png)

**Personal** means there is no project. Press **Enter** to check the storage details. For this new private note, expect **Stored locally · No copy in .cairn**.

### From the shell

If you already saved the note above, run just the search. Otherwise `memory add` saves immediately. For a practice run outside your own profile, [use a temporary home](restore.md#try-it-offline).

```console
$ cairn memory add "Water the cedar on Tuesdays."
7fe8130b-6fde-4566-9bea-ba5ebcdbcd2d  r1  Water the cedar on Tuesdays.
$ cairn memory search cedar
7fe8130b-6fde-4566-9bea-ba5ebcdbcd2d  r1  Water the cedar on Tuesdays.
```

Look for the same ID and revision (`r1`) on both lines. Your ID will differ. These commands use personal scope even in a project checkout. For a project, include `--project garden` before the text in both commands. See [why a search can be empty](restore.md#try-it-offline).

### Keep or remove the example

You can leave the note private, [copy just this revision](delivery.md#copy-one-note) or [preview automatic sharing](delivery.md#preview-one-recipient). You can also [import another decision](imports.md).

To delete this private example, open the note, press **Enter** for actions and choose **Remove on this machine**. Review the loss of private history and confirm with **→** then **Enter**. Repeat the search to check. To withdraw a portable copy, choose [**Retire from my library**](memories.md#retire-a-memory) and skip local deletion.

## Everyday tasks

**Saved locally · Sync failed** means the note is safe in the private database. [Review the error and retry sync](refresh.md#review-a-status-or-retry-sync) with **r** on Overview. Saving the same draft again can create a duplicate.

**Memory saved · Memories unavailable** means the list could not reload after saving. Check your library or database connection and reopen Memories.

| Task | From Overview |
| --- | --- |
| Save a decision | **Local → Memories → Add memory**. Write the note, press **Ctrl+S** to review sharing and choose **Apply**. If sharing changes during review, Cairn keeps your draft open and refreshes the delivery labels for saved memories. Press **Ctrl+S** to review again. Press **Esc** and choose **Discard** to abandon changes. |
| Find a note or skill | Press **/**, type a phrase, project, source or recipient and press **Enter**. [Browse results](memories.md#browse-and-edit-memories) or press **c** to clear the filter. |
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
