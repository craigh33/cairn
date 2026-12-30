# Review notes

A single memory for writing change summaries. Pair a test with the result someone can check. Cairn contributors maintain this example under [Apache-2.0](https://github.com/craigh33/cairn/blob/v0.3.0/LICENSE). It uses the v1 catalogue supported by Cairn 0.3.0 and later.

| Module | What a subscriber gets | Activation |
| --- | --- | --- |
| `review-notes` | [One memory about reporting checks](modules/review-notes/memories/checks.md) | Personal scope, no skills or scripts. The preview below selects no agents. |

## Try it locally

From the root of a Cairn checkout, start a separate repository for the example. The Git preview uses committed content.

```sh
git init -b main ../review-guide
cp -R examples/source/. ../review-guide/
cp LICENSE ../review-guide/
cd ../review-guide
cairn source check . --json
```

Review the files and commit them locally. Preview the committed module.

```sh
revision=$(git rev-parse HEAD)
cairn source add "$PWD" --as handbook --ref "$revision"
cairn source add "$PWD" --as handbook --ref "$revision" --module review-notes
```

Compare the commit and inventory with the files you reviewed. To subscribe, repeat the second add command with `--approve CODE` from that exact preview. To stop, preview `cairn module disable handbook/review-notes` and repeat it with its own approval code.

Use `cairn memory show handbook/review-notes/checks` to read the subscribed note. To share it with Codex, preview the second add command with `--to codex`, approve it separately and connect Codex in **Agents → Manage sharing**.

## Adapt the example

Edit the Markdown file and keep the entry ID. Compare the wording with your last commit first. Cairn can show the saved revision number and the proposed text. Only your Git history or a saved copy has the earlier wording.

```sh
git diff HEAD -- modules
cairn source init . --module review-notes --repair
cairn source init . --module review-notes --repair --approve CODE
cairn source check . --json
```

Inspect the diff before committing. Include the licence and attribution when copying the example. Replace the maintainer, contact, inventory, supported versions and reviewed commit with your own details before sharing. See [sharing a source](https://github.com/craigh33/cairn/blob/main/docs/guides/community.md) for the README template. For a suspect copy, disable the module and report the repository, revision and entry ID privately to the maintainer or hosting service.

With Cairn 0.5 or later, repeat the second `source add` command with the new full commit ID for `--ref`. Keep the source, alias and module unchanged. Omit `--to` and `--skills` so the update keeps existing access. In a clone with both commits, compare `git diff OLD NEW -- modules cairn.modules.json` before approving the update. Replace `OLD` and `NEW` with the commit IDs in the preview.
