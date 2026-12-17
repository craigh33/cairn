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
		"She said: remember for this repo: always run tests.",
		"Remember for this repo: the release is on Monday.",
		"Remember for this repo: never log the API key.",
		"Remember for this repo: always use /Users/name/output",
		"Update my project preference:\nprefer me@example.org",
		"Update my project preference: always include results? ",
		"Update my project preference: never include tests for this PR.",
		"Update my project preference to do that instead.",
		"For this repo: always include tests for the next PR.",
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
	} {
		note := projectRule()
		note.Content = text
		var p service.Preferences
		if ok, err := p.SuggestMemory("garden", note); err == nil || ok || p.Revision != 0 {
			t.Fatal("prompt syntax changed memory discovery")
		}
	}
}
