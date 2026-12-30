# Work with private discussions

[Documentation](../README.md) · [Task index](../usage.md)

[Import messages](thread-import.md) · [Continue with another agent](thread-resume.md) · [Keep a shorter handoff](handoffs.md)

## Private project discussions

Open Cairn in a Git checkout. Choose **Local → Discussions → Import a discussion** to [paste a short exchange or review a Cairn export](thread-import.md). Select the turns you want and hide sensitive details before confirming. You can use [branch handoffs](handoffs.md#wrap-up-and-resume) without saving a discussion.

In **Local → Discussions**, press **/** to find a title or phrase in this project. **Enter** opens the discussion at the first match. Each message shows who spoke, the source and any parent or unresolved question. Press **Enter** to read the full message, then **Enter** for actions. **Read parent** follows a reply back to its source. **Esc** returns to the previous view. Use **Space** to select several turns.

- **Mark as open question** keeps a decision visible for follow-up. Choose **Resolve question** once you have an answer.
- **Review decision as memory** shows the exact turn, a link back to it and the effect of saving. Confirming saves that turn as a project memory and syncs it immediately if your settings allow it. Other turns stay private. If the save succeeds but sync fails, retry with `cairn sync`.
- **Export selected turns** makes an independent excerpt when you omit messages. It keeps the original turn IDs and removes links to missing parents. **Export whole discussion** preserves the original discussion ID and revision for recovery. Choose a new private JSON file outside repositories, agent profiles, the library and private state.
- **Redact selected turns** replaces text with a placeholder. **Delete whole discussion** removes it from search and invalidates pending reviews. [Earlier copies and database backups](../architecture/storage.md#private-discussions) can retain text. Previously promoted memories have their own lifecycle.

Choose **Continue with an agent** and select the agent, format and follow-up question. **Review and copy** previews exactly which turns will go to the clipboard. Paste them into a fresh session yourself. Use **Paste answer** and **Review and save reply** to add the visible response under the last selected turn. [Terminal commands](thread-resume.md) are available if the clipboard is blocked. See the [client checks and limitations](../providers/conversations.md).

If you delete and recreate the branch, review the copy or reply again even if the commit is unchanged.

### CLI equivalents

Run `cairn thread list` to find the ID. Supply searches and new titles on standard input. For changes, stop after the review to cancel or repeat with `--approve CODE` and the same input. Add `--json` for scripts.

```sh
cairn thread search
cairn thread show ID --turns 1-2,4
cairn thread open ID --turns 4
cairn thread resolve ID --turns 4
cairn thread promote ID --turns 2
cairn thread rename ID
cairn thread export ID --output "$HOME/discussion.json"
cairn thread redact ID --turns 3
cairn thread delete ID
```
