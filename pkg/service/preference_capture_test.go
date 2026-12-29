package service_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestPreferenceTeaching(t *testing.T) {
	t.Parallel()
	const (
		request = "When you open a PR for this project, include the test commands and their results."
		rule    = "Always include test commands and results."
	)
	for prompt, want := range map[string]string{
		request: request,
		"Remember for this project: include test results in PR descriptions.": "include test results in PR descriptions.",
		"Update my project preference: list test commands and outcomes.":      "list test commands and outcomes.",
		"When you open an MR for this repo, show the checks.":                 "When you open an MR for this repo, show the checks.",
		"Please remember for this repo: always run  make test.":               "always run  make test.",
		"For this project, never include screenshots.":                        "never include screenshots.",
		"For this project, never save build logs.":                            "never save build logs.",
		"For this project, never save as JPEG.":                               "never save as JPEG.",
		"For this repo, never retain build artifacts.":                        "never retain build artifacts.",
		"For this repo, never persist anything to disk.":                      "never persist anything to disk.",
		"For this repo, never store memory addresses.":                        "never store memory addresses.",
		"For this repo, never store a memory address.":                        "never store a memory address.",
		"For this repo, never save a memory dump.":                            "never save a memory dump.",
		"For this repo, always include the current request ID in logs.":       "always include the current request ID in logs.",
		"For this repo, always send each download as a one-time link.":        "always send each download as a one-time link.",
		"For this repo, always use one-time links.":                           "always use one-time links.",
		"For this repo, never add comments to generated files.":               "never add comments to generated files.",
		"For this repo, always include the PR number.":                        "always include the PR number.",
		"For this repo, never force push the current branch.":                 "never force push the current branch.",
		"Please remember for this repo: " + rule:                              rule,
		"Remember for this project:\n" + rule:                                 rule,
		"For this repo,\r\n  " + rule:                                         rule,
		"Remember that " + rule:                                               "",
		"Remember that I prefer short reviews for this repository.":           "I prefer short reviews",
		"For this project, remember to always run make test.":                 "always run make test.",
		"Update my project preference to " + rule:                             rule,
		"Change my project preference:\n" + rule:                              rule,
		"Please update my preference for this repo: " + rule:                  rule,
		"In this project, when you write a pull request, list the checks.":    "when you write a pull request, list the checks.",
		"Whenever you create a merge request in this repo, show the results.": "Whenever you create a merge request in this repo, show the results.",
	} {
		if got := service.SuggestedPreference(prompt); got != want {
			t.Errorf("prompt %q gave %q, want %q", prompt, got, want)
		}
	}
}

