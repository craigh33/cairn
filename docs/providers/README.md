# Provider evidence

[Switch a project](../usage.md#switch-from-claude-code-to-codex) between Claude Code, Codex and Antigravity with compatible skills and optional access to Cairn memories. See [what carries across](switching.md).

Cairn refreshes portable notes and enabled Claude topics on launch. [Share a memory](../usage.md#share-a-memory) writes an explicitly approved copy as active guidance. The five project destinations and four supported personal destinations have been checked with local fixtures and Cairn’s own readers. Verify activation with your client. Output below refers to staging in a directory chosen by the user. Direct writes to generated agent memory stores are unsupported.

| Client | Instructions and rules | Inactive notes | Skills | Verification |
| --- | --- | --- | --- | --- |
| [Claude Code](claude.md) | Read and stage guidance and native path rules | Local topics and reviewed excerpts | Authored bundles and explicit-only translation | Fixtures and initial request inspection on Claude Code 2.1.346 |
| [Codex](codex.md) | Read the effective chain and stage compatible guidance | Reviewed excerpts only | Shared bundles and explicit-only translation | Fixtures and initial request inspection on CLI 0.172.0-alpha.2 |
| [Cursor](cursor.md) | Read project MDC files and preview only | Project excerpts | Project discovery and preview | Fixtures. CLI requires sign-in |
| [Kiro](kiro.md) | Read steering and stage native v3 modes | Reviewed Markdown. JSONL pending a versioned sample | Native staging and opt-in shared discovery | Fixtures. CLI requires sign-in |
| [Antigravity](antigravity.md) | Read App or CLI rules and stage compatible defaults | Reviewed excerpts | Default roots with workflow collision checks | Fixtures. CLI requires sign-in |

Cairn translates compatible Claude and Codex content. Antigravity can also receive their unrestricted project skills. Private notes enter the checkout through an explicit portable share, push or backup. Library staging never turns notes into instructions.

[Obsidian](obsidian.md) is an optional source and destination for inactive notes. Review imports, agent search and individual publications separately.

## Moving between agents

A compatible skill can move as a bundle. A learned memory needs a way for the destination to retrieve it. On a clean machine, approved portable notes are searchable in Cairn even when the source agent is absent. See the [Claude to Codex memory experiment](codex.md#claude-code-memory-import) for the limits of native import.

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
