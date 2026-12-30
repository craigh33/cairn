"""Probe native Codex memory migration with disposable synthetic profiles on Linux or macOS."""

import argparse
import json
import os
import queue
import subprocess
import tempfile
import threading
import time
from contextlib import contextmanager
from http.server import HTTPServer
from pathlib import Path

from check_recall import Fixture


def project(home, name, claude):
    repo = home / name
    repo.mkdir()
    with HTTPServer(("127.0.0.1", 0), Fixture) as server:
        server.requests = []
        server.command = None
        env = dict(HOME=str(home), PATH=os.defpath, CLAUDE_CONFIG_DIR=str(home / ".claude"),
                   ANTHROPIC_BASE_URL=f"http://127.0.0.1:{server.server_port}",
                   ANTHROPIC_API_KEY="synthetic-fixture", DISABLE_AUTOUPDATER="1",
                   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", NO_PROXY="127.0.0.1")
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            subprocess.run([claude, "-p", "--tools", "", "--strict-mcp-config", "--", "Fixture only"],
                           cwd=repo, env=env, capture_output=True, timeout=35, check=True)
            if not server.requests:
                raise RuntimeError("No request to the Claude fixture")
        finally:
            server.shutdown()
            worker.join()
    folder, = (p for p in (home / ".claude/projects").iterdir() if p.name.endswith(name))
    return topics(folder, name)


def topics(folder, name):
    memory = folder / "memory"
    memory.mkdir(parents=True, exist_ok=True)
    (memory / "MEMORY.md").write_text("[Decision](decision.md)")
    (memory / "decision.md").write_text("Synthetic decision for " + name)
    return memory


class Client:
    def __init__(self, process, timeout=15):
        self.process = process
        self.timeout = timeout
        self.messages = queue.Queue()
        self.sequence = 0
        threading.Thread(target=self.read, daemon=True).start()
        self.call("initialize", {"clientInfo": {"name": "cairn_fixture", "version": "1"},
                                 "capabilities": {"experimentalApi": True}})
        self.send({"method": "initialized", "params": {}})

    def read(self):
        for line in self.process.stdout:
            self.messages.put(json.loads(line))

    def send(self, message):
        self.process.stdin.write(json.dumps(message) + "\n")
        self.process.stdin.flush()

    def receive(self, match):
        deadline = time.monotonic() + self.timeout
        while time.monotonic() < deadline:
            try:
                response = self.messages.get(timeout=max(0, deadline - time.monotonic()))
            except queue.Empty:
                break
            if "error" in response:
                raise RuntimeError("Codex rejected the fixture request")
            if match(response):
                return response
        raise TimeoutError("No matching Codex response")

    def call(self, method, params):
        self.sequence += 1
        self.send({"id": self.sequence, "method": method, "params": params})
        return self.receive(lambda r: r.get("id") == self.sequence)["result"]

    def detect(self, expected):
        params = {"includeHome": True, "cwds": [], "maxSessions": 0}
        items = self.call("externalAgentConfig/detect", params)["items"]
        memory = [item for item in items if item["itemType"] == "MEMORY"]
        if not expected:
            if memory:
                raise RuntimeError("Unexpected memory migration")
            return None
        if len(memory) != 1 or sorted(memory[0]["details"]["memory"]) != expected:
            raise RuntimeError("Unexpected native memory candidates")
        return memory[0]

    def import_one(self, item, key):
        item["details"]["memory"] = [key]
        job = self.call("externalAgentConfig/import", {"migrationItems": [item]})
        done = self.receive(lambda r: r.get("method") == "externalAgentConfig/import/completed"
                            and r["params"]["importId"] == job["importId"])
        result, = done["params"]["itemTypeResults"]
        if result["itemType"] != "MEMORY" or result["failures"] or len(result["successes"]) != 1:
            raise RuntimeError("Expected one completed memory import")


def check_resources(profile, home, key, expected):
    roots = list(profile.glob("*/extensions/external_agent_import/resources"))
    if not roots:
        raise RuntimeError("No native resources after completed import")
    # A successful job alone says nothing about the bytes Codex actually staged.
    for root in roots:
        projects = sorted(p.name for p in root.iterdir()) if root.exists() else []
        if projects != ([key] if expected else []):
            raise RuntimeError("Unexpected imported projects")
        if expected:
            folder = root / key
            scope = json.loads((folder / "scope.json").read_text())
            if scope["cwd"] != str(home / "project-a"):
                raise RuntimeError("Import used the wrong workspace")
            actual = {str(p.relative_to(folder)): p.read_bytes() for p in folder.rglob("*.md")}
            if actual != expected:
                raise RuntimeError("Unexpected imported Markdown")


def check_selection(client, home, profile, source, excluded):
    key = source.parent.name
    both = sorted([key, excluded.parent.name])
    expected = {p.name: p.read_bytes() for p in source.glob("*.md")}
    selection = client.detect(both)
    for root in profile.glob("*/extensions/external_agent_import/resources"):
        if any(root.iterdir()):
            raise RuntimeError("Detection imported a resource before approval")
    client.import_one(selection, key)
    client.detect([excluded.parent.name])
    check_resources(profile, home, key, expected)

    # Keep the detected project key, then change the source without another detection.
    decision = source / "decision.md"
    decision.write_text("Updated synthetic decision")
    selection = client.detect(both)
    expected["decision.md"] = b"Changed after detection"
    fixture = Path(__file__).parent / "testdata/claude/memory/seasons.md.fixture"
    expected["seasons.md"] = fixture.read_bytes()
    decision.write_bytes(expected["decision.md"])
    (source / "seasons.md").write_bytes(expected["seasons.md"])
    client.import_one(selection, key)
    check_resources(profile, home, key, expected)
    client.detect([excluded.parent.name])
    print("Codex imported the later edit and an unindexed sibling from the selected project")

    # Detection alone must leave the prior import intact. Test one deletion, then all.
    for removed in (["seasons.md"], ["decision.md", "MEMORY.md"]):
        for name in removed:
            (source / name).unlink()
        selection = client.detect(both)
        check_resources(profile, home, key, expected)
        client.import_one(selection, key)
        for name in removed:
            del expected[name]
        check_resources(profile, home, key, expected)
        client.detect([excluded.parent.name])
    print("Reimport removed the deleted resources. Consolidation and recall untested.")


@contextmanager
def app_server(binary, home, profile, *flags):
    env = {"HOME": str(home), "CODEX_HOME": str(profile), "PATH": os.defpath,
           "GIT_CONFIG_NOSYSTEM": "1", "XDG_CONFIG_HOME": str(home / ".config")}
    # The caller's working directory must not satisfy the scope check.
    with subprocess.Popen([binary, "app-server", *flags], cwd=home / "project-b", env=env,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True) as process:
        try:
            yield Client(process)
        finally:
            process.kill()


def exercise(binary, claude, home, default):
    profile = home / ".codex"
    profile.mkdir()
    first = project(home, "project-a", claude)
    second = project(home, "project-b", claude)
    (home / "no-session").mkdir()
    topics(home / ".claude/projects/no-session", "no-session")
    feature = "external_agent_memory_import"
    with app_server(binary, home, profile) as client:
        client.detect(sorted([first.parent.name, second.parent.name]) if default else [])
        print("Default migration", "enabled" if default else "disabled")
    with app_server(binary, home, profile, "--disable", feature) as client:
        client.detect([])
        print("Disabled profile offered no memory migration")
    with app_server(binary, home, profile, "--enable", feature) as client:
        check_selection(client, home, profile, first, second)
    if list(home.rglob("AGENTS.md")) or list(profile.rglob("*.jsonl")):
        raise RuntimeError("Unexpected instructions or Codex session files")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--codex", required=True, type=Path)
    parser.add_argument("--claude", required=True, type=Path)
    parser.add_argument("--expect-default", choices=["enabled", "disabled"], required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        exercise(args.codex.resolve(strict=True), args.claude.resolve(strict=True),
                 Path(tmp).resolve(), args.expect_default == "enabled")
