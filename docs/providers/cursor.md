# Cursor

[Sharing a memory](../guides/configuration.md#share-a-memory) creates a reviewed copy as authored guidance. The original stays inactive. Cairn leaves generated memory stores untouched.

**Documentation review, 12 December 2026.** Cairn has a fixture-tested project reader.
The table describes the proposed behaviour. See the CLI check below. A
documented feature in the editor does not establish how the CLI loads it.

## Automatic memory sync

Choose `cursor` under [**g** on Overview](README.md#automatic-memory-sync). Review `cairn agent portable cursor` before enabling it. Cairn adds a `sessionStart` command to `~/.cursor/hooks.json` using version 1 of the [Agents Window format](https://cursor.com/docs/agent/hooks). Cloud agents cannot read that local file. The Terminal UI uses a different format.

Cairn returns notes across projects in `additional_context` regardless of the open folders. Startup runs asynchronously, so the first request may miss the notes. Tests cover the file and response format. Delivery in an installed client remains unverified.

## Evidence and scope

- [Cursor 0.49](https://cursor.com/changelog/0-49) describes always-attached
  rules and path-based attachment when reading or writing a file.
  [Cursor's guide](https://cursor.com/blog/agent-best-practices) locates
  project rules in `.cursor/rules/`. An [official plugin example](https://github.com/cursor/plugins/blob/c6a1d764ee9eb0308ee099e17c04e566c76128b9/cursor-team-kit/rules/no-inline-imports.mdc)
  shows MDC frontmatter. It doesn't establish project discovery order.
- [Cursor 1.0](https://cursor.com/changelog/1-0) describes personal memories
  scoped to a project and managed in Settings. [Cursor 1.2](https://cursor.com/changelog/1-2)
  describes approval of background-generated memories. Neither documents a
  stable local interchange format.
- [Cursor 2.4](https://cursor.com/changelog/2-4) introduced `SKILL.md` discovery
  and slash invocation in the editor and CLI. The [Cursor cookbook](https://github.com/cursor/cookbook/blob/ff3ec06e1412014e6e971b1cae352e9e35c13250/.cursor/skills/dag-task-runner/SKILL.md)
  illustrates a project skill with `disable-model-invocation: true`.

At review time the [rules](https://cursor.com/docs/context/rules),
[memory](https://cursor.com/docs/context/memories) and
[skills](https://cursor.com/docs/context/skills) pages redirected to Grok Build.
Treat behaviour described there as a hypothesis for a Cursor build. Record the
product and surface separately when testing.

## Discovery and transfer

Relative paths refer to an explicitly selected checkout. Personal paths begin
with `~/`. Keep each discovered file's original directory and applicability.

| Source | Proposed read | Proposed write |
| --- | --- | --- |
| Project `.cursor/rules/*.mdc` | Read the body and preserve `description`, `globs`, `alwaysApply`, references and unknown fields. Retain nested scope. | Render only verified modes at their original scope. Skip ambiguous or unsupported conditions with a reason. |
| Root `AGENTS.md` and legacy `.cursorrules` | Report as separate candidates. Check which version actually reads each file. | Skip unless the destination and every affected reader support the intended scope. Never drop conditions to fit plain Markdown. |
| User Rules in Settings | Accept a deliberately supplied instruction with explicit scope. | No settings edits. |
| Learned memories | Accept a reviewed excerpt as an inactive note bound to the selected project. Exclude chat history, profiles and private databases. | No native memory writes. Turning a fact into guidance requires a separate user decision. |
| `.cursor/skills/<name>/SKILL.md` | Read the whole skill directory with the shared Agent Skills parser. Preserve invocation controls and relative references. | Install only when discovery and activation are verified for the chosen client. Skip if a manual skill could run automatically. |
| Candidate `~/.cursor/skills/`, `.agents/skills/` and `~/.agents/skills/` | Probe each root independently during compatibility testing. Record other agents that can read the same bundle. | Avoid duplicate installation and unrequested exposure through a shared root. Leave unverified destinations untouched. |

**Precedence remains unverified.** Check overlapping user, root and nested
rules, including multiple matching globs. Distinguish a rule being attached
from an agent following its instructions. Keep distinct sources even if their
names match. For skills, collapse multiple paths to the same physical bundle
while retaining all readers. Flag two different bundles with the same name as
a conflict. Never choose a winner from traversal order or timestamps.

## Reproduce the compatibility checks

Use a disposable profile and an empty repository. Record the Cursor build,
editor or CLI, OS, working directory, enabled settings and observed attachments
for each case. Repeat for each surface. The [synthetic samples](testdata/cursor/)
use neutral source directories to avoid accidental discovery in this repository.

1. Copy [the scoped rule](testdata/cursor/rules/go-files.mdc) into
   `.cursor/rules/`. In separate fresh sessions, open `src/lib/example.go` and
   `docs/example.md`. Check attached context for the rule on the Go file only.
   Move the rule under `src/.cursor/rules/` and record whether discovery or
   glob resolution changes. Repeat with a conflicting root rule to test scope.
2. Install [the manual candidate](testdata/cursor/rules/manual.mdc) alone.
   Compare a fresh session before and after explicit rule selection. Use the
   native rule editor to create an always-on rule and a relevance-selected
   rule. Save their frontmatter and compare attachment against both samples.
   Treat missing or malformed selectors as unresolved until verified.
3. Copy [the skill directory](testdata/cursor/skills/review-summary/) into
   one candidate root at a time. Check slash discovery, explicit invocation
   and reference resolution. Check a matching prompt without invoking it.
   Confirm the manual restriction in the client's configuration or metadata.
   An agent declining a prompt alone cannot prove the restriction. Test two
   roots with the same skill name and different descriptions. Record which
   entries appear, any shadowing and whether a second tool sees them.
4. Use [the sample excerpt](testdata/cursor/reviewed-note.md) as explicit
   input. Expect one project note, no automatic rule
   and no discovery of private state. Test a second project for leakage.
5. Run the standalone `pkg/provider/cursor` reader without a CLI or database.
   Compare the preview with the original scope, metadata and companion files.
   Cairn cannot apply a Cursor preview. To check a repeat diff, copy the
   matching fixture files into an empty destination yourself. Expect an empty
   diff, then edit one file and check for a conflict. Leave scripts untouched.

Keep native representations in `internal/models/cursor`, conversions in
`internal/mappers/cursor` and common skill parsing in `internal/agentskills`.
Expose canonical `pkg/models` values and report reader and writer capabilities
separately for each tested version.

## Cairn reader

Project scans inspect local MDC rules, legacy and shared guidance and project Cursor skills. The reader labels agent-selected, manual and path-based candidates and keeps the original bytes. Unverified or malformed metadata stays restricted. Personal and shared skill roots, native installation and activation in the editor or CLI remain unverified. Supply only a reviewed Markdown excerpt with an explicit project for memory notes.

Use unquoted `true` or `false` for `alwaysApply` and for a skill’s optional `disable-model-invocation`. Values such as `yes` or `on` leave a rule unresolved and block a skill scan. Quote a rule description if YAML would otherwise treat it as a number or boolean. Check the intended activation in the original file before changing these fields and scanning again.

When reopening an imported Cursor skill, Cairn checks the invocation flag against the reviewed policy. A mismatch stops inventory and excludes that skill from a catalogue. Restore the reviewed `SKILL.md` to undo an accidental edit. For an intentional change, review the project source and import it into a fresh checkout before replacing the old one.

## Preview check

Use `cairn diff --to cursor --project demo --output ./stage ID` with a selected MDC rule or project skill. The preview preserves the original file and unknown metadata when the mode still matches. Ambiguous rules are blocked. Apply stays unavailable until attachment is verified on a recorded Cursor version and surface.

## Installed CLI check

On 13 December 2026, Cursor Agent CLI `2026.12.10-bbb5732` on Linux x86-64 required authentication for `agent --print '/skills'` in a clean Git repository with a synthetic MDC rule and distinct skills in the project and shared roots. No editor check was performed. The skill preview preserves the original project path, files and manual-only flag. Changing that flag in the checkout requires review. Client discovery, precedence and manual invocation remain unverified.

## Compare skill locations

To inventory candidate bundles separately from normal project discovery, use a disposable home and project. These scans inspect only skills. They do not open settings, install bundles or run scripts.

```sh
cairn scan --from cursor --cursor-skill-candidates --repo ./example --project demo
HOME="$PWD/test-home" cairn scan --from cursor --cursor-skill-candidates
```

Each command compares `.cursor/skills/` with `.agents/skills/` under the selected root. Different copies of one name remain distinct. Review their paths and invocation controls without assuming the order indicates precedence. A direct same-name relative link between these directories is reported once with the real bundle. Links are never traversed. A missing target, cycle or link outside the two roots needs review.

The flag works only with `scan`. To import a supported project bundle, repeat the normal project scan without the flag and select its ID. Shared and personal candidates cannot be imported through the Cursor adapter. Both editor and CLI activation still need a signed-in check.
