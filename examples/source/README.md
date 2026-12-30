# Review notes

A single memory for writing change summaries. Pair a test with the result someone can check. Cairn contributors maintain this example under [Apache-2.0](https://github.com/craigh33/cairn/blob/9fc4f1b305869047393fddccb73241f871e02fbd/LICENSE). It uses the v1 catalogue supported by Cairn 0.3.0 and later. [Preview the published note](https://github.com/craigh33/cairn/blob/main/docs/guides/community.md#inspect-a-published-example) at the reviewed Cairn 0.7.0 commit without making a copy of the repository yourself.

| Module | What a subscriber gets | Activation |
| --- | --- | --- |
| `review-notes` | [One memory about reporting checks](modules/review-notes/memories/checks.md) | Personal scope, no skills or scripts. The preview below selects no agents. |

## Try it locally

From the root of a Cairn checkout, choose an unused directory next to it and start a separate repository. Use an unused source alias in place of `handbook` if needed.

```sh
mkdir ../review-guide &&
git init -b main ../review-guide &&
cp -R examples/source/. ../review-guide/ &&
cp LICENSE ../review-guide/ &&
cd ../review-guide &&
cairn source check . --json
```

Check that you are in `review-guide` and see one memory and zero skills. Review the files before committing. The Git preview uses committed content.

```sh
git add README.md LICENSE cairn.modules.json modules
git commit -m "docs: share a review note"
revision=$(git rev-parse HEAD)
cairn source add "$PWD" --as handbook --ref "$revision"
cairn source add "$PWD" --as handbook --ref "$revision" --module review-notes
```

Compare the commit and inventory with the files you reviewed. To subscribe, repeat the second add command with `--approve CODE` from that exact preview.

Use `cairn memory show handbook/review-notes/checks` to read the subscribed note. To share it with Codex, preview the second add command with `--to codex`, approve it separately and connect Codex in **Agents → Manage sharing**. To stop using the module, preview `cairn module disable handbook/review-notes` and repeat it with its own approval code.

## Adapt the example

Edit [checks.md](modules/review-notes/memories/checks.md) and keep the entry ID. Compare the wording with your last commit first. Cairn can show the saved revision number and the proposed text. Only your Git history or a saved copy has the earlier wording.

```sh
git diff HEAD -- modules
cairn source init . --module review-notes --repair
```

Check the proposed wording and revision. Replace `CODE` with the approval code from that repair preview.

```sh
cairn source init . --module review-notes --repair --approve CODE
cairn source check . --json
git diff HEAD -- modules
```

Review and commit both `checks.md` and `modules/review-notes/cairn.json`. Keep the licence and attribution. Use the [README template](https://github.com/craigh33/cairn/blob/main/docs/guides/community.md#readme-template) to replace these instructions with your own maintainer, contact, inventory, supported versions and reviewed commit. Share only through a repository you control. For a suspect copy, disable the module and report the repository, revision and entry ID privately to the maintainer or hosting service.

With Cairn 0.5 or later, repeat the second `source add` command with the new full commit ID for `--ref`. Keep the source, alias and module unchanged. Omit `--to` and `--skills` so the update keeps existing access. In a clone with both commits, compare `git diff OLD NEW -- modules cairn.modules.json` before approving the update. Replace `OLD` and `NEW` with the commit IDs in the preview.