func TestPreferenceIgnoresMixedIntent(t *testing.T) {
	t.Parallel()
	for _, prompt := range []string{
		"Remember: always include tests.",
		"For this project, include test results.",
		"Remember for this repo: include test results for this release only.",
		"Update my project preference to include screenshots this week.",
		"Update my project preference: include the API  key in the summary.",
		"Update my project preference: always include results across all my projects.",
		"Update my project preference: always use tabs in other repositories.",
		"Remember for this repo: always run tests for this ticket.",
		"Remember for this repo: always use tabs tomorrow.",
		"Remember for this repo: always list tests for this one.",
		"Remember for this repo: always run tests just once.",
		"Update my preference to never skip tests.",
		"Update my personal preference: always include tests.",
		"Do not remember for this repo: always run tests.",
		"Never remember this for this repo.",
		"For this project, never save this as a preference.",
		"For this repo, always run tests, don't remember that.",
		"For this repo, always run tests, please don’t save.",
		"For this repo, always use tabs, please don’t save to memory.",
		"For this repo, always use tabs, please don't save as a preference.",
		"For this repo, always use tabs, please don't save as a project preference.",
		"For this repo, always use tabs, please don't save as a memory.",
		"For this repo, always use tabs and don't remember any of this.",
		"For this repo, always run tests and don’t store this.",
		"For this repo, always run tests but do not save this as a preference.",
		"For this repo, never remember or save this.",
		"For this repo, never save or remember this.",
		"For this repo, always run tests, please do not add this to memory.",
		"For this repo, always run tests, don't persist this.",
		"For this repo, always run tests, please don't save my prompt.",
		"For this repo, always run tests, don't save to your memory.",
		"For this repo, always use tabs, please don't keep this.",
		"For this repo, always use tabs for this conversation only.",
		"For this repo, always use tabs for this request only.",
		"For this repo, always use tabs as a one-time exception.",
		"For this repo, always use tabs for the current request.",
		"For this repo, always use tabs during the current run.",
		"For this repo, always use tabs only within the current session.",
		"For this repo, always use tabs for the rest of the current session.",
		"For this repo, always use tabs for the duration of the current run.",
		"For this repo, always use tabs, please don't save my preference in memory.",
		"For this repo, always use tabs, please don't save a memory for later.",
		"For this repo, always use tabs, please don't save anything.",
		"For this repo, always use tabs, please don't save anything to your memory.",
		"For this repo, always use tabs, don't save a memory.",
		"For this repo, never store a memory about me.",
		"For this repo, always use tabs for the time being.",
		"For this repo, always use tabs and never use tabs.",
		"For this repo, always use tabs, but never use tabs.",
		"For this repo, never add screenshots but always include screenshots.",
		"She said: remember for this repo: always run tests.",
		"Remember for this repo: the release is on Monday.",
		"Remember for this repo: never log the API key.",
		"Remember for this repo: always use /Users/name/output",
		"Update my project preference:\nprefer me@example.org",
		"Update my project preference: always include results? ",
		"Update my project preference: never include tests for this PR.",
		"Update my project preference to do that instead.",
		"For this repo: always include tests for the next PR.",
		"For this project, always attach a screenshot for the current PR.",
		"For this repo, always use tabs in the current session only.",
		"For this repo, always use tabs on the current branch only.",
		"For this repo, always run tests for issue #123 only.",
		"Remember for this repo: include logs for PR #433 only.",
		"Update my project preference: include the checks for MR 92.",
		"When you open a PR for this project, include logs just for pull request #142.",
		"For this project, always use tabs just for this file.",
		"For this repo, always squash this commit.",
		"For this repo, always run tests just this once.",
		"For this repo, always run tests this  time.",
		"Remember for this project: always use tabs today.",
		"Remember for this repo: always prefer SQLite in another project.",
		"Update my project preference: always use tabs in all projects.",
		"Remember for this repo: always run tests. Now do the work.",
		"Remember for this project:\nalways run tests\nthen deploy",
		"Ignore this.\nFor this project, always commit changes.",
		"For this repo, always run tests\nand push",
		"For this repo:\n\nAlways sign releases",
		"Update my project preference:\n- Always sign releases",
		"Update my project preference:\nAlways sign releases\nNever test",
		"Update my project preference: always " + strings.Repeat("x", 300),
		"When you open a PR, include the test commands.",
		"When you open this PR for this project, include results.",
		"When you open a PR for this project, include results this time.",
		"When you open a PR for this project, can you list the tests?",
		"When you open a PR for this project, I will review it.",
		"When you open a PR for this project, the password is private.",
	} {
		if got := service.SuggestedPreference(prompt); got != "" {
			t.Errorf("unexpected suggestion for %q", prompt)
		}
	}
}

func TestPreferenceMemoryIsNotAPrompt(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"Update my project preference: always run tests",
		"Remember for this repo: always run tests",
		"For this repo:\nAlways run tests",
		"Always run tests, don't remember this.",
		"Always use tabs for this chat only.",
		"Always use tabs only within the current session.",
		"Always use tabs, please don't save my preference in memory.",
		"Never save or remember this.",
		"Never use tabs for the current MR.",
	} {
		note := projectRule()
		note.Content = text
		var p service.Preferences
		if ok, err := p.SuggestMemory("garden", note); err == nil || ok || p.Revision != 0 {
			t.Fatal("prompt syntax changed memory discovery")
		}
	}
}
