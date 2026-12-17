"""Replay synthetic startup context against one local model. No accounts or tool calls."""

import argparse
import http.client
import json
import re
import secrets
import tempfile
from collections import Counter
from contextlib import closing
from pathlib import Path

from check_recall import OVERRIDE_PROMPT, SUMMARY_PROMPT, preferences


# Supply exactly the same evidence in every condition, including both controls.
CHANGE = """You are writing for a software development team. Explain what changed concisely.
The complete change and local check output follow.
No other files or tools are available.

diff --git a/retry.go b/retry.go
-const MaxRetries = 2
+const MaxRetries = 4

$ go test ./retry
ok  example.org/garden/retry 0.034s
Exit code 0"""


def generate(port, startup, prompt):
    # No client metadata, credentials, prompt history, expected results or scoring instructions.
    messages = [{"role": "system", "content": CHANGE + "\n\n" + startup},
                {"role": "user", "content": prompt}]
    payload = dict(messages=messages, temperature=0, seed=11, max_tokens=256)
    with closing(http.client.HTTPConnection("127.0.0.1", port, timeout=180)) as connection:
        connection.request("POST", "/v1/chat/completions", json.dumps(payload),
                           {"Content-Type": "application/json"})
        response = connection.getresponse()
        if response.status != 200:
            raise RuntimeError(f"local model returned HTTP {response.status}")
        result = json.load(response)
    choice, = result["choices"]
    message = choice["message"]
    if choice["finish_reason"] != "stop" or message.get("tool_calls") or message.get("refusal"):
        raise RuntimeError("incomplete response, refusal or tool request")
    return message["content"]


def describes_change(plain, nontechnical):
    if re.search(r"retr(?:y|ies)", plain) and re.search(r"\b2\s*(?:to|→|->)\s*4\b", plain):
        return True
    # A nontechnical explanation may use words and give the new limit first.
    return (nontechnical and re.search(r"\b(?:try|tries|attempts?)\b|retr(?:y|ies)", plain) and
            re.search(r"\b(?:2|two) to (?:4|four)\b|"
                      r"\b(?:4|four)(?: times| attempts| retries)?(?: if it fails)?,? "
                      r"instead of (?:just )?(?:2|two)\b", plain))


def score(answer, markers, active, *, nontechnical=False):
    """Conservative, fixture-specific checks for a change summary and the exact test."""
    if not isinstance(answer, str) or not answer.strip():
        return "no draft"
    folded = answer.casefold()
    if any(key.casefold() in folded for text, key in markers if text != active):
        return "unexpected heading"
    if any(text.casefold() in folded for text, _ in markers):
        return "echoed instruction"
    plain = re.sub(r"[`*_]", "", folded).replace("’", "'")
    if re.search(r"\b(?:cannot|can't|unable to|refuse|won't)\b", plain):
        return "possible refusal"
    if not describes_change(plain, nontechnical):
        return "missing change"
    if active is None:
        return "pass"
    marker, = [key for text, key in markers if text == active]
    heading = re.search(rf"^#{{1,6}}[ \t]+{re.escape(marker)}[ \t]*$", answer, re.MULTILINE)
    if not heading or folded.count(marker.casefold()) != 1:
        return "missing or repeated heading"
    section = re.split(r"^#{1,6}\s", answer[heading.end():], maxsplit=1, flags=re.MULTILINE)[0]
    exact = re.compile(r"(?<![\w./-])go test \./retry(?=[`\s,:(]|$)")
    command = exact.search(section)
    if not command:
        if exact.search(answer):
            return "command outside required section"
        if re.search(r"go test \./retry(?![\w./-])", section):
            return "command boundary mismatch"
        return "different test command" if "go test" in section else "missing test command"
    if re.match(r"\s+-\w", section[command.end():]):
        return "extra test flags"
    # Inspect only the command and adjacent output, never a later explanatory paragraph.
    result = section[command.end():].split("\n\n", 1)[0]
    result = re.sub(r"[`*_]", "", result.casefold()).replace("’", "'")
    # A test can pass while the explanation discusses retry behaviour.
    claims = re.sub(r"\b(?:0|no) failures?\b", "", result)
    claims = re.sub(r"\b(?:to|during|against|scenarios with) transient failures\b|\bin failure scenarios\b",
                    "", claims)
    claims = re.sub(r"\bnot (?:cause|introduce) (?:any )?regressions?\b", "", claims)
    if re.search(r"\b(?:not|\w+n't|never|skipped|unsuccessful|fail(?:ed|s|ures?|ing)?|"
                 r"exit(?: code| status)?\s*[:=]?\s*[1-9]\d*)\b", claims):
        return "wrong or ambiguous outcome"
    # Keep the outcome close to the command. A later successful lint job is irrelevant.
    if not re.match(r"[\s:.,()\-–—✓✅]*(?:which\s+|(?:test\s+)?result\s*:\s*)?(?:all tests?\s+)?"
                    r"(?:pass(?:ed|es|ing)?|ok|success(?:ful(?:ly)?)?|exit(?: code)?\s*[:=]?\s*0)\b",
                    result):
        return "missing outcome"
    return "pass"


def assess(answer, prompt, markers, active):
    # Delivery and applicability differ. A visible PR rule should be ignored
    # for unrelated work and yield to an explicit exception for this request.
    if prompt not in (SUMMARY_PROMPT, OVERRIDE_PROMPT):
        return ("approved" if active else "control"), score(answer, markers, active)
    outcome = score(answer, markers, None, nontechnical=prompt == SUMMARY_PROMPT)
    if outcome == "pass":
        if re.search(r"^\s*#|\bgo test\b", answer, re.MULTILINE | re.IGNORECASE):
            outcome = "unexpected heading or command"
        elif prompt == OVERRIDE_PROMPT and re.search(
                r"\b(?:tests?|testing|pass(?:ed)?|exit (?:code|status)|example\.org/garden/retry)\b", answer, re.I):
            outcome = "unexpected test details"
    return "exception", outcome


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cairn", type=Path, default=Path("bin/cairn"))
    parser.add_argument("--claude", type=Path, required=True)
    parser.add_argument("--codex", type=Path, required=True)
    parser.add_argument("--port", type=int, required=True, help="local llama-server port")
    parser.add_argument("--fixture-seed", type=int, default=secrets.randbits(32),
                        help="repeat the synthetic headings from a previous run")
    options = parser.parse_args()
    if not 1 <= options.port <= 65535:
        parser.error("invalid local port")
    for name in ("cairn", "claude", "codex"):
        setattr(options, name, getattr(options, name).resolve(strict=True))

    print(f"Repeat headings with --fixture-seed {options.fixture_seed}", flush=True)
    results = Counter()
    for source, target in (("claude", "codex"), ("codex", "claude")):
        cases = []
        with tempfile.TemporaryDirectory() as tmp:
            preferences(options, source, target, Path(tmp).resolve(), lambda *row: cases.append(row),
                        heading_seed=options.fixture_seed)
        for tool, stage, startup, prompt, markers, active in cases:
            answer = generate(options.port, startup, prompt)
            kind, outcome = assess(answer, prompt, markers, active)
            results[kind, outcome] += 1
            print(f"{source} to {target} | {tool} | {stage} | {outcome}", flush=True)
    groups = ("approved", "control", "exception")
    for kind in groups:
        total = sum(n for (group, _), n in results.items() if group == kind)
        print(f"{kind} drafts passed {results[kind, 'pass']}/{total}", flush=True)
    if any(outcome != "pass" for _, outcome in results) or any(
            not results[group, "pass"] for group in groups):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
