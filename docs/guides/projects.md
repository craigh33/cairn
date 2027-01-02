# Connect a project to coding agents

[Documentation](../README.md) · [Task index](../usage.md)

Work in the Git checkout that should have access. To send memories across projects instead, see [startup delivery](delivery.md).

## Recognise a project

Run Cairn inside the Git checkout and open **Project recognition** on Overview. Open **Project details** to see how Cairn matched the checkout. This check works offline.

1. Choose **Use garden** for an existing project, or **Enter project name** to type a label. With a single unambiguous remote, the review shows when Cairn will save the project name and a remote fingerprint in `.cairn`. The next clone or worktree can suggest the same project after you restore your library.
2. Check the owner and repository before accepting a suggestion. SSH and HTTPS addresses can match. Missing remotes, multiple remotes and conflicting matches need a manual choice. Choose **Keep separate** for a distinct local project or **Skip suggestions** for this checkout.
3. Press **Enter** to review. Choose **Apply** to confirm or press **Esc** to cancel. Open [Switch agent](#switch-agents) separately to grant access. A match carries no permissions, hooks or handoffs from another checkout. All-project provider sync remains independent.

Once confirmed, the terminal uses this project for new memories and manual scans in this checkout. **Settings → Import sources & storage → Default project** still applies elsewhere. Press **p** on Overview to see the current choice. The CLI still defaults to personal notes. Include `--project garden` before the text in `cairn memory add` and `cairn memory search` for that project.

Check the preview before changing projects. It lists any access, startup hooks, capture or session-end reminders that will pause or resume on this checkout. Use **Project recognition → Undo project choice** to remove the saved choice. The portable fingerprint stays available to other checkouts.

Upgrade every machine sharing a library to 0.5 before adding a portable project identity. Cairn 0.4 cannot read a manifest with the `projects` field. To downgrade, pause Git sync on all machines and back up the current library. Remove only the top-level `projects` field from `.cairn/cairn.json` in each copy, including the sync branch. Keep the entries, retirements and plugins. Use 0.4 to preview `cairn config export ./library-check --all` outside the library before resuming work.

From a shell, run `cairn project status` and then `cairn project bind` to review a suggestion, or `cairn project bind garden` to choose a name. The other actions are `cairn project separate`, `cairn project skip` and `cairn project undo`. Repeat the reviewed command with `--approve CODE` from its preview.

## Switch agents

To connect several agents at once, [set up project memory](#set-up-several-agents). To bring over compatible skills as well, choose a single agent. Its default preview covers skills only.

1. Run `cairn` in the Git checkout. Press **/** to find the decision and note its project label.
2. Enable the [provider](imports.md#review-a-file-or-select-specific-topics) first if needed. On Overview, press **w**, choose the next agent and press **p** to cycle to the project with your notes.
3. Press **m**, then **Enter**. Check the project, searchable note count, permissions and files. Press **y** to approve or **Esc** to cancel.
4. Start a new session in that checkout. Try `/cairn What did we decide about migrations?` in Antigravity or Claude Code, or `$cairn What did we decide about migrations?` in Codex. For Cursor and Kiro, [share a decision as guidance](configuration.md#share-a-memory).

Automatic recall is experimental. A model can skip the search or overlook a preference even when its client received the startup instructions. To verify a decision, use the explicit prompt above or run `cairn agent search -- migrations` in the approved checkout.

Press **i** in Switch agent to check existing access and installed files, or run `cairn agent status` (add `--json` for scripts). Preview options start unchecked even if access is already approved. Check hook trust in the client.

| Switch agent | Command flag | What you approve |
| --- | --- | --- |
| Leave options unchecked | None | Compatible project skills and companions. Existing access stays in place. |
| **m** | `--with-memory` | Skills plus [project memory access](#project-memory-access). |
| **s** | `--on-start` | Skills, memory access and [session startup refresh](handoffs.md#wrap-up-and-resume). |
| **c** | `--capture` | All three plus prompt checks for [project preferences](preferences.md#project-preferences). |

Cairn stores compatible skills and destination choices in `.cairn`. Review the [client support and verification notes](../providers/switching.md) before relying on automatic discovery. For individual skills, use [Managed files](configuration.md#update-providers-from-cairn).

### Set up several agents

Run `cairn` in the checkout and press **w**, then **a**. Check the project label. Use **p** to change it or **i** to inspect current access. Choose a level for each enabled agent with **Space**. Press **Enter** to review the files and [shared access](#project-memory-access), then **y** to approve or **Esc** to cancel.

| Level | Effect |
| --- | --- |
| Skip | Requests no changes for this agent. Existing approvals can still apply. |
| **m** Memory | Install the Cairn skill. Keep existing hook files. |
| **s** Startup | Add automatic refresh. Replace any Cairn prompt checks for this agent. |
| **c** Capture | Include startup and check prompts locally for suggested rules. Review them with **v**. |

For the same preview from the command line, name each agent and level. Repeat with `--apply` after checking the project. Use `--project NAME` to select another label.

```sh
cairn setup claude:capture codex:startup antigravity:memory
```

Memory access covers the checkout. Codex and Antigravity share a skill file. Other project skills stay untouched. If a custom hook blocks setup, choose `memory` for that agent and run `cairn sync` yourself. Check hook trust in each client and start a fresh session. Run `cairn agent status` to confirm the saved approvals.

### Repair a project connection

Open Cairn in the checkout. If a previously approved skill or hook is missing or has changed, open **Project connections** under **Needs attention** and choose **Review Codex repair** for Codex. Check the file changes and access level, then select **Apply**. Cairn leaves custom files in place. Review client trust in `/hooks` if a hook was restored and start a new session.

For a scriptable check, inspect `state` and each agent's `attention` in the status report. Use the code from the preview for the same checkout.

```sh
cairn agent status --json
cairn agent repair codex
cairn agent repair codex --approve CODE
```

Reopen **Switch agent** to review a previous project, a replacement checkout or changed storage. You may need to select an older custom project label once after upgrading. **Disconnect checkout** revokes project access for all agents there. It leaves files, private memories and machine-wide [provider sync](delivery.md#sync-to-your-providers) in place.

### Project memory access

**Any process able to run Cairn in the approved checkout can search, add and correct eligible project notes, including future ones. It can read, replace or clear the handoff.** A hosted model may receive queries and results. Review the checkout and shell permissions before approval.

**Reconnecting after an upgrade?** Run `cairn agent status` in the checkout. Older approvals, a replacement checkout at the same path or a change of database can leave access off. Review the project in **Switch agent** and choose memory access again. Enable startup or capture separately for each agent that needs it. Your notes stay in their original database.

After reapproving the same project at the same path, open **Local → Branch handoff → Review earlier handoff** to read a summary saved before 0.6. Versions before 0.5 identified the checkout by path alone. Check the checkout and branch before saving a new handoff. Agents and startup hooks never receive the old summary automatically.

The `agent` commands exclude personal notes, subdirectory notes, restricted targets and detected secrets. Secret detection is best effort. These limits do not restrict other shell commands. Keep a trusted `cairn` on the agent’s PATH and grant permission to run it.

To revoke Switch agent access for all agents in this checkout, run `cairn agent disconnect` there. This revokes project access, startup and capture approvals across all earlier project labels for this checkout. Connecting again requires fresh approval. Review pending thread transfers and handoff changes again before applying them.

Stop machine-wide sync separately with `cairn sync --to none --apply`. Notes, handoffs, preferences and installed files remain. Remove the Cairn hook entry to stop client launches. Check for edits and shared users before deleting the skill under `.agents/skills/cairn/` or `.claude/skills/cairn/`. Deleting the skill alone leaves CLI access enabled.

## Switch from the command line

Run these commands from the Git checkout. Substitute an enabled destination (`antigravity`, `claude` or `codex`). Add `--project NAME` to select a restored project.

```sh
cairn sync
cairn switch codex --with-memory
```

Check the project, [permissions](#project-memory-access), skipped files and skill paths. Only after review, repeat with `--apply` and try a lookup.

```sh
cairn switch codex --with-memory --apply
cairn agent search -- migrations
```

The CLI recomputes the plan on each invocation. If setup stops after writing files, inspect the changes and preview again. After an upgrade, repeat the switch to review any skill updates. Agent search returns up to five matches as JSON.

## Automate routine tasks

Keep private text out of shell history, process listings and logs. Use the latest ID and revision for each operation. If anything changed, fetch the current version and review again.

| Task | Command |
| --- | --- |
| Save a project decision | `cairn agent remember -- 'Use additive migrations'` |
| Correct a search result | `cairn agent correct ID REVISION 'replacement'` |
| Check the current handoff | `cairn agent handoff` returns a `review` value for the current checkout, branch, commit, revision, pending reminders and working tree when available. |
| Save or replace a handoff | `cairn agent wrap-up -- REVIEW 'Migration drafted. Next run integration tests.'` with that value. |
| Clear it | `cairn agent clear-handoff REVIEW`. On a branch, both commands require the complete review value. Update older scripts that pass a revision number. |
| Review preferences | `cairn preferences list` shows recipients and a revision for the whole list. |
| Choose recipients | `cairn preferences approve ID REVISION codex,antigravity` requires startup access for both. |
| Replace an approved rule | `cairn preferences replace APPROVED_ID REVISION SUGGESTION_ID` retains the recipients. |
| Edit or remove a rule | `cairn preferences edit ID REVISION 'new wording'` or `cairn preferences remove ID REVISION` |

Any process with the same local access can use the preference commands. Protect the database and agent shell permissions.

## Try a Cursor decision in Antigravity

Enable both providers in a test checkout. Replace `demo` throughout if you already use that project name. Save “Use additive migrations so older clients can still read invoices.” in `~/decision.md` outside the checkout.

```sh
cairn import --private --from cursor --project demo --file "$HOME/decision.md" --dry-run
```

Check the count. Review the text in the file itself and confirm the project name before saving.

```sh
cairn import --private --from cursor --project demo --file "$HOME/decision.md"
cairn memory search --project demo migrations
cairn switch antigravity --project demo --with-memory
```

Expect one private note. Check the access grant and proposed `.agents/skills/cairn/SKILL.md`. If you approve, apply the switch and check that the agent can find the decision with `"source":"cursor"`.

```sh
cairn switch antigravity --project demo --with-memory --apply
cairn agent search -- migrations
```

Run `cairn agent disconnect` to revoke project access. Your private search still works.

## Switch from Claude Code to Codex

Refresh with **r**. If your named project has zero searchable notes, look for [Claude topics](../providers/claude.md#learned-memory) under a label such as `demo-0144815a`. Verify the notes first if two checkouts share a memory directory.

Press **w**, choose Codex and press **p** to select the matching label. Enable **m** and check the project and count before approving. In scripts, pass the full suggested label to `--project`. Each label keeps its own notes, handoff and preferences. If the earlier label is missing, press **p** on Overview to restore the binding or preview with `--project` and that label. See the [separate Codex native import experiment](../providers/codex.md#claude-code-memory-import).

## Use Antigravity

Enable Antigravity and [switch](#switch-agents) from the repository root. Open that root as the only workspace and check `/skills` and `/hooks`. Antigravity shares `.agents/skills/` with Codex. The CLI and App can both run `.agents/hooks.json`. Check the commands before sharing that file. Capture silently checks only the first model invocation with the required fields. [Signed-in verification is pending](../providers/antigravity.md#project-memory-and-hooks).
