"""Exercise an installed Cairn in an isolated home, using only public commands."""

import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def files(root):
    return {p.relative_to(root): p.read_bytes() for p in root.rglob("*") if p.is_file()}


def check_memories(executable):
    with tempfile.TemporaryDirectory(prefix="cairn notes ") as directory:
        home = Path(directory).resolve()
        verify(executable, home)
        # Only the portable folder moves to the second machine.
        with tempfile.TemporaryDirectory(prefix="cairn restored ") as target:
            restored = Path(target).resolve()
            shutil.copytree(home / ".cairn", restored / ".cairn")
            run = commands(executable, restored)
            report = run("sync")
            require(report["new"] == report["portable"] == 1, "Wrong restore count")
            notes = run("memory", "list")
            require(len(notes) == 1 and notes[0]["content"] == "Reviewed codex",
                    "Portable restore lost the reviewed copy")
            require(not run("memory", "list", "--project", "demo"), "Private project leaked")
            require(run("sync")["unchanged"] == 1, "Restore did not converge")


def commands(executable, home):
    env = {"HOME": str(home), "USERPROFILE": str(home), "LOCALAPPDATA": str(home)}
    if os.name == "nt":
        env["SystemRoot"] = os.environ["SystemRoot"]

    def run(*args, reject=None):
        index = 2 if args[0] in ("memory", "settings") else 1
        result = subprocess.run([executable, *args[:index], "--json", *args[index:]], env=env, cwd=home,
                                timeout=30, capture_output=True, text=True)
        if args[0] == "import":
            output = result.stdout + result.stderr
            require("Reviewed " not in output and str(home) not in output,
                    "Private import disclosed source details")
        if reject:
            require(result.returncode == 1 and reject in result.stderr,
                    f"Expected rejection for {args[0]} ({reject})")
            return None
        require(result.returncode == 0, f"{args[0]} failed: {result.stderr}")
        return json.loads(result.stdout)

    return run


def verify(executable, home):
    run = commands(executable, home)
    sources = {
        ".claude/projects/-demo/memory/MEMORY.md": "[first](first.md)",
        ".claude/projects/-demo/memory/first.md": "Linked topic",
        ".claude/projects/-demo/memory/second.md": "Unlinked topic",
        ".codex/memories/memory_summary.md": "Generated content",
        ".codex/memories_v2/memory_summary.md": "Generated content",
        ".gemini/config/rules/learned.md": "---\ntrigger: manual\n---\nCheck labels",
    }
    for path, content in sources.items():
        dest = home / path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(content.encode())
    roots = [home / name for name in (".claude", ".codex", ".gemini")]
    before = [files(root) for root in roots]
    run("settings", "set", "providers", "claude,codex,cursor,kiro,antigravity")
    first = run("sync")
    require(first["new"] == first["claude_topics"] == 2, "Expected both Claude topics")
    repeat = run("sync")
    require(repeat["unchanged"] == 2 and repeat["new"] == 0, "Repeated sync added notes")
    require(not run("memory", "list"), "Automatic refresh leaked into personal scope")
    for path in sources:
        if path.startswith(".codex/"):
            run("import", "--private", "--from", "codex", "--file", path,
                reject="generated memory")
    rules = run("scan", "--from", "antigravity", "--client", "cli")
    require(len(rules) == 1 and rules[0]["kind"] == "rule" and rules[0]["activation"] == "manual",
            "Antigravity rule lost its activation")

    portable = files(home / ".cairn")
    for provider in ("codex", "cursor", "kiro", "antigravity"):
        scope = ["--project", "demo"] if provider == "cursor" else []
        path = home / (provider + ".md")
        text = "Reviewed " + provider
        path.write_bytes(text.encode())
        args = ["import", "--private", "--from", provider, "--file", path.name, *scope]
        if provider == "kiro" and os.name == "posix" and os.geteuid() != 0:
            path.chmod(0)
            try:
                run(*args, reject="cannot read")
            finally:
                path.chmod(0o600)
        preview = run(*args, "--dry-run")
        require(preview["new"] == 1 and preview["saved"] == 0, "Unexpected preview")
        require(not run("memory", "search", *scope, provider), "Preview saved a note")
        saved, retry = run(*args), run(*args)
        require(saved["saved"] == 1 and retry["saved"] == 0 and retry["unchanged"] == 1,
                f"Unexpected {provider} import totals")
        note, = run("memory", "search", *scope, provider)
        require([note["id"]] == preview["ids"] == saved["ids"] == retry["ids"]
                and note["content"] == text and note["source"]["tool"] == provider,
                f"Wrong {provider} memory after restart")
        require(path.read_bytes() == text.encode(), "Reviewed source changed")
    require(len(run("memory", "list")) == 3 and len(run("memory", "list", "--project", "demo")) == 1,
            "Personal and project scopes overlapped")
    require(files(home / ".cairn") == portable, "Private import changed the portable library")
    require([files(root) for root in roots] == before, "Provider files changed")

    note, = run("memory", "search", "codex")
    key = note["id"]
    run("memory", "push", "--dry-run", key)
    require(files(home / ".cairn") == portable, "Share preview wrote a file")
    run("memory", "push", key)
    entry, = json.loads((home / ".cairn/cairn.json").read_bytes())["entries"]
    require(entry["id"] == key and entry["kind"] == "note" and not entry.get("activation"),
            "Shared copy must remain an inactive note")
    portable = files(home / ".cairn")
    run("memory", "update", "--revision", str(note["revision"]), key, "Local change")
    (home / "codex.md").write_bytes(b"Reviewed external change")
    run("import", "--private", "--from", "codex", "--file", "codex.md", reject="conflict")
    require(not run("sync").get("conflicts"), "Unchanged portable copy triggered a conflict")
    pending, = run("conflicts", "--from", "codex", "--file", "codex.md")
    require(pending["id"] == key and pending["reason"] == "both changed",
            "Conflicting reviewed edit was not flagged")
    require(run("memory", "show", key)["content"] == "Local change", "Local edit lost")
    require(files(home / ".cairn") == portable, "Conflict changed the portable copy")
