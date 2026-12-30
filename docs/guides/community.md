# Find and share a Cairn source

[Documentation](../README.md) · [Task index](../usage.md)

A source is a Git repository or folder containing a catalogue. Ask the author for a direct URL and the commit they reviewed. Public authors can add the optional `cairn-source` repository topic. Private and self-hosted repositories work through their usual URLs. No registration is required.

## Inspect a published example

The [Review notes starter](https://github.com/craigh33/cairn/tree/9fc4f1b305869047393fddccb73241f871e02fbd/examples/source) has one personal memory, no skills and no scripts. Cairn contributors maintain it under [Apache-2.0](https://github.com/craigh33/cairn/blob/9fc4f1b305869047393fddccb73241f871e02fbd/LICENSE). Read [the entire note](https://github.com/craigh33/cairn/blob/9fc4f1b305869047393fddccb73241f871e02fbd/examples/source/modules/review-notes/memories/checks.md) before connecting. It asks you to pair each test with the result it verified.

Try the version reviewed at Cairn 0.7.0. Use a fresh alias if you already have a source called `sample`. Both commands fetch from Git. The first lists the catalogue and the second previews a private subscription.

```sh
revision=9fc4f1b305869047393fddccb73241f871e02fbd
folder=examples/source
cairn source add craigh33/cairn --as sample --path "$folder" --ref "$revision"
cairn source add craigh33/cairn --as sample --path "$folder" --ref "$revision" --module review-notes
```

Look for the full commit above, `sample/review-notes/checks`, `personal`, `private` and `skills off`. Stop here to leave your subscriptions unchanged.

Approval keeps the note private and saves the source address, pin and selection in the [portable manifest](../architecture/manifest.md#subscriptions-in-v2). Anyone you share that file with can see those details. Review any manifest upgrade. To subscribe, replace `CODE` with the code from the second preview.

```sh
cairn source add craigh33/cairn --as sample --path "$folder" --ref "$revision" --module review-notes --approve CODE
cairn memory show sample/review-notes/checks
```

A pinned module stays on that commit during sync. With Cairn 0.5 or later, repeat the selection preview with the new full `--ref`. Keep the source, alias, path and module unchanged. Compare the two commits on the Git host or run `git diff OLD NEW -- examples/source` in a Cairn clone with both commits. Substitute the full IDs from the preview. Review the files before approving the new pin.

To stop using the note, preview `cairn module disable sample/review-notes` and repeat with its own approval code. Check for `disabled` in `cairn module list --json`. This keeps the reference. To forget it, save any local corrections you want to keep, then preview `cairn module remove sample/review-notes` and approve that change separately.

## Publish your own

Copy the [one-note starter](../../examples/source/README.md) to a separate repository. Keep private dotfiles elsewhere. Check redistribution rights for every contribution, keep the original attribution and licence, and identify your changes. Review the complete Git history before giving anyone access.

Use `cairn source check . --json` on the files you intend to publish. A passing check only describes the files checked. Inspect wording, selectors, scripts and references yourself. Commit the reviewed version, copy its full ID from `git rev-parse HEAD` and try the instructions from a fresh home before sharing. A link or badge carries no approval.

Generate setup commands with `cairn source check . --repo OWNER/REPO --ref "$(git rev-parse HEAD)"` from a clean checkout. Use your repository name or direct Git URL. For a catalogue at the repository root, omit the starter's `--path examples/source`. New subscriptions start private. A catalogue with a skills-only module gets separate examples for subscribing and updating a pin.

For an update, list exactly the modules already subscribed under that alias. Include a skills-only module even if you stopped sharing its skills. Updating the pin keeps them disabled. Review changes to agents or skills separately.

### README template

Replace the example fields and commands before publishing. Link to the exact note and licence at a commit that already contains the content. A later README commit can name it without changing that content. Use the same alias throughout, including any commands you copy from `source check`.

```md
## Review notes

Maintained by OWNER. Report unsafe content privately through CONTACT.
Use this module to pair tests with observable results in change summaries.
Released under [LICENCE](LICENCE_URL). Credit ORIGINAL AUTHOR for the initial wording.
Describe your changes here.
Compatible with CAIRN VERSION. Last reviewed at RELEASE and FULL_COMMIT.
The review-notes module contains [one personal memory](NOTE_URL), no skills and no scripts.

    cairn source add OWNER/REPO --as handbook --ref FULL_COMMIT
    cairn source add OWNER/REPO --as handbook --ref FULL_COMMIT --module review-notes

Use an unused alias. Expect a private preview with skills off.
Anyone who reads your portable manifest can see the source, pin and selection.
Check the note, commit and recipients before substituting the preview code below.

    cairn source add OWNER/REPO --as handbook --ref FULL_COMMIT --module review-notes --approve CODE
    cairn memory show handbook/review-notes/checks

To stop using the note and keep the reference, preview
`cairn module disable handbook/review-notes`. To forget the reference,
save any corrections first and preview `cairn module remove handbook/review-notes`.
Confirm your choice with the code from that preview.
```

## Report or withdraw a source

Disable a suspect module first. Send the maintainer the module ID, commit and a short description through their private reporting channel or the hosting service's abuse report. Omit personal notes, secrets and local paths.

To stop distribution, remove discovery links and the topic, mark the source withdrawn and revoke repository access where appropriate. Tell subscribers which revisions are affected so they can disable them. Existing clones, pinned copies and Git history can remain accessible.

To evaluate these instructions with a first-time author, use the [observer walkthrough](../development/community-walkthrough.md).
