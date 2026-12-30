# Follow and publish modules

[Documentation](../README.md) · [Task index](../usage.md)

A source is a folder or Git repository. Choose the modules to subscribe to, then review each module’s recipients and skills. [Try the sample catalogue](community.md#inspect-a-published-example).

## Follow a shared module

Open **Add source** and enter a Git repository or local folder. Select modules with **Space**. New modules start private with skills off.

For a first preview, try the [pinned Review notes example](community.md#inspect-a-published-example) without choosing recipients. Check for `skills off` and this memory line before approving.

```text
Memory  sample/review-notes/checks · manual · personal · r1 · private
```

Stop at the preview to leave your subscriptions unchanged. The following steps are optional if you want an agent to receive notes.

Press **Enter** on a module and open **Recipients**. Pick individual agents or choose **Use connected agents** to select the listed agents with memory delivery on. Choose **Done** to keep the selection for this module. Only agents approved on this machine can receive memories.

Changing **Branch, tag or commit** keeps your choices for module IDs still in the catalogue. Choose **Review selection** to check the revision, scope, recipients, skills and any manifest upgrade before applying.

```sh
cairn source add example/team
cairn source add example/team --module build,style --to codex,claude
cairn source add example/team --module build,style --to codex,claude --approve CODE
cairn module list --json
cairn module disable team/style
```

Replace the example repository and identifiers with your own. Repeat a reviewed module change with its `--approve CODE`. A branch follows upstream. A tag or commit pins the selected revision. Use a separate alias to keep two refs, or [update a pin](backup.md#review-a-checkouts-sources) to advance all its subscribed modules together.

When you repeat `source add`, each existing module keeps its recipients, skills setting, project and entry filters unless you specify a change. Use `--to ''` for private search or `--project ''` or `--entry ''` to clear the corresponding filter. Use `--skills=false` to keep only eligible memories. For a skills-only module or a pin that explicitly selects skill IDs, use `cairn module disable-skills ALIAS/MODULE`.

While paused, use `cairn module share team/style --to codex` to change recipients at the saved revision. Resume before selecting entries from another revision. Rolling back pauses refresh and preserves pending reviews. If you rolled back a pin, `cairn module list` shows both revisions. Preview `cairn module resume team/style` and approve it to return to the configured pin before advancing it.

Downloaded content stays private. Only the [module references](../architecture/manifest.md#subscriptions-in-v2) travel in the portable manifest. A restored machine waits for approval before fetching or delivering them. The next startup can use the last verified revision even if the Git host is offline.

When a verified catalogue drops a module, Cairn withholds its memories from new sessions and removes unchanged managed skills. Check edited files manually. Review each removal in **Source & updates** or use `cairn module accept team/style/decision`. Use `cairn module keep team/style/decision` to keep sharing that memory. Skills cannot be kept this way. Use `cairn module remove team/style` to stop following the module.

If an update stops between saving a revision and approving its local copy, the affected module stays out of startup. Run `cairn sync` to retry. Cairn verifies the saved revision and keeps any restrictions you added while offline. Unchanged modules remain available.

To remove a recipient, open the module’s **Sharing** page, deselect the agent and choose **Review**. Use **Skills → Stop including skills** to withdraw managed skills while keeping memory delivery. Both changes work during a database outage without contacting the source. Existing sessions may keep earlier context. Check edited skill files manually. A shared skill directory requires approval from every reader.

If a skill shows **Name already in use**, check the [skill directories](../architecture/catalogue.md#optional-skill-delivery) that share a reader. Cairn leaves existing copies in place and skips competing installations. Stop including skills from one module or move your personal copy, then run `cairn sync`. Approved memories continue to sync.

```sh
cairn module share team/style --to codex
cairn module share team/style --to none
cairn module disable-skills team/style
```

Each command previews a separate change. Repeat it with the displayed `--approve CODE` to save. Adding recipients requires the database. Removing recipients works offline. If Claude and Cursor share a skill and you keep only Cursor, Cairn removes the shared copy immediately. Run `cairn sync` when connected to install the approved copy for Cursor. To include skills again, reconnect to the source and choose **Skills → Review skills from source**.

By default, Cairn accepts compatible memory updates automatically. Choose **Review each memory revision** before **Review selection**, or add `--review-revisions` to both preview and approval with `source add` or `source review --fetch`. This choice stays on this machine. Changed memories remain searchable at the last accepted revision and are withheld from new sessions until you review them in **Source & updates**. Other approved memories continue to sync.

After upgrading, run `cairn sync` once with the private database available. Older offline copies lack module review information, so offline startup skips module memories until Cairn has checked them. Local memories remain available.

If a catalogue check fails while a revision awaits review, the memory stays withheld. Run `cairn module list` to see entries awaiting repair. After the author repairs the source, sync and review the revision again.

Change the policy for one module in **Source & updates** or preview `cairn module review-revisions team/style` or `cairn module auto-update team/style` and repeat with `--approve CODE`. Returning to automatic updates leaves existing changes pending. Skill approvals are separate.

On a new machine, open a module marked **review source** and choose **Source & updates → Review source**. Check the host and saved selection before fetching. For a local source, choose its folder on this machine. Review the revision and recipients before connecting. **Esc** cancels the review. Disabled modules stay off.

For a team's checkout, use **Local → Review sources** or `cairn source review --from .`. [Share and review pinned sources](backup.md#share-pins-in-a-team-pull-request) without replacing your own library.

```sh
cairn source review team/style
cairn source review team/style --fetch HOST_CODE
cairn source review team/style --fetch HOST_CODE --approve REVISION_CODE
```

Replace `team/style` with the key from `cairn module list`. Use the codes printed at each step. For a local source, add `--folder /absolute/path/to/catalogue` to both commands with `--fetch`. Only agents already [approved on this machine](delivery.md#sync-to-your-providers) can receive the selected content.

- Open a module’s **Sharing** to review its recipients. Check the effect on approved skills before applying. **Skills** shows installations and lets you review changes from the source.
- Open **Source & updates** to inspect the revision, review pending changes, pause refresh, roll back, disable or remove a module. Pausing refresh keeps approved content available. Rolling back an accepted entry can leave a local snapshot that differs from the configured pin. Resume the module and review any changes before exporting that pin for sharing. Check for edited copies if Cairn reports manual cleanup.
- Open a module memory and press **Enter** for actions. Corrections stay on this machine and can reach approved agents. **Exclude** hides the entry from search and future sessions on this machine. **Copy to Local** creates an independent copy that survives removing the module.
- [Try a pinned example](community.md) or [publish your own catalogue](../architecture/catalogue.md). To move local notes and selected references to another machine, see [backup and export](backup.md).

To undo an exclusion, open the module’s **Excluded entries**, choose **Include** for the entry and review the change. In the CLI, find its full ID with `cairn module list`, preview `cairn module include team/style/decision` and repeat with `--approve CODE`.

Cairn restores the saved memory and any private correction under the module’s current permissions and filters. If sync found a change or you previously rejected a new entry, open **Source & updates → Review** to resolve it before delivery or installation. An entry outside the current selection stays unavailable.

## Publish a module

1. From Overview, press **b** for **Backup & automation**, then **m** for **Export → Publish module**. **New config** creates a personal configuration instead.
2. Press **Space** to select individual local memories and complete skills. The heading shows the highlighted entry’s ID so you can tell similar titles apart. Nothing starts selected. Leave the list unchecked to start an empty module.
3. Press **Enter**. Give a local directory separate from your dotfiles, a module ID such as `onboarding` and an optional licence for the README example. Reuse an ID to update that module. Unselected entries already in it stay in place.
4. Review the files, scripts, sources and sharing rights. Check each **Remove file** line when replacing a skill. Press **Esc** to cancel or **y** to write locally. For a Git repository, review the diff and commit the module before trying the subscriber command. You decide who can read the repository and when to push. Anyone with access can read every file and the Git history.

The generated README example starts new subscriptions with no agents selected. Subscribers can [choose recipients per module](#follow-a-shared-module). To share an exact commit, [generate a pinned example](community.md#publish-your-own) after committing.

For Markdown files, edits or removals, see [catalogue commands](../architecture/catalogue.md#publish-a-decision). With `cairn source init`, add `--licence "Internal use"` to review usage terms and include them in the README example printed after saving. Copy the example yourself if you want to publish it.

Removing a file leaves past commits and existing copies intact. To republish a removed skill, select its bundle again. Cairn can reuse empty directories and stops if other files remain.
