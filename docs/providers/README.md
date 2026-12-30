# Provider evidence

[Documentation](../README.md) · [Add a provider reader](../architecture/README.md#adding-a-provider) · [Detection](detection.md)

Start with the agent you already use. Pick a decision you want to keep, [import it](../guides/imports.md#bring-in-existing-memories) and press **/** in Cairn to find it. For a complete example, [take a Cursor decision into Antigravity](../guides/projects.md#try-a-cursor-decision-in-antigravity).

## Start with your agent

Cairn can import a Markdown excerpt you review from any of these agents. Automatic discovery of native memories currently covers Claude Code project topics. Cairn also refreshes portable notes from `.cairn`. It never writes to generated stores or reads session histories.

To continue a discussion in another agent, [check which clients can export a conversation](conversations.md) and paste only the reviewed exchange into a fresh chat.

| Provider | Bring in a memory | Find a project decision on demand | User startup file |
| --- | --- | --- | --- |
| [Antigravity](antigravity.md) | Reviewed excerpt | `/cairn` | [`~/.gemini/config/hooks.json`](antigravity.md#automatic-memory-sync) |
| [Claude Code](claude.md) | Automatic topics or reviewed excerpt | `/cairn` | [`~/.claude/settings.json`](claude.md#automatic-memory-sync) |
| [Codex](codex.md) | Reviewed excerpt | `$cairn` | [`~/.codex/hooks.json`](codex.md#automatic-memory-sync) |
| [Cursor](cursor.md) | Reviewed project excerpt only | Search in Cairn | [`~/.cursor/hooks.json`](cursor.md#automatic-memory-sync) |
| [Kiro](kiro.md) | Reviewed excerpt. JSONL exports are unsupported | Search in Cairn | [`~/.kiro/hooks/cairn.json`](kiro.md#automatic-memory-sync) for CLI v3 |

## Automatic memory sync

**By default, approved agents receive eligible synced notes across projects at startup.** Press **g** on Overview to choose which agents receive them. Use **Space** to toggle recipients, **Enter** to review the copies and commands, then **y** to confirm. Each person chooses their own recipients on each machine after restoring a trusted `.cairn` library. You can work outside a Git checkout.

The CLI takes the complete recipient list. Choose from `antigravity`, `claude`, `codex`, `cursor` and `kiro`. The first command previews the new selection. Applying it refreshes supported sources.

```sh
cairn sync --to codex,claude
cairn sync --to codex,claude --apply
```

**Review who can read your dotfiles.** Enabling sync copies eligible current and future memories into `.cairn` before offering them to agents. This includes eligible notes saved with `import --private`. Anyone with the files can read them. [Git backup](../guides/backup.md) and [two-way Git sync](../guides/backup.md#sync-two-machines) each require separate approval. A hosted model may receive the text.

Cairn adds a command to each selected user file above. It leaves project files and instructions alone. Keep a trusted `cairn` on the client's PATH, check the linked approval steps and start a new session. If a hook file conflicts with the command, review the file before trying again.

- Launch Cairn, press **r** on Overview or run `cairn sync` to refresh copies. Cairn skips conflicts, suspected secrets, linked Obsidian notes and notes restricted by folder, recipient or activation condition.
- Press **g** then **c** to restrict the highlighted agent or enable the [optional command](command.md). The user command requires explicit invocation. It is independent of project recall.
- If the database is unavailable, startup can use the last verified local copy. Local revocations and exclusions still apply. A remote edit or deletion can take effect only after this machine reconnects.
- [Subscribed modules](../architecture/catalogue.md) require local approval and a selected destination. Their content stays in private storage.
- At startup, Cairn checks each portable copy against the approved revision. It applies the agent’s filters and sends each matching note to the hook, including notes from other projects. Each record includes its source, project label, ID, revision and text. An empty project label means personal.
- In **Memories**, **Ready for** means a hook is configured. **Sent to** means Cairn returned this revision to that hook. Clients may shorten long responses or save them to disk. The [client checks](switching.md#user-hook-check) show which notes reached the first request in a small test.

To stop automatic copies and delivery, press **g**, **x**, **Enter**, **y** on Overview or run `cairn sync --to none --apply`. Existing copies and inactive hook entries remain. Previous conversations may retain the text.

## Project access and guidance

For checkout-only access, leave automatic sync off. [Switch agent](../guides/projects.md#switch-agents) can install a skill to look up eligible notes on demand. The receiving agent can use the same project library regardless of which provider supplied the note. Review [who can run the commands](../guides/projects.md#project-memory-access) before granting access.

The [local MCP evaluation](local-mcp.md) compares the skill with a test-only way to search and propose decisions. Cairn ships no MCP server.

To make one decision apply as a rule, [share a memory](../guides/configuration.md#share-a-memory) and approve the destination and diff. Cairn can write project guidance for all five providers and personal guidance for all except Cursor. Sharing writes an active copy. The original remains a memory.

[Obsidian](obsidian.md) is an optional source and destination for inactive notes. Review imports, agent search and individual publications separately.

## Moving between agents

Open **Adopt configuration** to [review skills and rules](../guides/imports.md#import-instructions-skills-and-reviewed-notes). The Library can [stage files in a separate directory](../guides/configuration.md#restore-into-a-staging-directory) before installation. The table covers that workflow. [Switch agent](switching.md) installs compatible project skills directly after review.

| Provider | Rules and skills | Verification on Linux unless stated |
| --- | --- | --- |
| Antigravity | Read App or CLI defaults and stage compatible bundles. Check workflow name collisions. | [CLI 1.6.1 on macOS and 1.5.30 on Linux](antigravity.md#installed-cli-check) required sign-in. Hook tests used synthetic events. |
| Claude Code | Read and stage guidance, native path rules and compatible skills. | [2.1.346](#claude-code-and-codex-round-trip) included the expected skills in test requests. |
| Codex | Read the effective instruction chain and stage guidance and compatible skills. | [CLI 0.177.4](switching.md#verification) passed scripted recall checks. |
| Cursor | Discover project MDC rules and skills. Preview only. | [Agent CLI 2026.12.10-bbb5732](cursor.md#installed-cli-check) required sign-in. |
| Kiro | Read native steering and skills. Opt in to shared skill discovery. Stage native bundles and v3 steering. | [CLI 3.10.2](kiro.md#installed-cli-check) required sign-in. |

The file checks use local fixtures. Verify activation in your own client. On a [new machine](../guides/restore.md#restore-on-another-machine), portable notes are searchable without installing the source agent. Enable project access again in the receiving checkout.

On 14 December 2026 the personal and project skill checks below also passed with Claude Code 2.1.346 and Codex CLI 0.177.4 on Linux. That Codex version advertised the ordinary skill by name and path. The manual-only skill remained absent until explicitly requested. The checks inspect requests sent to a local test endpoint and do not measure model behaviour.

## Editing conditional rules

Edit the Markdown body in your checkout to change the guidance. Cairn records a SHA-256 fingerprint of the original selector in `cairn.json` under `native.selector`. It checks Kiro file patterns and auto names and descriptions, Cursor globs and agent descriptions, and Antigravity globs and model decision descriptions before preview or staging.

If a selector changed or an older checkout lacks it, review the rule in its native location and import it into a fresh checkout. Compare the two checkouts and carry over any reviewed body edits. Keep the previous checkout until you have verified the new preview. The manifest is part of the review and must be trusted alongside its files.

## Claude Code and Codex round trip

Use Python 3.10 or newer and Git on Linux. From the repository root, build Cairn and run the offline file checks. The script creates empty homes for the source and destination, imports synthetic guidance and two skills, and rebuilds the private index from the dotfiles checkout. It compares the preview with the applied paths and expects an empty second diff.

```sh
make build
python3 docs/providers/check_profiles.py
go test ./internal/cli -run 'TestPortableRestore|TestScopeAndFallback' -count=1
```

To inspect the context assembled by installed binaries, pass absolute paths to the native Claude Code and Codex executables. The script uses temporary homes, a synthetic key and a loopback endpoint that returns an error. It runs no model inference. It does not isolate system-wide client settings. Use a clean test environment.

```sh
python3 docs/providers/check_profiles.py --claude /path/to/claude --codex /path/to/codex
```

On 13 December 2026, all four combinations passed on Linux x86-64 with Claude Code 2.1.346 and Codex 0.172.0-alpha.2. The receiving client included the guidance and ordinary skill description and omitted the manual-only description in both directions, for both personal and project scope. A second request used `/local-explicit` in Claude Code and `$local-explicit` in Codex. Both clients included the manual skill body only after the explicit request. The ordinary skill body stayed absent. This verifies context assembly without testing model adherence.

The Go tests also check a scoped Claude rule, a conflicting user edit, an unmatched project and an existing AGENTS.md fallback. Claude selectors have no verified Codex equivalent. Cairn preserves the native rule and rejects the translation. A selected memory stays inactive.

## Verification

Use a temporary home and repository. Copy only the documented synthetic examples to the client’s native discovery paths. Record the product, version, OS, surface, settings and effective instructions. Test a duplicate, a narrower scope and a second run. Check what the client loads after rendering. Track read and write evidence separately. A parsed fixture alone cannot prove activation in an installed client.

## Skill dependencies

Scan and inventory flag missing local Markdown links and images. Staging checks them again against the selected bundle, including references in companion Markdown files. Keep local assets within the bundle. Cairn never fetches web links or runs scripts. It cannot infer dependencies from prose, code or shell commands. Review compatibility metadata and required tools before using a skill. Codex bundles with declared tool dependencies stay inactive pending review.
