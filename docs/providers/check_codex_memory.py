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
    with subprocess.Popen(args, cwd=home, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True) as process:
        try:
            client = Client(process)
            if not enabled:
                client.detect([])
                print("Default profile offered no memory migration")
                return
            both = ["project-a", "project-b"]
            client.import_one(client.detect(both))
            client.detect(["project-b"])
            files = list(profile.rglob("decision.md"))
            if not files or any(path.read_bytes() != (first / "decision.md").read_bytes()
                                or path.parent.name != "project-a"
                                or json.loads((path.parent / "scope.json").read_text())["cwd"] != str(home / "project-a")
                                for path in files):
                raise RuntimeError("Unexpected memory payload or scope")
            if list(home.rglob("AGENTS.md")) or list(profile.rglob("*.jsonl")):
                raise RuntimeError("Unexpected instructions or session files")
            (first / "decision.md").write_text("Updated synthetic decision")
            client.detect(both)
            print("Selected project imported, repeat skipped, edit detected. Recall untested.")
        finally:
            process.kill()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--codex", required=True, type=Path)
    binary = parser.parse_args().codex.resolve(strict=True)
    for enable in (False, True):
        with tempfile.TemporaryDirectory() as tmp:
            exercise(binary, Path(tmp).resolve(), enable)
