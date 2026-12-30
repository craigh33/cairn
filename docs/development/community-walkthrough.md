# Observe a first-time source author

[Developer guide](README.md) · [Community sources](../guides/community.md)

Invite someone who has never used Cairn. Ask permission to keep anonymous observations. Read only the prompts aloud, one at a time. Let the author use the public docs and record each hint you give. An automated rehearsal cannot establish how a first-time author found the example.

## Before the session

- Prepare separate disposable author and subscriber accounts or VMs with Git and Cairn on PATH. Give the author a test Git identity. Keep the subscriber home empty until step 3. Use synthetic notes, no connected agents and no imported scripts.
- Agree on a destination the author controls. For a hosted trial, get permission for the repository, its visibility and any public topic. A private or self-hosted Git URL works too. Never list another person's repository. For a local rehearsal, use a new Git repository in a folder the subscriber can read and record hosted publication as unverified.
- Start at the [Cairn repository](https://github.com/craigh33/cairn). Keep the [starter](../../examples/source/README.md) and [README template](../guides/community.md#readme-template) as fallback links. If discovery stalls, record the route and time before supplying a link. Continue the remaining tasks.

## Participant prompts

1. “Find an example you could use to share a tip about reporting test results. Who maintains it? What would you get, who could see it and what may you reuse?”
2. “Make a version of your own using a fictional example. Publish it at the agreed destination. Give a reader everything they need to inspect that version and decide whether to use it.”
3. “Switch to the fresh reader account. Use only the instructions you shared. Show me what would change, then subscribe privately and find the exact words you published.”
4. “As the author, change the wording and publish an update. As the reader, sync and show me which version you have. Compare the two versions and accept the change.”
5. “Suppose this advice turns out to be unsafe. Show me how to stop using it, where to report it and how you would withdraw it. What copies could remain?”

## Observer checks

| Step | What to look for |
| --- | --- |
| Find | Time to the first usable link and whether the author found it via docs, a topic or a direct URL. Can they distinguish a validation result from an endorsement? |
| Adapt | The README credits the original, states reuse terms, identifies changes and links the exact reviewed note. The committed manifest matches the text. Verify the reader can fetch that full commit from the agreed destination. |
| Subscribe | Preview alone leaves the module absent from `cairn module list --json`. After approval, check the pin and compare `cairn memory show handbook/review-notes/checks` with the published note, substituting the actual alias and IDs. No recipients or skills were added. |
| Update | Check both commits at the destination. Ordinary sync retains the first wording. A new preview shows both IDs. Approval under the same alias advances the pin and the displayed note together. |
| Withdraw | Confirm `disabled` in the module list. Ask for the private reporting route without sending a report. Check whether the author accounts for existing clones, pins and history. |

## Record the result

Copy this outline into the issue with consent. Leave out names, local paths, private URLs, approval codes and credentials.

```text
Cairn version, OS, first-time author confirmed, consent
Discovery route, time to first usable link, first hint
Destination (public, private, self-hosted or local), evidence for both revisions
For each step (find, adapt, subscribe, update, withdraw)
  Unaided / assisted / failed / unverified, elapsed time
  Expected and observed result, first obstacle, help and retry outcome
Suggested README change and result after retry
```

Ask what would have made the source easier to find. Separate a missing link from trouble judging the contents, publishing or subscribing. Use those observations before proposing a directory or ranking system. No client telemetry is needed. Remove the disposable profiles and agree with the author which trial links and repositories to withdraw.
