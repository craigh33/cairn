# Using Cairn

[Start with a private note](guides/README.md) · [All documentation](README.md) · [Developer guide](development/README.md)

Use this index to go from a task or command to the corresponding steps. Run `cairn --help` for syntax in your installed version. Replace `ID` with the ID from your own list or search. For commands that show an approval code, read the preview and repeat the same request with `--approve CODE` only if you want the change.

## Get started with Cairn

| Task | Menu or command |
| --- | --- |
| <a name="choose-an-installation"></a>[Choose an installation](guides/README.md#choose-an-installation) | `cairn --version`, `cairn install` |
| <a name="try-a-release-candidate"></a>[Try a release candidate](guides/README.md#try-a-release-candidate) | `brew info craigh33/cairn/cairn-rc` |
| <a name="open-the-terminal-app"></a>[Open the terminal app](guides/README.md#open-the-terminal-app) | `cairn` in an interactive terminal |
| [Save and find a first note](guides/README.md#save-your-first-note) | **Local → Memories → Add memory**, `cairn memory add`, `cairn memory search` |
| [Try the CLI in a temporary home](guides/restore.md#try-it-offline) | macOS or Linux with `cairn` on PATH |
| <a name="what-happens-when-you-open-cairn"></a>[What happens when you open Cairn](guides/README.md#what-happens-when-you-open-cairn) | **Overview** |
| <a name="everyday-tasks"></a>[Everyday tasks](guides/README.md#everyday-tasks) | **Local**, **Search all sources**, **Agents** |
| [Generate shell completions](guides/imports.md#import-private-memories-from-a-script) | `cairn completion bash`, `zsh`, `fish`, `powershell` |

## Look after your memories

| Task | Menu or command |
| --- | --- |
| [Browse and edit memories](guides/memories.md#browse-and-edit-memories) | **/** to search, **t** to change layout, **e** to edit a local note |
| <a name="review-memory-history"></a>[Review memory history](guides/memories.md#review-memory-history) | `cairn memory history ID` |
| <a name="edit-a-reviewed-note-locally"></a>[Edit a reviewed note locally](guides/memories.md#edit-a-reviewed-note-locally) | `cairn memory pull`, `update`, `push` |
| <a name="temporary-memories"></a>[Temporary memories](guides/memories.md#temporary-memories) | `cairn memory expiry`, `cairn memory archive` |
| <a name="review-library-health"></a>[Review library health](guides/memories.md#review-library-health) | `cairn memory health --json` |
| <a name="retire-a-memory"></a>[Retire a memory](guides/memories.md#retire-a-memory) | `cairn memory retire ID` |

## Import memories and configuration

| Task | Menu or command |
| --- | --- |
| <a name="bring-in-existing-memories"></a>[Bring in existing memories](guides/imports.md#bring-in-existing-memories) | **Local → Import files** |
| <a name="review-a-file-or-select-specific-topics"></a>[Review a file or select specific topics](guides/imports.md#review-a-file-or-select-specific-topics) | **Local → Import files → Markdown file…** or **Claude Code topics…** |
| <a name="review-memories-and-skills-together"></a>[Review memories and skills together](guides/imports.md#review-memories-and-skills-together) | **Review imports** |
| <a name="connect-an-optional-obsidian-folder"></a>[Connect an optional Obsidian folder](guides/imports.md#connect-an-optional-obsidian-folder) | `cairn vault status` |
| <a name="import-private-memories-from-a-script"></a>[Import private memories from a script](guides/imports.md#import-private-memories-from-a-script) | `cairn import --private` |
| <a name="import-instructions-skills-and-reviewed-notes"></a>[Import instructions, skills and reviewed notes](guides/imports.md#import-instructions-skills-and-reviewed-notes) | `cairn scan`, `cairn import` |
| <a name="reviewing-imports"></a>[Reviewing imports](guides/imports.md#reviewing-imports) | `--report`, `--dry-run` |
| <a name="additional-providers"></a>[Additional providers](guides/imports.md#additional-providers) | `cairn detect` |

## Control startup delivery

| Task | Menu or command |
| --- | --- |
| [Copy one revision](guides/delivery.md#copy-one-note) | **s** on a note → **.cairn** |
| [Compare who receives a note with what gets copied](guides/delivery.md#preview-one-recipient) | **g** on Overview → **c** → **Only entries** |
| <a name="sync-to-your-providers"></a>[Sync to your providers](guides/delivery.md#sync-to-your-providers) | **Agents → Manage sharing** |
| <a name="automate-delivery"></a>[Automate delivery](guides/delivery.md#automate-delivery) | `cairn filters codex --json`, `cairn sync --to codex` |
| <a name="your-local-module"></a>[Your local module](guides/delivery.md#your-local-module) | `cairn sync --to local` |
| <a name="compare-two-agents"></a>[Compare two agents](guides/delivery.md#compare-two-agents) | `cairn agent compare claude codex` |
| <a name="preview-startup-context"></a>[Preview startup context](guides/delivery.md#preview-startup-context) | `cairn agent context codex` |
| [Install an explicit command](providers/command.md) | `cairn skill status codex`, `cairn skill enable codex` |

## Refresh sources and resolve conflicts

| Task | Menu or command |
| --- | --- |
| <a name="automatic-memory-sync"></a>[Automatic memory sync](guides/refresh.md#automatic-memory-sync) | `cairn sync --json` |
| [Read the full status or retry sync](guides/refresh.md#review-a-status-or-retry-sync) | **F2** for status, **Enter** on the issue count, **r** on Overview to retry |
| <a name="review-a-memory-conflict"></a>[Review a memory conflict](guides/refresh.md#review-a-memory-conflict) | **Settings → Memory conflicts** |
| <a name="review-from-the-command-line"></a>[Review from the command line](guides/refresh.md#review-from-the-command-line) | `cairn conflicts --report` |

## Follow and publish modules

| Task | Menu or command |
| --- | --- |
| <a name="follow-a-shared-module"></a>[Follow a shared module](guides/modules.md#follow-a-shared-module) | `cairn source add`, `cairn module list` |
| <a name="publish-a-module"></a>[Publish a module](guides/modules.md#publish-a-module) | `cairn source init`, `cairn source check` |
| [Inspect one note before subscribing](guides/community.md#inspect-a-published-example) or [write a source README](guides/community.md#readme-template) | `cairn source add` with `--ref` |
| [Share pins with a team](guides/backup.md#share-pins-in-a-team-pull-request) | `cairn config export` with `--pin-for-sharing` |

## Connect a project to coding agents

| Task | Menu or command |
| --- | --- |
| <a name="recognise-a-project"></a>[Recognise a project](guides/projects.md#recognise-a-project) | `cairn project status`, `cairn project bind` |
| <a name="switch-agents"></a>[Switch agents](guides/projects.md#switch-agents) | **Settings → Switch agent** |
| <a name="set-up-several-agents"></a>[Set up several agents](guides/projects.md#set-up-several-agents) | `cairn setup` |
| <a name="repair-a-project-connection"></a>[Repair a project connection](guides/projects.md#repair-a-project-connection) | `cairn agent status`, `cairn agent repair` |
| <a name="project-memory-access"></a>[Project memory access](guides/projects.md#project-memory-access) | `cairn agent disconnect` to revoke access |
| <a name="switch-from-the-command-line"></a>[Switch from the command line](guides/projects.md#switch-from-the-command-line) | `cairn switch codex --with-memory` |
| <a name="automate-routine-tasks"></a>[Automate routine tasks](guides/projects.md#automate-routine-tasks) | `cairn agent search`, `remember`, `correct`, `wrap-up` |
| <a name="try-a-cursor-decision-in-antigravity"></a>[Try a Cursor decision in Antigravity](guides/projects.md#try-a-cursor-decision-in-antigravity) | **Import files → Cursor** |
| <a name="switch-from-claude-code-to-codex"></a>[Switch from Claude Code to Codex](guides/projects.md#switch-from-claude-code-to-codex) | **Switch agent → Codex** |
| <a name="use-antigravity"></a>[Use Antigravity](guides/projects.md#use-antigravity) | **Switch agent → Antigravity** |

## Hand off work on a branch

| Task | Menu or command |
| --- | --- |
| <a name="wrap-up-and-resume"></a>[Wrap up and resume](guides/handoffs.md#wrap-up-and-resume) | `cairn agent handoff`, `cairn handoff reminders` |

## Manage agent preferences

| Task | Menu or command |
| --- | --- |
| <a name="project-preferences"></a>[Project preferences](guides/preferences.md#project-preferences) | `cairn preferences list` |
| <a name="team-suggestions"></a>[Team suggestions](guides/preferences.md#team-suggestions) | `cairn team list` |
| <a name="personal-defaults"></a>[Personal defaults](guides/preferences.md#personal-defaults) | `cairn preferences defaults list` |
| <a name="take-a-preference-to-another-machine"></a>[Take a preference to another machine](guides/preferences.md#take-a-preference-to-another-machine) | `cairn preferences portable` |

## Work with private discussions

| Task | Menu or command |
| --- | --- |
| <a name="private-project-discussions"></a>[Private project discussions](guides/discussions.md#private-project-discussions) | `cairn thread list` |
| [Paste messages or open an export](guides/thread-import.md) | `cairn thread import` |
| [Continue with another agent](guides/thread-resume.md) | `cairn thread resume`, `cairn thread reply` |
| <a name="cli-equivalents"></a>[Work with discussions in the CLI](guides/discussions.md#cli-equivalents) | `cairn thread search`, `show`, `open`, `promote`, `export`, `redact`, `delete` |

## Settings, instructions and skills

| Task | Menu or command |
| --- | --- |
| <a name="preferences-that-travel-with-you"></a>[Preferences that travel with you](guides/configuration.md#preferences-that-travel-with-you) | `cairn settings list --json` |
| [Choose terminal colours](guides/configuration.md#choose-terminal-colours) | `cairn settings set theme light`, `cairn settings reset theme` |
| <a name="share-a-memory"></a>[Share a memory](guides/configuration.md#share-a-memory) | **s** on a memory |
| <a name="update-providers-from-cairn"></a>[Update providers from Cairn](guides/configuration.md#update-providers-from-cairn) | **Adopt configuration**, **Managed files** |
| <a name="restore-into-a-staging-directory"></a>[Restore into a staging directory](guides/configuration.md#restore-into-a-staging-directory) | `cairn inventory`, `cairn diff`, `cairn apply` |
| <a name="native-staging-limits"></a>[Native staging limits](guides/configuration.md#native-staging-limits) | `--to`, `--client` |
| [Rebuild private metadata and checksums](guides/configuration.md#restore-into-a-staging-directory) | `cairn init` |

## Back up and restore a library

| Task | Menu or command |
| --- | --- |
| <a name="restore-on-another-machine"></a>[Restore on another machine](guides/restore.md#restore-on-another-machine) | **Settings → Backup & automation** |
| <a name="try-it-offline"></a>[Try it offline](guides/restore.md#try-it-offline) | `cairn memory add`, `search`, `backup`, `restore` |
| [Export a configuration](guides/backup.md#export-a-new-configuration) | `cairn config export` |
| [Back up the portable library](guides/backup.md#back-up-to-a-git-branch) | `cairn repo set`, `cairn repo push --dry-run` |
| [Recover a Git backup](guides/backup.md#recover-on-another-machine) | `cairn repo restore` |
| [Sync two machines](guides/backup.md#sync-two-machines) | `cairn repo sync status` |
| [Schedule background refresh](guides/backup.md#opt-into-background-sync) | `cairn schedule status` |
