# Provider evidence

Cairn imports selected content into a portable checkout. Output below refers to staging in a directory chosen by the user. Direct writes to generated agent memory stores are unsupported.

| Client | Instructions and rules | Inactive notes | Skills | Verification |
| --- | --- | --- | --- | --- |
| [Claude Code](claude.md) | Read and stage guidance and native path rules | Selected topics and excerpts | Authored bundles and explicit-only translation | Fixtures and initial request inspection on Claude Code 2.1.346 |
| [Codex](codex.md) | Read the effective chain and stage compatible guidance | Reviewed excerpts only | Shared bundles and explicit-only translation | Fixtures and initial request inspection on CLI 0.172.0-alpha.2 |
| [Cursor](cursor.md) | Read project MDC files and preview only | Project excerpts | Project discovery only | Fixtures |
| [Kiro](kiro.md) | Read steering and stage native v3 modes | Reviewed Markdown. JSONL pending a versioned sample | Native staging and opt-in shared discovery | Fixtures |
| [Antigravity](antigravity.md) | Read App or CLI rules and stage compatible defaults | Reviewed excerpts | Default roots with workflow collision checks | Fixtures |

Cross-provider output is limited to compatible Claude and Codex content. Private database notes only enter the checkout via an explicit push or backup. No CLI action turns notes into instructions.

## Verification

Use a temporary home and repository. Copy only the documented synthetic examples to the client’s native discovery paths. Record the product, version, OS, surface, settings and effective instructions. Test a duplicate, a narrower scope and a second run. Check what the client loads after rendering. Track read and write evidence separately. A parsed fixture alone cannot prove activation in an installed client.

## Skill dependencies

Scan and inventory flag missing local Markdown links and images. Staging checks them again against the selected bundle, including references in companion Markdown files. Keep local assets within the bundle. Cairn never fetches web links or runs scripts. It cannot infer dependencies from prose, code or shell commands. Review compatibility metadata and required tools before using a skill. Codex bundles with declared tool dependencies stay inactive pending review.
