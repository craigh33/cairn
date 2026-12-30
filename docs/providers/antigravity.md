# Google Antigravity

[Sharing a memory](../guides/configuration.md#share-a-memory) creates a reviewed copy as authored guidance. The original stays inactive. Cairn leaves generated memory stores untouched.

Reviewed Google’s live documentation on 12 December 2026. The sources describe the App, CLI (`agy`), IDE and extensions. They do not pin a common build. Live discovery remains unverified. Cairn has a fixture-tested App and CLI inventory. The table describes proposed behaviour for local profiles.

| Content | Read into Cairn | Write from Cairn |
| --- | --- | --- |
| Standalone instructions | Collect applicable `AGENTS.md` and `GEMINI.md` files with their original directory and scope. | Preview the selected scope and every known reader of a shared file. Preserve existing user text. |
| Modular rules | Parse Markdown and activation metadata. Report invalid rules separately. | Render only equivalent triggers. Skip unsupported activation with a reason. |
| Skills | Import a selected bundle with its supporting files and metadata. | Preview one destination, flag shadowing and keep relative references intact. |
| Learned knowledge | Read approved rules and skills created by `/learn` through the same paths. A separately supplied note stays inactive. | No verified interface for a private memory store. Never restore a note as an active rule implicitly. |
| Workflows and managed content | Report naming collisions with legacy workflows. Exclude plugin content, generated scripts, session history and proposal artefacts from automatic import. | No workflow migration, execution, plugin or cloud writes. |

## Automatic memory sync

Choose `antigravity` under [**g** on Overview](README.md#automatic-memory-sync). Cairn adds `cairn agent portable antigravity` to the `cairn` group's `SessionStart` handlers in `~/.gemini/config/hooks.json`. [Google's global file](https://antigravity.google/docs/hooks/) is shared by the App, CLI and IDE. Review the command for every client that can load it. Inspect active hooks with `/hooks` in the CLI or **Customizations → Hooks** in the IDE.

Cairn requires matching root and current conversation IDs. It skips subagents and events missing those IDs. The user hook returns notes across projects in an `injectSteps` user message. Tests cover the file and response format. Signed-in delivery remains unverified.

## Project memory and hooks

[Switch agent](../guides/projects.md#use-antigravity) installs the project skill at `.agents/skills/cairn/SKILL.md`. Codex can read the same file. Ordinary project decisions and the handoff remain in Cairn. Keep a trusted `cairn` on PATH. Review any competing personal skill through `/skills`. CLI-only global skills can shadow the workspace. Custom hooks, competing local skill paths and excluded or conflicting destinations require review.

[Google’s hooks reference](https://antigravity.google/docs/hooks/) documents a shared workspace file, `.agents/hooks.json`. Cairn uses a named group with direct command handlers. The CLI, App and other clients reading this file share the Antigravity grant when they supply the required fields. Only opt in for a trusted workspace. A copied file alone cannot grant access.

| Event | Cairn behaviour |
| --- | --- |
| `SessionStart` | Refresh eligible project notes. Return one `injectSteps` user message with approved preferences, search and handoff hints as applicable. This project hook omits note and handoff text. |
| `PreInvocation` | With capture enabled, check `lastUserInput` locally only when `invocationNum` is zero. Skip later invocations and duplicate wording. Return an empty object so capture adds no conversation steps. Review suggestions in Cairn with **v**. |

Both events require matching nonempty `conversationId` and `rootConversationId`, one workspace path and a client working directory equal to the approved repository root. Google documents the root ID from CLI 1.5.22 and App 2.38.0. The hook process can start elsewhere. Cairn ignores missing identity, multiple workspaces, subagents and events over 64 KiB. It never opens transcript or artifact paths from the payload. The client may retain an injected message in conversation history. Withdrawals apply to new sessions.

For compatible project skills, Cairn can render plain Claude Code or Codex bundles to the default shared root. It skips manual-only, disabled, target-restricted and tool-dependent bundles. When the exact same portable skill targets Codex and Antigravity, Cairn writes identical files once and records both approvals. Existing shared files may already be visible in other clients. Check those clients separately. Antigravity-specific bundles retain their original destination restrictions.

On 15 December 2026, synthetic hook events tested context delivery, rejection of unrelated workspaces and subagents, opt-in capture, repeated invocations and revocation. Linux CLI 1.5.30 required authentication before listing hooks or skills in a disposable checkout. Signed-in hook execution, invocation numbering over multiple turns, model adherence and the App remain unverified. To check, follow the [setup steps](../guides/projects.md#use-antigravity), approve a synthetic preference for Antigravity only, open a fresh session and compare with another client. Withdraw it and repeat in a new session.

## Discovery and precedence

Google’s [customisation discovery guide](https://antigravity.google/docs/customization-discovery/) describes the App workspace as each folder added to a project. The CLI starts with its launch directory and any explicitly added folders. Walk each folder upwards through the repository root. Outside a repository, check only the workspace folder. A workspace opened at the root does not pick up instructions below it.

| Scope | Rule locations | Skill roots |
| --- | --- | --- |
| Each applicable directory | `AGENTS.md`, `GEMINI.md`, their equivalents inside `.agents/`, and `.agents/rules/*.md` | `.agents/skills/` |
| Personal | `~/.gemini/AGENTS.md`, `~/.gemini/GEMINI.md`, their equivalents inside `~/.gemini/config/`, and `~/.gemini/config/rules/*.md` | `~/.gemini/config/skills/` |
| CLI additions | Enabled plugin rules can also apply. | `~/.gemini/antigravity-cli/skills/` and `~/.gemini/skills/` |
| IDE legacy | Verify workspace traversal in the installed IDE and extension independently. | `~/.gemini/antigravity/skills/` |

The normal scan is one level deep. The discovery guide also recognises `.agent/`, `_agents/` and `_agent/`. Prefer `.agents/` for new files. Cairn flags `.agents/skills/` because Codex, Cursor, Kiro and Antigravity may discover a bundle there. Resolve duplicate paths before planning a write.

* **Rules accumulate.** Keep each origin. A nearby file does not replace a parent rule.
* **Skills compete by name.** A repository’s configured personal customisation directory wins over the workspace, followed by personal configuration and built-ins. The two extra CLI roots take priority over those sources and bypass manifest exclusions. Verify ties between the two CLI roots on the target build.
* **Manifests add locations.** In `.agents/` or `~/.gemini/config/`, `rules.json` and `skills.json` can declare `entries`, `inherits`, `include_only` and `exclude`. Match names or relative paths literally. Project paths start at the directory containing `.agents/`, with a repository-root fallback. Personal entries start at `~/.gemini/config/`. Personal inheritance takes absolute paths. Manifest paths do not expand `~`. Report cycles and out-of-scope paths without importing their content.

## Translating rules and skills

The [rules reference](https://antigravity.google/docs/rules/) treats standalone instructions as always active. A modular rule needs YAML front matter. A missing or unknown trigger can cause Antigravity to ignore the file.

| Trigger | Meaning and checks |
| --- | --- |
| `always_on` | Active within its original scope. |
| `glob` | Requires a comma-separated `globs` string or the `glob` alias. Preserve the base directory and match semantics. |
| `model_decision` | Requires a description for selection. Keep the full body available on demand. |
| `manual` | Requires an explicit rule mention. The CLI lacks rule mentions, so flag an incompatible CLI target. |

An `@[label](path)` include expands content. An `@filename` reference identifies a path. Retain this distinction and flag unresolved references after relocation. The documented 24,000-byte rule limit applies after expansion. Warn about likely truncation without following references outside the approved tree.

The [skills reference](https://antigravity.google/docs/skills/) requires a description in `<folder>/SKILL.md` and allows an omitted name to default to the folder name. Validate the inferred name against the [Agent Skills specification](https://agentskills.io/specification) before exporting it explicitly. Retain assets, references and scripts without executing them.

Google’s [learn command](https://antigravity.google/docs/commands/learn/) proposes a rule or skill and writes the approved change into an existing discovery location. Import the resulting file once. The proposal is not an additional memory record.

### Workflow collisions

The [migration guide](https://antigravity.google/docs/migration/workflows-to-skills/) says a skill wins over a same-name legacy workflow. Cairn checks for collisions from the selected workspace up to its nearest repository root. For example, a scan of `services/api` warns if its `review` skill would hide `.agents/workflows/review.md` at the root. Cairn skips staging that skill into a matching checkout. Choose a distinct name or leave the workflow in place.

If you pass `--output ./checkout/services/api` directly, both `diff` and `apply` check for matching workflow paths up to the nearest Git root, including a worktree. This check uses file metadata only. Manifest reads and all writes stay inside the staging folder. A nested repository starts a separate search.

Staging a skill at the repository root cannot detect workflows in child directories. Scan each nested workspace you use before installing a root skill. A scan of `services/api` can warn about its own workflow colliding with that root skill. Outside a repository only the selected folder applies. Check `~/.gemini/config/global_workflows/` and `~/.gemini/config/workflows/` separately in a personal scan.

Google documents `/migrate-workflows` for the App from 2.12.0, excluding the CLI and IDE. [Dynamic Workflows](https://antigravity.google/docs/dynamic-workflows/) are executable orchestration scripts and fall outside this transfer.

## Reproduce discovery

Use the [synthetic examples](testdata/antigravity/) from the Cairn repository root. The filenames keep them out of ordinary agent discovery. The following commands create a disposable local repository and register one nested rule. Use a clean client profile to avoid unrelated personal settings.

```sh
fixtures=docs/providers/testdata/antigravity
sample=$(mktemp -d)
git init -q "$sample"
mkdir -p "$sample/.agents/rules/examples" "$sample/.agents/skills/review-map" "$sample/services/api"
cp "$fixtures/root.md" "$sample/AGENTS.md"
cp "$fixtures/api.md" "$sample/services/api/GEMINI.md"
cp "$fixtures/glob.md" "$sample/.agents/rules/glob.md"
cp "$fixtures/manual.md" "$sample/.agents/rules/examples/manual.md"
cp "$fixtures/invalid.md" "$sample/.agents/rules/invalid.md"
cp "$fixtures/review-map.md" "$sample/.agents/skills/review-map/SKILL.md"
cp "$fixtures/legend.md" "$sample/.agents/skills/review-map/legend.md"
printf '%s\n' "$sample"
```

1. Open the printed directory in the App. Under **Settings → Projects → Customizations**, look for the root marker and the glob rule. The API marker and nested manual rule should be absent. The malformed trigger should have no effect.
2. Copy the manifest with `cp "$fixtures/rules.json" "$sample/.agents/rules.json"`. Reopen the list. Check that the nested rule is now registered and still needs an explicit mention. Open only `services/api` as the workspace and check that both the root and API markers are visible.
3. In the sample checkout, start the Antigravity CLI. Use `/skills reload`, then `/skills` to inspect the path and inferred name of `review-map`. Confirm that the relative legend resolves. Record whether the CLI exposes the manual rule separately from its ability to invoke it.
4. In a disposable profile, add a distinct same-name skill under the CLI-only `~/.gemini/skills/` root. Compare the selected path in the CLI and App. The CLI should prefer its extra root and the App should keep the workspace copy. Repeat in the IDE using its **Customizations** panel and record differences.

Record the product, build, OS, launch path, configured roots and observed winners for each check. These are expected results from documentation. Client verification, real read/write round trips, trigger behaviour after relocation and the availability of a separate learned-memory interchange remain open.

## Cairn reader

Select the App or CLI explicitly. Tests cover ancestor discovery in a Git repository, additive local rule entries with exact filters, invalid triggers, manual CLI rules, folder-name fallback, asset preservation and workflow warnings. The reader supports additive rules and skills, exact filters and local project inheritance. It rejects cycles, absolute and escaping paths, hidden private roots and external or personal inheritance. Fallback stays inside the nearest repository. Repository personal overrides require explicit selection and remain scan-only. Nested skill containers are skipped unless explicitly selected. Custom locations remain discovery-only. It leaves external references untouched. It does not inspect plugin state, run workflows or install output.

## Staging check

Run `cairn diff --to antigravity --client app --project demo --output ./stage ID` with a selected App rule. For CLI records use `--client cli`. Replace `diff` with `apply` in a disposable directory and rescan. Synthetic tests cover all four triggers, manual CLI rejection, 24,000 and 24,001 bytes, references, repeated staging, folder-name inference and workflow collisions. The destination scan blocks same-name legacy skills, manifest exclusions and workflow collisions that could replace a command. Custom paths and unresolved references require manual review. Automatic learned-memory reads and writes remain unverified and disabled.

## Installed CLI check

On 30 December 2026, Antigravity CLI 1.6.1 on macOS 27.3 (Apple Silicon) required sign-in before listing skills or hooks. The temporary Git checkout contained the Birch marker and `review-map` skill from the fixtures above. Both `agy --no-server --print-timeout 4s -p /skills` and the same command with `/hooks` stopped at the login prompt. The isolated profile allowed loopback only. No sign-in or model request followed.

In a separate offline check on that Mac, Cairn scanned the App and CLI fixtures and warned about a nested skill with the same name as a parent workflow. Applying it to a test repository left the workflow intact and wrote no skill. Synthetic hook events tested project access, explicit preference recipients, repeat capture and disconnect. Native skill selection and hook delivery remain unverified.

On 13 December 2026, the official Linux x86-64 CLI archive passed its published SHA-512 check. Version 1.5.30 required authentication for `antigravity -p '/skills' --print-timeout 4s` in a clean Git repository containing a synthetic project skill. The App and IDE were not exercised. The CLI did not return a skill inventory.

## Repository personal folders

If the repository has `personal_customization_dir` in `.gemini/config.json`, pass an explicit user when inspecting it.

```sh
cairn scan --from antigravity --client cli --repo . --project demo --antigravity-user alex
```

For `people/{user}` this checks `people/alex/.agents/`. Customisation manifests there resolve relative to the repository root. Cairn lists personal candidates first, reports same-name workspace skills and keeps cumulative rules. It does not infer a user from your login. Personal overrides are excluded from import and staging. To select ordinary workspace records in the same repository, repeat the user flag with import. Relative local paths only are supported. The separate CLI-only global roots can still override a workspace winner. Check them in a personal scan. This ordering follows the documented discovery rules and awaits a signed-in client comparison.
