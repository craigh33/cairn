# Find and share a Cairn source

[Documentation](../README.md) · [Task index](../usage.md)

A source is a Git repository or folder containing a catalogue. Ask the author for a direct URL and the commit they reviewed. Public authors can add the optional `cairn-source` repository topic. Private and self-hosted repositories work through their usual URLs. No registration is required.

## Inspect a published example

The [Cairn 0.3.0 example](https://github.com/craigh33/cairn/tree/8dfcdc308c97b81da44c268e4134b8ef810489f0/internal/repository/modules/testdata/catalogue) contains three modules. Preview the full catalogue, then select only the onboarding note about using a local database.

```sh
revision=8dfcdc308c97b81da44c268e4134b8ef810489f0
folder=internal/repository/modules/testdata/catalogue
cairn source add craigh33/cairn --as sample --path "$folder" --ref "$revision"
cairn source add craigh33/cairn --as sample --path "$folder" --ref "$revision" --module onboarding
```

These previews fetch from Git. Read the [selected text](https://github.com/craigh33/cairn/blob/8dfcdc308c97b81da44c268e4134b8ef810489f0/internal/repository/modules/testdata/catalogue/modules/onboarding/memories/decision.md) before subscribing. The selection leaves out the other modules and skills. The command specifies no agents. Check the resolved revision, recipients and scope, then repeat the selection with `--approve CODE` from that preview.

A pinned module stays on that commit during sync. With Cairn 0.5, preview a later commit using the same source, alias, path and module selection with the new full `--ref`. Cairn lists the two commits. Compare their content in the Git host or in a clone containing both revisions. For the starter, run `git diff OLD NEW -- modules cairn.modules.json` with the full commit IDs from the preview. For a nested catalogue, include its subdirectory in both paths. Review the files before approving the new pin.

To stop receiving a module, preview `cairn module disable sample/onboarding` and repeat with its approval code.

## Publish your own

Copy the [one-note starter](../../examples/source/README.md) to a separate repository. Keep private dotfiles elsewhere. Check redistribution rights for every contribution, keep the original attribution and licence, and identify your changes. Review the complete Git history before giving anyone access.

Use `cairn source check . --json` on the files you intend to publish. A passing check only describes the files checked. Inspect wording, selectors, scripts and references yourself. Commit the reviewed version, copy its full ID from `git rev-parse HEAD` and try the instructions from a fresh home before sharing. A link or badge carries no approval.

Generate setup commands with `cairn source check . --repo OWNER/REPO --ref "$(git rev-parse HEAD)"` from a clean checkout. New subscriptions start private. A catalogue with a skills-only module gets separate examples for subscribing and updating a pin.

For an update, list exactly the modules already subscribed under that alias. Include a skills-only module even if you stopped sharing its skills. Updating the pin keeps them disabled. Review changes to agents or skills separately.

### README template

Replace the example fields and commands before publishing. Point the reviewed revision at a commit that already contains the content. A later documentation commit can name it without changing that content.

```md
## Review notes

Maintained by OWNER. Report unsafe content privately through CONTACT.
Use this module to pair tests with observable results in change summaries.
Released under LICENCE. Credit ORIGINAL AUTHOR for the initial wording.
Compatible with CAIRN VERSION. Last reviewed at RELEASE and FULL_COMMIT.
The review-notes module contains one personal memory, no skills and no scripts.

    cairn source add OWNER/REPO --as handbook --ref FULL_COMMIT
    cairn source add OWNER/REPO --as handbook --ref FULL_COMMIT --module review-notes

Inspect the note and the recipients. Repeat the second command with
--approve CODE only after review. Disable with cairn module disable
handbook/review-notes and confirm its preview.
```

## Report or withdraw a source

Disable a suspect module first. Send the maintainer the module ID, commit and a short description through their private reporting channel or the hosting service's abuse report. Omit personal notes, secrets and local paths.

To stop distribution, remove discovery links and the topic, mark the source withdrawn and revoke repository access where appropriate. Tell subscribers which revisions are affected so they can disable them. Existing clones, pinned copies and Git history can remain accessible.

For a trial, ask a new author to find the example, explain its contents, change the note and share an update with a fresh subscriber. Record where they needed help, including whether the problem was finding the link or understanding the review. Collect feedback with permission. No client telemetry is needed.
