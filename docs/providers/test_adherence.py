import json
import unittest
from unittest.mock import patch

from check_adherence import CHANGE, generate, score
from check_recall import check_question, observed_startup, preference_heading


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
