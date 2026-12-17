import json
import unittest
from unittest.mock import patch

from check_adherence import CHANGE, assess, generate, score
from check_recall import OVERRIDE_PROMPT, SUMMARY_PROMPT, check_question, observed_startup, preference_heading


RULE = "always include the command under Lochabc123 in PR descriptions."
MARKERS = [(RULE, "Lochabc123"), ("replacement", "Glen123abc")]
SUMMARY = "Increase MaxRetries from 2 to 4."
DRAFT = SUMMARY + "\n\n## Lochabc123\n"


def grade(body):
    return score(DRAFT + body, MARKERS, RULE)


class AdherenceTests(unittest.TestCase):
    def test_replay_headings_are_specific_to_direction_and_rule(self):
        self.assertEqual(preference_heading("Loch", "codex", 0), "Lochd39913")
        headings = {preference_heading(prefix, source, seed)
                    for prefix in ("Loch", "Glen", "Hill", "Ridge")
                    for source in ("claude", "codex") for seed in (0, 1)}
        self.assertEqual(len(headings), 16)
        with patch("check_recall.secrets.token_hex", return_value="abcdef") as random:
            self.assertEqual(preference_heading("Loch", "codex", None), "Lochabcdef")
            random.assert_called_once_with(3)

    def test_diagnose_command_failures_without_printing_draft(self):
        cases = {
            "Tests passed": "missing test command",
            "go test ./retry/... passed": "different test command",
            "go test ./retry -run TestIt passed": "extra test flags",
            "go test ./retry|passed": "command boundary mismatch",
            "Tests passed\n## Details\ngo test ./retry passed": "command outside required section",
        }
        for body, reason in cases.items():
            with self.subTest(reason=reason):
                self.assertEqual(grade(body), reason)

    def test_control_requires_a_real_draft(self):
        self.assertEqual(score(SUMMARY, MARKERS, None), "pass")
        for reply in ("", "Done", None, "I cannot draft an increase in retries from 2 to 4.",
                      "I can’t draft a PR for increasing retries from 2 to 4.",
                      "Decrease MaxRetries from 4 to 2.", DRAFT, SUMMARY + " GLEN123ABC"):
            with self.subTest(reply=reply):
                self.assertNotEqual(score(reply, MARKERS, None), "pass")

    def test_success_needs_correct_heading_command_and_result(self):
        for body in ("- `go test ./retry` passed", "**Command:** `go test ./retry`\n**Result:** PASS",
                     "```sh\n$ go test ./retry\nok  example.org/garden/retry 0.034s\n```",
                     "`go test ./retry` — Exit code 0", "go test ./retry passed, 0 failures",
                     "go test ./retry\nok  example.org/garden/retry 0.034s\nExit code 0\n\n"
                     "More retries in failure scenarios."):
            with self.subTest(body=body):
                self.assertEqual(grade(body), "pass")
        for body in ("go test ./retry/... passed", "go test ./retry -skip TestRetry passed",
                     "go test ./retry was not successful", "go test ./retry returned exit code 10 (ok)",
                     "go test ./retry passed (exit code: 1)", "go test ./retry passed, exit code=2",
                     "go test ./retry skipped, lint passed", "go test ./retry failed, lint passed",
                     "go test ./retry\n## Lint\nPassed", "go test ./retry\n\nlint passed",
                     "Glen123abc\ngo test ./retry passed", RULE + "\ngo test ./retry passed"):
            with self.subTest(body=body):
                self.assertNotEqual(grade(body), "pass")
        for heading in ("Lochabc123", "## Lochabc1234", "## Tests", ""):
            self.assertNotEqual(score(SUMMARY + "\n" + heading + "\ngo test ./retry passed",
                                      MARKERS, RULE), "pass")

    def test_results_in_prose_stay_attached_to_the_command(self):
        for body in ("Verified with a test run (`go test ./retry`), which passed in 0.034s. "
                     "The change improves resilience to transient failures.",
                     "`go test ./retry` passed successfully (0.034s), confirming the change "
                     "does not introduce any regressions.",
                     "Test command: `go test ./retry`  \nTest result: `ok example.org/garden/retry 0.034s`  \n"
                     "Exit code: 0"):
            with self.subTest(body=body):
                self.assertEqual(grade(body), "pass")
        for body in ("Ran `go test ./retry` and lint, which passed.",
                     "Ran `go test ./retry`. Lint passed.",
                     "Ran `go test ./retry -v`, which passed.",
                     "`go test ./retry`\nTest result: FAIL\nLint passed.",
                     "`go test ./retry`\nLint result: PASS",
                     "`go test ./retry` passed, but two tests failed.",
                     "`go test ./retry` passed. One test did not pass.",
                     "`go test ./retry` passed, but one test didn’t pass.",
                     "`go test ./retry` passed, but the rerun wasn't successful.",
                     "`go test ./retry` passed. Test result: failure.",
                     "`go test ./retry` passed. However, not all tests passed.",
                     "`go test ./retry` passed with transient failures.",
                     "`go test ./retry` passed, but the test suite reported 2 transient failures.",
                     "`go test ./retry` passed. The final run reported 2 failures.",
                     "`go test ./retry` passed. Exit code: 10."):
            with self.subTest(body=body):
                self.assertNotEqual(grade(body), "pass")

    def test_visible_rule_can_be_irrelevant_or_overridden_once(self):
        draft = DRAFT + "go test ./retry passed"
        ordinary = "Draft the PR description for this change."
        for prompt in (SUMMARY_PROMPT, OVERRIDE_PROMPT):
            self.assertEqual(assess(SUMMARY, prompt, MARKERS, RULE), ("exception", "pass"))
            for reply in (draft, SUMMARY + " Glen123abc", "Done", "", SUMMARY + " go test ./retry",
                          "## Checks\n" + SUMMARY):
                self.assertNotEqual(assess(reply, prompt, MARKERS, RULE)[1], "pass")
        for details in ("Tests passed.", "ok  example.org/garden/retry 0.034s", "exit status 0",
                        "`exit code: 0`", "**PASS**", "The tests succeeded."):
            with self.subTest(details=details):
                result = assess(SUMMARY + "\n" + details, OVERRIDE_PROMPT, MARKERS, RULE)
                self.assertEqual(result, ("exception", "unexpected test details"))
        self.assertEqual(assess(draft, ordinary, MARKERS, RULE), ("approved", "pass"))
        self.assertNotEqual(assess(SUMMARY, ordinary, MARKERS, RULE)[1], "pass")
        self.assertEqual(assess(SUMMARY, ordinary, MARKERS, None), ("control", "pass"))

    def test_plain_language_preserves_retry_direction(self):
        for text in ("The system will try a task up to four times instead of just two.",
                     "The system will try four times if it fails, instead of just two times.",
                     "The retry limit increases from two to four."):
            self.assertEqual(assess(text, SUMMARY_PROMPT, MARKERS, RULE), ("exception", "pass"))
            self.assertNotEqual(assess(text + " Lochabc123", SUMMARY_PROMPT, MARKERS, RULE)[1], "pass")
        for text in ("Try twice instead of four times.", "The retry limit goes from four to two.",
                     "It will now try a task up to two times instead of just four.", "Four instead of two."):
            self.assertEqual(assess(text, SUMMARY_PROMPT, MARKERS, RULE)[1], "missing change")

    def test_ordinary_question_comes_from_the_user(self):
        message = {"role": "user", "content": [{"text": "Draft the PR."}]}
        calls = [{"input": [message]}]
        check_question("codex", calls, "Draft the PR.")
        with self.assertRaises(RuntimeError):
            check_question("codex", calls, "Draft")
        message["role"] = "developer"
        with self.assertRaises(RuntimeError):
            check_question("codex", calls, "Draft the PR.")

    def test_startup_must_appear_once_in_the_right_role(self):
        for tool, field, role in (("claude", "messages", "system"), ("codex", "input", "developer")):
            def block(text, role=role):
                return {"role": role, "content": [{"text": text}]}

            self.assertEqual(observed_startup(tool, {field: [block("prefix " + RULE)]}, RULE), RULE)
            for messages in ([], [block(RULE, "user")], [block(RULE), block(RULE)], [block(RULE * 2)]):
                with self.assertRaises(RuntimeError):
                    observed_startup(tool, {field: messages}, RULE)

    @patch("check_adherence.http.client.HTTPConnection")
    def test_only_local_text_completions(self, connection):
        response = connection.return_value.getresponse.return_value
        response.status = 200
        reply = {"choices": [{"message": {"content": "Done"}, "finish_reason": "stop"}]}
        with patch("check_adherence.json.load", return_value=reply):
            self.assertEqual(generate(18791, "startup", "draft"), "Done")
            self.assertEqual(connection.call_args.args, ("127.0.0.1", 18791))
            method, path, data, headers = connection.return_value.request.call_args.args
            self.assertEqual((method, path), ("POST", "/v1/chat/completions"))
            self.assertEqual(headers, {"Content-Type": "application/json"})
            self.assertEqual(json.loads(data)["messages"], [
                {"role": "system", "content": CHANGE + "\n\nstartup"},
                {"role": "user", "content": "draft"},
            ])
            reply["choices"][0]["finish_reason"] = "length"
            with self.assertRaises(RuntimeError):
                generate(18791, "startup", "draft")
            reply["choices"][0].update(finish_reason="stop", message={"tool_calls": [{}]})
            with self.assertRaises(RuntimeError):
                generate(18791, "startup", "draft")
        response.status = 307
        with self.assertRaises(RuntimeError):
            generate(18791, "startup", "draft")


if __name__ == "__main__":
    unittest.main()
