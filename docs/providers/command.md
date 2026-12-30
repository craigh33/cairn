# Optional Cairn command

Connect a receiving agent first. Its startup hook can supply memories without installing this command. The command offers explicit recall and refresh. Personal saves need separate approval.

## Install and review

```sh
cairn skill enable codex
cairn skill enable codex --apply
cairn skill status codex
```

Use `claude` for Claude Code. To allow personal saves, preview again with `--write` and repeat with `--write --apply`. Applying without `--write` turns personal saves off. The command file contains usage instructions only. An existing unrelated or modified bundle blocks installation. Review the command in a fresh session.

| Client | Invoke | Files |
| --- | --- | --- |
| Codex | `$cairn` | `~/.codex/skills/cairn/SKILL.md` and `agents/openai.yaml` |
| Claude Code | `/cairn` | `~/.claude/skills/cairn/SKILL.md` |

Cursor can also search the Claude skills directory. Check its skill list before enabling the command if you use both clients. The Claude command contains no notes. It runs with the permissions you grant to Claude.

In disposable Linux arm64 profiles, Claude Code 2.1.352 and Codex CLI 0.179.0 included the command body in the first request only on explicit invocation. A synced note reached both clients before installation, while installed and after removal. The local endpoint requested no tool calls.

[Codex](https://developers.openai.com/codex/skills/) uses `allow_implicit_invocation: false`. Codex CLI 0.179.0 listed the client-specific path in an isolated profile. Check discovery on other versions. [Claude Code](https://code.claude.com/docs/en/skills) uses `disable-model-invocation: true`. Cairn skips clients where manual-only invocation is unverified, including [Antigravity](https://antigravity.google/docs/skills/). A project skill can share the name. Check its path before selecting it.

## Ask explicitly

- `$cairn remember that I use additive migrations`
- `/cairn recall our migration decision`
- `$cairn refresh`

The agent runs the equivalent command through the installed CLI. No prompt monitor, generated memory store or transcript is needed.

```sh
cairn skill remember codex -- 'Use additive migrations'
cairn skill recall claude -- migrations
cairn skill refresh codex
```

Eligible personal saves can be copied to `.cairn` and reach other approved agents. A hosted model may receive the text. Recall only returns current revisions approved for the selected agent. The CLI checks the machine's library, store and provider grant. A process with shell access as your user can invoke it directly. Review client tool permissions before enabling access.

A repeated request cannot overwrite a later correction or restore a deleted command-created decision. Deleting a decision imported from another machine also blocks repeats on this machine. Its portable copy stays available to other machines. If you retire a decision, repeating the request returns `previously deleted` on any machine with that retirement in its database or `.cairn`.

For a project decision, add `--project garden` before `--` from that project's approved checkout. A project save requires the existing [project memory setup](switching.md). Keep project preferences under separate review.

## Disable

```sh
cairn skill disable codex --apply
```

This revokes command access on this machine and leaves the files in place. Automatic memory delivery and existing notes are unchanged.

You can disable or remove the command while the SQLite file is unavailable. In `skill status`, `saved_grant` and `saved_personal_write` show permissions that could return with the database even when `enabled` and `personal_write` are false. Revoking access clears both saved permissions. The **Agents** menu also offers **Disable saved command** or **Remove command files** for a disconnected agent.

## Remove command files

Open **Agents → Codex → Optional Cairn command → Remove command files** or run the preview and check the paths before applying.

```sh
cairn skill remove codex
cairn skill remove codex --apply
```

Use `claude` for Claude Code. Removal revokes command access first, even when the database is offline. It also works after disabling the command. Cairn keeps edited, linked and pre-existing bundles, including older installations without proof of ownership. Check the reported directory manually if cleanup is needed. Start a new session to check discovery.
