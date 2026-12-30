# Cairn documentation

[Install Cairn](guides/README.md#choose-an-installation) · [Task and command index](usage.md) · [Developer guide](development/README.md) · [Provider support](providers/README.md)

Cairn stores coding decisions in a private database. You choose which notes to copy to `.cairn`, which agents can receive them and which files become active instructions.

**Before upgrading**, [back up the full database, library and settings together](architecture/storage.md#upgrades-and-concurrent-edits). On a new machine, [restore a trusted library](guides/restore.md) before launching Cairn.

## Use Cairn

| I want to | Start here |
| --- | --- |
| Try Cairn without an agent | [Save and find a private note](guides/README.md#save-your-first-note) or [try the CLI offline](guides/restore.md#try-it-offline) |
| Bring in an existing decision | [Review a Markdown file, Claude topic or Obsidian note](guides/imports.md) |
| Edit, compare or remove a note | [History, expiry, duplicates and retirement](guides/memories.md) |
| Decide who receives a note | [Compare agents, preview startup and change filters](guides/delivery.md) |
| Switch agents in a checkout | [Recognise a project and review access](guides/projects.md) |
| Continue previous work | [Leave a branch handoff](guides/handoffs.md) or [pass selected messages](guides/discussions.md) |
| Keep a rule for future sessions | [Project preferences, team suggestions and personal defaults](guides/preferences.md) |
| Move skills or instructions | [Manage files](guides/configuration.md) or [preview a staged copy](guides/configuration.md#restore-into-a-staging-directory) |
| Share notes with a team | [Subscribe to a module](guides/modules.md), [publish one](guides/community.md) or [share pinned sources](guides/backup.md#share-pins-in-a-team-pull-request) |
| Refresh or recover a library | [Resolve conflicting edits](guides/refresh.md), [restore a copy](guides/restore.md) or [schedule refresh](guides/backup.md#opt-into-background-sync) |

## Choose how an agent gets context

| Route | What the agent gets | Where to review it |
| --- | --- | --- |
| [Startup delivery](guides/delivery.md) | Eligible current and future notes across projects, subject to filters | **Agents → Manage sharing** |
| [Explicit command](providers/command.md) | Approved matches when you invoke the command | **Agents** |
| [Project access](guides/projects.md#project-memory-access) | On-demand access to eligible notes in the approved checkout | **Settings → Switch agent** |
| [Instruction export](guides/configuration.md#share-a-memory) | A copy that can influence future sessions | **Share** on the individual note |

A hosted model may receive text sent to its client. Review each route separately. Stopping startup delivery leaves existing sessions, project grants and exported files in place.

## Troubleshoot

| Symptom | Check first |
| --- | --- |
| A search prints nothing | [Check the project label](guides/restore.md#try-it-offline). Try `cairn memory search --project demo seed` for a project note or **/** on Overview to search across scopes. |
| Only one agent can see a note | [Compare agents](guides/delivery.md#compare-two-agents), then check [filters](guides/delivery.md#automate-delivery) and [startup size](guides/delivery.md#preview-startup-context). |
| A note is marked **Sent** but the answer ignores it | [Check what the client receives](providers/switching.md#user-hook-check). A delivery receipt confirms what Cairn sent to the hook. The client may shorten it and a model may ignore it. |
| A project connection stopped working | [Check the grant and review repairs](guides/projects.md#repair-a-project-connection) in the affected checkout. |
| A new machine has the library but no subscriptions | [Review the source and recipients locally](guides/backup.md#use-the-recovered-library). |

## Develop or integrate

- [Build, run isolated tests and locate the code for a change](development/README.md). Follow [a decision through the packages](architecture/README.md#a-transfer-through-the-system).
- [Add a provider reader](architecture/README.md#adding-a-provider) or check [client detection](providers/detection.md), [agent switching](providers/switching.md) and [discussion transfers](providers/conversations.md).
- Check the [portable manifest](architecture/manifest.md), [module catalogue](architecture/catalogue.md) and [storage and recovery rules](architecture/storage.md).
- [Observe a first-use session](development/memory-walkthrough.md), [review a contribution](../CONTRIBUTING.md#review) or [verify a release](../CONTRIBUTING.md#maintainers). The [download guide](releases/README.md) ships with each archive.
