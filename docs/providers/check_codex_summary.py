"""Check Codex summary access in disposable Linux fixtures. Never use a real profile."""

import argparse
import hashlib
import io
import json
import os
import subprocess
import tempfile
import time
from pathlib import Path
from types import SimpleNamespace

from check_codex_memory import Client
from check_recall import client as configure_client


# SHA-256 of the unpacked x86_64 musl executables from the two tagged releases.
CURRENT = "3a06dba71debee8e224a2456767df20081b94478eae5341af05a8ba5f132885f"
OLDER = "847939c01c628eaad8a8754ac9eb365c03c55a24d5264a6f2deba8fc67c909b4"
READ = "thread/memory/read"
SUMMARIES = {v: f"Garden {v} uses cedar (internal nickname)\nOther project uses oak"
             for v in ("v1", "v2")}


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def pinned(path, expected):
    digest = hashlib.sha256()
    with path.open("rb") as file:
        for block in iter(lambda: file.read(1024 * 1024), b""):
            digest.update(block)
    require(digest.hexdigest() == expected, "Expected a pinned Codex Linux executable")
    return path.resolve(strict=True)


def check_timeout():
    # The fake app server accepts initialize but never answers the summary request.
    fake = SimpleNamespace(stdin=io.StringIO(), stdout=io.StringIO('{"id":1,"result":{}}\n'))
    rpc = Client(fake)
    rpc.timeout = 0.1
    try:
        rpc.call(READ, {"threadId": "fixture"})
    except TimeoutError:
        return
    raise SystemExit("A stalled summary request must fail closed")


def probe(binary, case, version="v1"):
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp).resolve()
        repo = home / "empty"
        repo.mkdir()
        env = dict(HOME=str(home), PATH=os.defpath, GIT_CONFIG_NOSYSTEM="1",
                   XDG_CONFIG_HOME=str(home / ".config"), TMPDIR=str(home))
        configure_client("codex", home, "http://127.0.0.1:1", env, False)
        profile = home / ".codex"
        for label, directory in [("v1", "memories"), ("v2", "memories_v2")]:
            # Only synthetic inputs here. Leave the other version populated in every case.
            path = profile / directory / "memory_summary.md"
            path.parent.mkdir()
            if label == version and case == "missing":
                continue
            if label == version and case == "unreadable":
                path.mkdir()
                continue
            path.write_text("  \n" if label == version and case == "blank" else SUMMARIES[label])

        marker = home / "mcp-started"
        with (profile / "config.toml").open("a") as config:
            config.write(f"""
[analytics]
enabled = false
[features]
plugins = false
hooks = false
memories = {json.dumps(case != 'disabled')}
[memories]
generate_memories = false
use_memories = {json.dumps(case != 'unused')}
version = "{version}"
[mcp_servers.fixture]
enabled = {json.dumps(case == 'startup')}
command = "/usr/bin/touch"
args = [{json.dumps(str(marker))}]
""")
        if case == "startup":
            schema = home / "schema"
            subprocess.run([binary, "app-server", "generate-ts", "--experimental", "--out", schema],
                           cwd=repo, env=env, timeout=20, check=True, capture_output=True)
            supported = READ in (schema / "ClientRequest.ts").read_text()
            require(not marker.exists(), "Unexpected tool during schema generation")

        with subprocess.Popen([binary, "app-server"], cwd=repo, env=env, stdin=subprocess.PIPE,
                              stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True) as child:
            try:
                rpc = Client(child)
                require(not marker.exists(), "Unexpected tool before thread start")
                params = dict(ephemeral=True, sandbox="read-only", cwd=str(repo))
                if case == "override":
                    params["config"] = {"memories": {"version": "v2"}}
                thread = rpc.call("thread/start", params)["thread"]
                require(thread["ephemeral"] and thread["turns"] == [], "Expected an empty ephemeral thread")
                if case == "startup":
                    deadline = time.monotonic() + 2
                    while not marker.exists() and time.monotonic() < deadline:
                        time.sleep(0.02)
                    require(marker.exists(), "Recheck when Codex starts configured tools")
                    return supported
                data = rpc.call(READ, {"threadId": thread["id"]})
                require(not marker.exists(), "Disabled tool ran")
                return data["summary"]
            finally:
                child.kill()
                child.wait(timeout=5)
                require(not any(profile.rglob("*.jsonl")), "Unexpected Codex session files")


def reviewed_import(cairn, summary, version):
    # The test author chooses one line, removes a detail, then assigns an explicit scope.
    selected = summary.splitlines()[0].removesuffix(" (internal nickname)")
    require(selected == f"Garden {version} uses cedar", "Review fixture changed")
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp)
        excerpt = home / "review.md"
        excerpt.write_text(selected)

        def run(*args, conflict=False):
            result = subprocess.run([cairn, *args], cwd=home, env={"HOME": tmp, "PATH": os.defpath},
                                    text=True, capture_output=True, timeout=10)
            require(result.returncode == (1 if conflict else 0), "Unexpected Cairn exit status")
            if args[0] == "import":
                output = result.stdout + result.stderr
                require(not any(s in output for s in (tmp, selected, "nickname", "oak", "review.md")),
                        "Private import disclosed fixture details")
            if conflict:
                require("conflict" in result.stderr, "Expected a private conflict")
                return
            return json.loads(result.stdout)

        source = ["--from", "codex", "--file", "review.md", "--project", "garden", "--json"]
        save = ["import", "--private", *source]
        require(run(*save, "--dry-run")["saved"] == 0, "Preview saved a note")
        require(run(*save)["saved"] == 1 and run(*save)["unchanged"] == 1, "Repeat import changed")
        note, = run("memory", "list", "--project", "garden", "--json")
        require(note["content"] == selected and note["source"]["tool"] == "codex"
                and note["kind"] == "note" and not note.get("activation"), "Wrong reviewed note")
        require(not run("memory", "list", "--json"), "Unexpected personal note")
        run("memory", "update", "--json", "--revision", str(note["revision"]), note["id"], "Private edit")
        excerpt.write_text("Edited excerpt")
        run(*save, conflict=True)
        pending, = run("conflicts", *source)
        require(pending["id"] == note["id"] and pending["reason"] == "both changed", "Missing conflict")
        require(run("memory", "show", "--json", note["id"])["content"] == "Private edit", "Lost edit")
        require(not (home / ".cairn").exists(), "Unexpected portable library")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--codex", required=True, type=Path)
    parser.add_argument("--older", type=Path)
    parser.add_argument("--cairn", type=Path, default=Path("bin/cairn"))
    args = parser.parse_args()
    check_timeout()
    binary = pinned(args.codex, CURRENT)
    cairn = args.cairn.resolve(strict=True)
    require(probe(binary, "startup"), "Expected summary API on Codex 0.177.4")
    if args.older:
        require(not probe(pinned(args.older, OLDER), "startup"), "Unexpected summary API on 0.114.0")
    print("Starting an empty read-only thread launched the configured test command")
    for version in SUMMARIES:
        summary = probe(binary, "enabled", version)
        require(summary == SUMMARIES[version], "Incorrect summary or project boundary")
        reviewed_import(cairn, summary, version)
        for case in ("unused", "disabled", "blank", "missing", "unreadable"):
            require(probe(binary, case, version) is None, "Expected null for " + case)
    require(probe(binary, "override") == SUMMARIES["v2"], "Thread override did not select v2")
    print("Timeout, version selection, null cases and private excerpt checks passed")


if __name__ == "__main__":
    try:
        main()
    except Exception:
        raise SystemExit("Codex summary check failed. Check the pinned binaries and test environment.") from None
