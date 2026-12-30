# Hand off work on a branch

[Documentation](../README.md) · [Task index](../usage.md)

Use a short summary to continue in the same checkout. To pass exact messages to another agent, [select discussion turns](discussions.md) instead. Start with [Switch agent](projects.md#switch-agents) in your checkout.

## Wrap up and resume

Enable **m** for both clients in the same checkout. Use **s** instead for automatic refresh. Review the hook in the client’s `/hooks` screen. Hooks run local commands with the client’s permissions. Codex requires explicit trust. If a custom hook prevents installation, keep **m** and run `cairn sync` yourself.

| Client | Finish work | Continue in a new session | Startup file |
| --- | --- | --- | --- |
| Antigravity | `/cairn wrap-up` | `/cairn resume` | `.agents/hooks.json` |
| Claude Code | `/cairn wrap-up` | `/cairn resume` | `.claude/settings.local.json` |
| Codex | `$cairn wrap-up` | `$cairn resume` | `.codex/hooks.json` |

To wrap up directly in Cairn, open **Local → Branch handoff** in the approved checkout. You can also reach it from **Settings → Branch handoff**.

1. Check the branch and choose **Write a handoff**. Press **Enter** to edit each field and again to finish it. Only **Next step** is required. Keep the last decision, remaining work and next step to a combined 2,048 bytes, including labels.
2. Choose **Review and save**. Check the branch, commit and wording, then select **Apply**. **Esc** cancels the review. If the working tree changes, **Refresh branch** keeps the draft on the same branch for another review. Leaving the draft keeps any previous handoff.
3. Return to that checkout and branch to **View handoff**, **Replace handoff** or **Clear handoff**. Switching to a hotfix leaves your feature’s next step intact. A clone or linked worktree has its own access and handoffs.

Cairn saves a private summary, the base commit and a fingerprint of the working tree. If the handoff is stale, check the current files before resuming. Choose **Refresh branch** after switching branches.

A tracked symlink can point directly to a tracked regular file in the same checkout. Use a relative path such as `guide.md` or `../guide.md`. Cairn compares the link text without following it. Changing the link or the file requires a fresh review. If a link prevents comparison, check for missing files, absolute paths or links to other links.

Changes inside a Git submodule also require a fresh review. You can leave a deinitialized submodule empty. If Cairn cannot inspect a submodule, back up any local files in that directory. Repair the checkout or move those files to a safe location and leave the directory empty. Then refresh the branch.

If Git takes too long to identify the branch, Cairn retries once. If the final branch check times out after scanning files, Cairn stops the save or clear. Choose **Refresh branch** to review the latest files. Startup keeps its one-second limit and skips the handoff notice if it cannot verify the branch.

If the worktree check times out, Cairn retries once before saving or clearing a branch handoff. If the check still fails or exceeds the [inspection limits](../architecture/storage.md#private-handoffs), you can read the saved summary. The terminal keeps your draft. Choose **Refresh branch** to check again, then review the draft before saving. In the CLI, run `cairn agent handoff` again and wait for a `review` value before making changes.

A detached HEAD, a renamed branch or missing Git metadata cannot identify an earlier branch’s handoff. Use **Review earlier handoff** to inspect a pre-upgrade summary separately. **Clear earlier handoff** removes that summary after confirmation and leaves branch handoffs alone. Keep lasting decisions as memories.

To opt in to a reminder after closing a Claude Code or Codex session, enable startup first. Preview `cairn handoff reminders claude on` or `cairn handoff reminders codex on`, then repeat with `--approve CODE`. Use `off` to stop reminders. Check hook trust in the client. **Needs attention → Branch handoff** lets you draft a summary or **Dismiss reminder**. If a handoff was saved but the reminder could not be cleared, choose **Dismiss reminder**. Closing a session never replaces an approved summary. For clients without a session-end hook, use the explicit wrap-up command or the menu.

Startup refreshes the active project’s portable notes and enabled Claude topics. It can send approved preferences, a handoff notice and a search hint. This project hook leaves notes and handoffs for explicit requests. [Provider sync](delivery.md#sync-to-your-providers) has its own user hook. Cairn reads no transcript. If you see **Cairn refresh incomplete**, run `cairn sync` for a full refresh and check **x** on Overview. Existing memories remain searchable.
