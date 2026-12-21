# Detect local coding agents

Run `cairn detect` to see which agents Cairn recognises and what each reader supports. You can still select a source manually when the client is missing.

```sh
cairn detect
cairn detect --personal --json
cairn detect --repo . --project demo
```

Detection uses your saved project if present and personal scope otherwise. Override the scope with `--personal` or a repository and project name together. The separate `scan` and `import` commands still require explicit project flags. To check the enabled providers from another library, use `--root PATH`.

Cairn reads its own settings, checks command names on PATH and inspects file metadata at known locations. It never starts an agent, lists unrelated projects or reads note contents during detection. It creates no library or database.

## Read the results

`--json` returns an array in enabled provider order. Each row includes the tool, scope, status, a short reason and separate flags for executable, configuration and shared markers. Reports omit local paths and note text.

| Status | Meaning |
| --- | --- |
| `installed` | A matching executable is on PATH. Its identity, version and login state are unverified. |
| `configured` | A matching profile or project marker exists. It may be empty or left from a previous installation. |
| `shared` | Only a shared source such as AGENTS.md was found. More than one agent may read it. |
| `not detected` | No matching executable or marker was found in this scope. |
| `unavailable` | A root is missing, a marker is linked or its type is unexpected. |
| `access denied` | Cairn lacked permission to check a marker. |

The `memory`, `instructions`, `rules` and `skills` fields describe reader capabilities. On first launch, Cairn preselects providers with executable or provider-specific configuration markers. A shared `AGENTS.md` alone does not select any provider. Confirm the list before Cairn reads provider content. Use `cairn sync` or launch the app to refresh supported memories from selected providers. A manual project scan needs a verified mapping or selected directory. All providers accept user-reviewed Markdown excerpts. Cursor needs project scope. Generated Codex stores, Kiro internal memory, client databases and conversations remain excluded.

These selections control which sources Cairn reads. Choose agents to receive notes separately with [**g** on Overview](README.md#automatic-memory-sync).

## Known markers

| Provider | Commands | Personal markers | Project examples |
| --- | --- | --- | --- |
| Claude Code | `claude` | `CLAUDE_CONFIG_DIR` or `.claude/` | `CLAUDE.md`, `.claude/` |
| Codex | `codex` | `CODEX_HOME` or `.codex/`, shared `.agents/skills/` | `AGENTS.override.md`, `.codex/`, shared `.agents/skills/` |
| Cursor | `cursor`, `cursor-agent`, `agent` | `.cursor/` | `.cursor/`, `.cursorrules` |
| Kiro | `kiro-cli`, `kiro` | `.kiro/` | `.kiro/` |
| Antigravity | `agy`, `antigravity` | `.gemini/` | `GEMINI.md`, shared `.agents/` |

A project-level `AGENTS.md` counts as a shared signal for all five. See [provider support](README.md) for scan behaviour and activation limits.
