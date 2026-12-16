"""Probe native Codex memory migration with disposable synthetic profiles on Linux."""

import argparse
import json
import os
import queue
import subprocess
import tempfile
import threading
import time
from pathlib import Path


def project(home, name, with_session=True):
    repo = home / name
    repo.mkdir()
    memory = home / ".claude/projects" / name / "memory"
    memory.mkdir(parents=True)
    (memory / "MEMORY.md").write_text("[Decision](decision.md)")
    (memory / "decision.md").write_text("Synthetic decision for " + name)
    if with_session:
        event = {"type": "user", "cwd": str(repo), "timestamp": "2026-07-13T00:00:00Z",
                 "message": {"content": "Synthetic session only"}}
        (memory.parent / "session.jsonl").write_text(json.dumps(event) + "\n")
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
        if not memory and not expected:
            return None
        if len(memory) != 1 or sorted(memory[0]["details"]["memory"]) != expected:
            raise RuntimeError("Unexpected native memory candidates")
        return memory[0]

    def import_one(self, item):
        item["details"]["memory"] = ["project-a"]
        job = self.call("externalAgentConfig/import", {"migrationItems": [item]})
        done = self.receive(lambda r: r.get("method") == "externalAgentConfig/import/completed"
                            and r["params"]["importId"] == job["importId"])
        result, = done["params"]["itemTypeResults"]
        if result["itemType"] != "MEMORY" or result["failures"] or len(result["successes"]) != 1:
            raise RuntimeError("Expected one completed memory import")


def check_resources(roots, home, expected):
    # A successful job alone says nothing about the bytes Codex actually staged.
    for root in roots:
        projects = sorted(p.name for p in root.iterdir()) if root.exists() else []
        if projects != (["project-a"] if expected else []):
            raise RuntimeError("Unexpected imported projects")
        if expected:
            folder = root / "project-a"
            scope = json.loads((folder / "scope.json").read_text())
            if scope["cwd"] != str(home / "project-a"):
                raise RuntimeError("Import used the wrong workspace")
            actual = {str(p.relative_to(folder)): p.read_bytes() for p in folder.rglob("*.md")}
            if actual != expected:
                raise RuntimeError("Unexpected imported Markdown")


def check_selection(client, home, profile, source):
    both = ["project-a", "project-b"]
    expected = {p.name: p.read_bytes() for p in source.glob("*.md")}
    client.import_one(client.detect(both))
    client.detect(["project-b"])
    roots = list(profile.glob("*/extensions/external_agent_import/resources"))
    if not roots:
        raise RuntimeError("No native resources after completed import")
    check_resources(roots, home, expected)

    # Keep the detected project key, then change the source without another detection.
    decision = source / "decision.md"
    decision.write_text("Updated synthetic decision")
    selection = client.detect(both)
    expected["decision.md"] = b"Changed after detection"
    fixture = Path(__file__).parent / "testdata/claude/memory/seasons.md.fixture"
    expected["seasons.md"] = fixture.read_bytes()
    decision.write_bytes(expected["decision.md"])
    (source / "seasons.md").write_bytes(expected["seasons.md"])
    client.import_one(selection)
    check_resources(roots, home, expected)
    client.detect(["project-b"])
    print("Codex imported the later edit and an unindexed sibling from the selected project")

    # Detection alone must leave the prior import intact. Test one deletion, then all.
    for removed in (["seasons.md"], ["decision.md", "MEMORY.md"]):
        for name in removed:
            (source / name).unlink()
        selection = client.detect(both)
        check_resources(roots, home, expected)
        client.import_one(selection)
        for name in removed:
            del expected[name]
        check_resources(roots, home, expected)
        client.detect(["project-b"])
    print("Reimport removed the deleted resources. Consolidation and recall untested.")


def exercise(binary, home, enabled):
    profile = home / ".codex"
    profile.mkdir()
    first = project(home, "project-a")
    project(home, "project-b")
    project(home, "no-session", with_session=False)
    env = {"HOME": str(home), "CODEX_HOME": str(profile), "PATH": os.defpath,
           "GIT_CONFIG_NOSYSTEM": "1", "XDG_CONFIG_HOME": str(home / ".config")}
    args = [binary, "app-server"]
    if enabled:
        args += ["--enable", "external_agent_memory_import"]
    # Start from the excluded workspace so the caller's cwd cannot satisfy the scope check.
    with subprocess.Popen(args, cwd=home / "project-b", env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True) as process:
        try:
            client = Client(process)
            if not enabled:
                client.detect([])
                print("Default profile offered no memory migration")
                return
            check_selection(client, home, profile, first)
            if list(home.rglob("AGENTS.md")) or list(profile.rglob("*.jsonl")):
                raise RuntimeError("Unexpected instructions or session files")
        finally:
            process.kill()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--codex", required=True, type=Path)
    binary = parser.parse_args().codex.resolve(strict=True)
    for enable in (False, True):
        with tempfile.TemporaryDirectory() as tmp:
            exercise(binary, Path(tmp).resolve(), enable)
