# Manage agent preferences

[Documentation](../README.md) · [Task index](../usage.md)

Decide which rules apply to one checkout, which to offer to a team and which to reuse as personal defaults. [Cairn’s own settings](configuration.md#preferences-that-travel-with-you) travel separately.

## Project preferences

In [Switch agent](projects.md#switch-agents), enable capture (**c**) for the agent you’re teaching and startup (**s**) for each recipient. Choose **c** on both sides to teach either agent. Review each client’s hooks.

Try “When you open a PR for this project, include the test commands and their results.” Cairn saves a private suggestion. Open Cairn or press **r** on Overview to refresh the count.

Cairn looks for a single standing instruction. It skips temporary requests such as “for this conversation only” and opt-outs such as “don’t save my prompt”. Capture uses English wording patterns and can miss other phrasing. In **Switch agent**, approve startup alone to stop checking that agent’s prompts in this checkout.

1. Press **v**, select the suggestion and press **r** to choose recipients. Include the original agent if it should receive future corrections.
2. Toggle agents with **Space**, review with **Enter** and confirm with **y**. This replaces the recipient list. Hosted agents can receive the rule. Codex can treat it as a developer instruction.
3. Start a fresh session in the same checkout. Ask “Draft the PR description for this change.” [What the agent receives](../providers/switching.md#project-preferences) depends on its startup settings.

**Correct a rule.** Try “Update my project preference to always list failed checks first in PR descriptions.” The original stays active until review.

1. Open **Project preferences** (**v**). Press **x** on either the original rule or the saved suggestion. Select the other.
2. Press **Enter** to compare, **↑↓** to scroll and **y** to confirm. **Esc** cancels. Cairn keeps the source and recipients and records who suggested the correction.

To edit directly, press **e** and approve recipients again. **d** removes a rule. Existing sessions can retain earlier text.

| Task | What to do |
| --- | --- |
| Use an existing memory | Press **v** on Overview. Cairn checks up to 128 project notes. On a **Found** row, use **g** to change sources, **Enter** to preview and **y** to save a suggestion. **d** hides this wording in the checkout. |
| Find a missing or hidden rule | In **Memories**, expand a group with **g** and press **v** on an unrestricted project note. Confirm with **y**. Later note edits leave the rule alone. |
| Set up a recipient | Enable agents in **Settings → Import sources & storage → Providers**. For **Startup off**, use **w** on Overview, select the agent and press **s**, **Enter**, **y**. Paused recipients stay approved until you replace the list. For a changed or missing hook, use **w** then **i** to inspect the files. Review commands in the agent’s `/hooks` screen. |
| Stop capture | Apply **s** in **Switch agent** to keep startup only. Re-enabling startup resumes delivery. |

Cairn checks short English requests locally. You can put a rule like “Always run tests” on the line after “Remember for this repo”. Use one rule per prompt, up to 320 bytes total. Detection is best effort. Keep sensitive details out. Your configured database (SQLite or PostgreSQL) stores up to 64 rules per checkout. Memory backups omit preferences. [Export a portable copy](#take-a-preference-to-another-machine) to reuse one elsewhere.

## Team suggestions

Open the project checkout and enable project access in **Switch agent**. The author and recipient use the same project label. Open **Settings → Team suggestions**.

1. **Offer project items** lists supported [portable preferences](#take-a-preference-to-another-machine) and [imported project files](configuration.md#update-providers-from-cairn). Press **Space** or **Enter** to toggle each item, then choose **Review selected items**. Choose a new or empty folder outside your library and provider directories. Check the wording before sharing the folder.
2. **Review a folder** reads a local copy. Use **Compare another folder** to see differences between sources with distinct folder names. Rules with the same scope and selectors appear together even when their filenames or selector order differ. Cairn keeps the chosen rule’s original wording and selector order. Choose a suggestion and preview the recipient. **Esc** leaves it pending. **Keep local** records your choice on this machine for that revision.
3. Approve one document for one enabled provider or save a preference for separate recipient review. A source change requires another review. Opening Cairn and running sync leave these suggestions alone.

| Offered item | Where it can go |
| --- | --- |
| Portable project preference | A private, inactive copy. Choose recipients in [Project preferences](#project-preferences). |
| Plain project `CLAUDE.md` or `AGENTS.md` | Claude Code or Codex when native checks preserve scope and fallback. Other tools can also read `AGENTS.md`. |
| Claude `.claude/rules/NAME.md` with project-relative `paths` selectors | Claude Code only, with exactly the same selectors. Codex cannot preserve them. |

The folder contains selected v1 entries in `cairn.json`, their Markdown and any selected `projects/PROJECT/preferences.toml` copies. Use plain Markdown outside hidden subdirectories, without imports, executable bits or extra frontmatter. Cairn skips personal defaults and reads no source settings, hooks, permissions, credentials or agent approvals. Check the text for private information yourself.

For scripts, preview each change and repeat it with `--approve CODE` after review. Substitute the keys from the matching list.

```sh
cairn team list
cairn team offer KEY OTHER_KEY --output ./design
cairn team list --from ./design --from ./writers
cairn team accept design/KEY --from ./design --from ./writers --to claude
cairn team keep writers/KEY --from ./writers
cairn team accept design/PREFERENCE_KEY --from ./design
cairn team remove .claude/rules/docs.md --to claude
```

**Remove from** works without the source folder. Enter the project-relative file path. Cairn only replaces or removes a file that still matches its local approval. Move an unmanaged file aside before accepting a suggestion. If you edited a previously accepted file, move it aside, then review and approve **Remove from** for the same path and provider to clear the previous approval. You can then review the new suggestion. For example, after moving an edited `CLAUDE.md`, preview `cairn team remove CLAUDE.md --to claude` and repeat it with the approval code. Remove a saved preference in **Project preferences**.

## Personal defaults

On Overview, open **Settings → Import sources & storage** and press **p** for **Personal defaults**. The shortcut sequence is **s**, **s**, **p**. Press **a** to add a habit you want to reuse. No agent receives it yet.

In each checkout, enable startup in **Switch agent**. Open **Project preferences** (**v**) → **p**, select a default and press **r** to choose recipients. Use **x** for different wording here, **r** to return to the original or **f** to turn it off here. Editing the original clears all exceptions and approvals.

Project rules take priority within each agent’s 2 KiB startup limit. In **Personal defaults**, **Skipped for** names the affected agents. Press **Enter** for details, then **Esc** and **x** to shorten the rule here. You can shorten skipped defaults one at a time. The preview names agents that will still skip other defaults. Start a new session to try again. If defaults cannot load, check **Settings → Import sources & storage → Personal defaults**.

For scripts, preview `cairn preferences defaults add 'Always report test results.'` and repeat with `--approve CODE`. Find the ID with `cairn preferences defaults list`. Its optional `over_budget` field lists affected agents. Preview and confirm `cairn preferences defaults use ID codex` in each checkout.

## Take a preference to another machine

1. Press **v** on Overview. Select a saved project preference and press **b**. Check the wording and source for private details before confirming with **y**. Anyone with the file can read it.
2. [Restore your dotfiles](restore.md#restore-on-another-machine) and connect the matching project in **Switch agent**. Press **v** → **o** on Overview. Choose a copy with **Enter** and confirm with **y**. It returns as a private suggestion.
3. Press **r** to choose agents with startup enabled. Future edits stay local. To remove a portable copy, press **d** in **Portable preferences**. Local rules, other checkouts and Git history remain.

[Full exports and one-way Git backups](backup.md) include these inactive copies. Two-way Git sync skips them.

For scripts, preview `cairn preferences export ID REVISION`. Use `cairn preferences portable` to find a key for `cairn preferences restore KEY` or `cairn preferences revoke KEY`. Repeat each change with `--approve CODE` after review.
