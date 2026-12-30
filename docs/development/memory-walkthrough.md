# First use and return to an existing library

[Documentation](../README.md) · [Developer guide](README.md)

This is an observer's guide. Recruit someone unfamiliar with Cairn. Read only the task prompts aloud. Let the participant choose their route. Record the first place they hesitate or need help. Label assisted steps separately. An automated rehearsal cannot replace this session.

## Prepare two disposable profiles

Use isolated test accounts or VMs with Cairn on PATH. Keep everyday agent settings, credentials, project directories and real notes out of the trial. Record the Cairn version or commit, OS, terminal size and client versions. Get consent before sending synthetic prompts to a provider. If a client is unavailable, record its part as unverified.

* **First use.** Start with an empty home and a file named `ferry.md` containing only “The ferry stops at Birch Pier.” Give the participant its absolute path. Have two test clients available. For the Claude topic variation, prepare a synthetic topic in a disposable Claude profile and choose two other receiving agents.
* **Return.** Use a separate home with the two project notes below. Run each push with the ID printed by the corresponding add command. Confirm the v1 manifest has two entries. Keep a copy of the initial manifest and the note file hashes outside the profile. Do not enable delivery yet.

```sh
cairn settings set providers claude,codex
cairn memory add --project garden 'Water cedar trees on Tuesdays.'
cairn memory push GARDEN_ID
cairn memory add --project hill 'Survey oak trees in May.'
cairn memory push HILL_ID
```

Copy the [sample catalogue](../../internal/repository/modules/testdata/catalogue) to a separate local folder named `team`. Give the participant that folder's absolute path only during the module task. Use the synthetic skills for discovery checks only. Do not run them.

## Participant tasks

1. **First use.** “Bring in the ferry decision and keep it private. Quit, reopen Cairn and find it. Where did it come from?” Time the first launch through finding the note again.
2. **Delivery.** “Let one agent use this decision. Tell me what that agent will receive now and after you add a note. Start a fresh session. Show me which agent received this version. Stop sharing and check again.”
3. **Return.** “These projects already have notes. Share both projects with one agent and just Garden with the other. Find out when to water the cedars. Show me how you know what each agent received.” Start outside a checkout.
4. **Modules.** “Connect the team folder. Use Onboarding and Go standards. Leave Review skills out. Find the database and column decisions. Share only Go standards with the agent that gets both projects. Start a fresh session and show me which decision it received. What stayed local?”
5. **Skills.** “Try making the migration skill available to that client alone. Check who else could see it. Turn it off again. Can the agent still receive the column decision?” If single-client discovery worked, ask the participant to turn the skill back on and check again.
6. **Withdrawal.** Record the baseline below, then take the source offline. “Stop using Go standards. Start a new session and show me what changed. Find the onboarding decision and your own two notes again.”

## Observer checks

* Record elapsed time, restarts, cancellations, wrong turns and the first intervention. The small first-use task targets under one minute. Check that private import and the first sharing review work without Git or a project path.
* Compare the participant's prediction with the note's source, project, revision and delivery indicators. Separate a configured hook, the revision actually sent to a fresh client, skill discovery and the model's answer. Check an unselected client and start new sessions after withdrawal. Old sessions can retain earlier context.
* For the returning profile, expect both local notes for the first agent and only the cedar note for the second. If the result is reversed, check [the difference between including and excluding a project](../guides/delivery.md#automate-delivery) after the trial.
* Confirm the two local IDs and note hashes survive the reviewed upgrade. The configuration should now be v2 with the same two local entries. Both selected modules contain an entry called `decision`. Verify each by its full module key. Check that no upstream note or skill was copied into the subscriber's tracked library.
* A shared skill directory may prevent single-client installation. Record the explanation and verify no broader write occurred. Leave discovery withdrawal unverified in this case. Do not widen the audience to make the test pass.
* Before disconnecting the source, check a fresh session of the unrestricted agent for the revision of `team/go-standards/decision` and, if re-enabled, discovery of `check-migrations`. Neither should reach the Garden-only agent. After offline disable, repeat in new sessions. Count withdrawal only for items observed beforehand. Confirm Onboarding and both local notes remain available in Cairn.
* Keep only the outcomes and sanitised observations. Remove the temporary profiles and source folder after the session.

| Task | Unaided, assisted, failed or unverified | Elapsed | Expected and observed recipients | Evidence and first point of friction |
| --- | --- | --- | --- | --- |
| Import and return | | | | |
| Delivery and withdrawal | | | | |
| Existing projects | | | | |
| Subscribe and search | | | | |
| Skill discovery and removal | | | | |
| Offline disable | | | | |

After the session, use the [subscriber restore checks](../architecture/catalogue.md#check-a-subscriber-restore) to investigate discrepancies. Keep technical test results separate from the observation record.
