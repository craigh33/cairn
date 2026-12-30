# Import part of a discussion

[Documentation](../README.md) · [Task index](../usage.md)

Open Cairn inside the project's Git checkout. You can review and save private discussions without connecting an agent. Use a private terminal because the preview shows the selected words.

## From the menu

1. Go to **Local → Discussions → Import a discussion**.
2. Choose **Paste transcript** and paste a numbered exchange like the one below in one go. Enter the source agent and a short conversation name. To restore a Cairn JSON file instead, choose **Open Cairn export** and enter its path.
3. **Turns** selects messages by number. Leave it blank to include them all. **Redact** can hide a whole message or part of one. For example, enter `2,4:7-13` to hide message 2 and characters 7 through 13 of message 4.
4. Choose **Review and save**. Check the project, speakers, omissions and text. Choose **Apply** to save. **Esc** goes back to the draft. Press **Esc** again to discard it.

The paste screen requires a terminal with bracketed paste. You can also use `cairn thread import` directly.

## Which checkout can see the discussion?

When Cairn infers a project name from a path, the discussion stays with that checkout. If you move to a new checkout, [confirm the project](projects.md#recognise-a-project) before opening the same private discussions there. This requires access to the same database. A project binding gives agents no automatic access to discussion text.

## Paste visible messages

Copy just the messages you want from one agent. Start a numbered transcript with a single-line title. For example, run this command and paste the text below.

```sh
cairn thread import --source codex --stream rollout --turns 1-2,4 --redact 4:7-13
```

```text
Title: Migration
1 user: Can older clients still read this field?
2 agent: Yes. Accept both names first.
| Keep the old name until all readers have upgraded.
3 user: What else should we discuss?
4 agent: Check staging first.
```

End the input with **Ctrl+D** on an empty line in a Unix terminal. On Windows use **Ctrl+Z** then **Enter**. The preview leaves out turn 3 and shows `Check [redacted] first.` for turn 4. Verify the project, speakers, source numbers and text. To save, repeat the same command with `--approve CODE` using the displayed code and supply exactly the same input. You can redirect a private transcript into both commands with `< transcript.txt`.

- Keep titles, questions, answers and sensitive words off the command line. Use short, non-sensitive labels for the agent and stream. Reuse the stream for later messages from this conversation.
- Number messages consecutively from 1. Use only `user` and `agent`. Prefix each continuation line with `| ` including the space. Further indentation and Markdown are preserved. Use a bare prefix with the space for a blank line.
- Without `--turns`, every message is selected. Give ranges in ascending order. Use `--redact 2` to replace the entire second message, or `--redact 2:4-8` for characters 4 through 8 of its text. Count Unicode code points from 1, including line breaks. Repeat the flag for later spans.
- Remove credentials, tools, instructions from hidden roles, attachments and other projects before pasting. Cairn rejects recognisable sensitive text and hidden message formats. Manual review is still necessary.
- Input and the saved JSON record must each fit in 1 MiB. Each of up to 256 messages can contain 64 KiB. The title can contain 160 bytes. Use UTF-8.

## Import a Cairn export

```sh
cairn thread import --file "$HOME/rollout.json" --turns 1-3
```

Choose a regular, unlinked Cairn v1 JSON export for this project. You can also pass the export on standard input without `--source` or `--stream`. Include the parent of a reply unless that parent is already saved. Each message keeps its own agent and original source position when available.

The same selection leaves saved messages unchanged. To add later messages, keep the original numbering and select only the new range. A conflicting edit requires a new review. Earlier redactions stay in place. Reapply partial redactions when selecting those turns again.

Saved discussions stay in the private database, outside memory sync and the portable library. Use `cairn thread list` to find the ID. Review `cairn thread delete ID` and repeat with its approval code to remove the discussion. Its identity stays blocked against re-import. Copies in files, chat histories and backups can remain.
