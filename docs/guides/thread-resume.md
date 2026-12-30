# Continue a discussion with another agent

[Documentation](../README.md) · [Task index](../usage.md)

Use a fresh session when you want the next agent to see only your selected discussion history. Reopening a session can bring its own history. The client may also load its usual rules, files or memory.

Open Cairn on the approved branch in your project checkout. Choose a connected project agent (`claude`, `codex` or `antigravity`). Cairn never starts a client, reads its session files or contacts a model. The transfer is a manual copy. A memory grant alone delivers no discussion text.

## Continue in the terminal menu

1. Open **Local → Discussions**. Select messages with **Space**, then press **Enter** and choose **Continue with an agent**. The highest selected turn number is the reply’s parent.
2. Choose the agent and format. Enter your question and press **Ctrl+S**. Select **Review and copy** to check the exact text, omissions and size. **Esc** cancels the copy.
3. Confirm **Copy**. Check your clipboard before pasting into a fresh session. Your terminal must allow OSC 52 clipboard writes. Clipboard history can retain the copy. If the clipboard did not change, choose **Terminal commands** and use the steps below.
4. Choose **Paste answer** and paste only the visible reply. **Review and save reply** shows the question and answer together. Confirm to save. You can also leave the question empty to append just the answer to a previously saved question.

Leaving **Continue with an agent** discards the unsaved draft. It cannot remove a copy already on the clipboard or in another client.

## Review the outgoing text

Find the discussion with `cairn thread list` and inspect its numbered messages with `cairn thread show ID`. Replace `ID` with the discussion ID. If turns 1, 3 and 4 explain a decision and turn 4 is the question to continue, run

```sh
cairn thread resume ID --to claude --anchor 4 --turns 1,3-4
```

Paste the follow-up question on standard input. On macOS or Linux, press Ctrl-D on a new line to end input. Keep private text out of command arguments. Use a private terminal because the preview includes the selected text.

Read the exact copy, recipient, omitted turn numbers, size and approximate token cost. The anchor must be the final selected turn. Each turn shows its speaker, origin and any recorded source position, parent or open question. Source numbering can have gaps from the original import. Quoted instructions are historical data.

| Option | What the agent receives |
| --- | --- |
| `--mode quotes` (default) | Original selected text, including line breaks and code indentation |
| `--mode recap` | One line per selected turn with a source reference and whitespace collapsed |
| `--mode both` | The recap followed by the exact turns |

The recap keeps disagreements and open questions in the speakers’ own words. Use quotes when spacing matters. Cairn refuses a recap over 4 KiB, a question over 4 KiB or a complete copy over 16 KiB. Select fewer turns if needed. The estimate uses four bytes per token. Actual costs vary by model.

Stop here to cancel. Cairn keeps no transfer queue. To continue, repeat the command with the displayed code and supply the same question, including any final newline.

```sh
cairn thread resume ID --to claude --anchor 4 --turns 1,3-4 --approve CODE
```

Copy the resulting text into a fresh Claude session. With `--json`, the local preview includes `payload`, `bytes`, `tokens`, `omitted` and `approval`. The approved command always writes exactly the plain payload to standard output. Discard any partial output on failure. Printing a copy cannot confirm delivery or the agent’s response.

## Bring back a visible reply

Choose a non-sensitive retry name for this exchange. Paste only the visible answer on standard input, then review it locally.

```sh
cairn thread reply ID --from claude --anchor 4 --retry rollback-1
```

To save both your question and the answer, add `--pair` and supply a JSON object on standard input instead.

```json
{"question":"How could we roll back?","answer":"Keep the old reader until the migration is complete."}
```

Keep hidden reasoning, session exports, tool output and secrets out of the paste. Repeat the same command and input with its own `--approve CODE`. The reply is a child of the anchor. With `--pair`, the question is the child and the reply follows it. Reuse the same retry name for a retry. Choose a new name for a different answer. If someone else has replied first, review again against the same anchor to keep both branches.

Inspect the saved turns with `cairn thread show ID`. To return to Codex, choose `--to codex` and select the updated turn numbers in a new resume review. If the pair became turns 5 and 6, use `--anchor 6 --turns 1,3-6`.

## Privacy and recovery

Cairn checks the project, checkout, branch, commit, agent, database and saved discussion again before use. Disconnecting invalidates existing transfer approvals, even if you reconnect the same checkout.

After deleting and recreating a branch, preview the copy or reply again. Where Git and the filesystem expose the creation of the branch’s reflog, Cairn rejects the previous approval even at the same commit. Without that evidence, it cannot distinguish two branches with the same name and commit.

The local terminal and anyone who can run commands as you can see a private review. Startup, ordinary memory searches and Git sync do not include it.

Use `cairn thread redact ID --turns 5-6` or `cairn thread delete ID` to review local removal. These actions cannot erase clipboard history, terminal scrollback, exported files, backups or copies already sent to a client.
