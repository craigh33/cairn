"""Exercise only synthetic Cairn profiles with optional local client checks."""

import argparse
import json
import os
import re
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path


class Probe(BaseHTTPRequestHandler):
    def do_POST(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        self.server.requests.append(json.loads(raw))
        self.send_response(400)
        self.end_headers()
        self.wfile.write(b'{"error":{"message":"end synthetic test"}}')

    def log_message(self, *args):
        pass


def check_client(binary, tool, home, repo):
    env = {"HOME": str(home), "PATH": os.defpath, "TERM": "dumb", "NO_PROXY": "127.0.0.1"}
    subprocess.run(["git", "init", "-q"], cwd=repo, env=env, check=True)
    with HTTPServer(("127.0.0.1", 0), Probe) as server:
        server.requests = []
        url = f"http://127.0.0.1:{server.server_port}"
        if tool == "codex":
            profile = home / ".codex"
            profile.mkdir(exist_ok=True)
            env["CODEX_HOME"] = str(profile)
            (profile / "config.toml").write_text(f"""model_provider="localfixture"
model="gpt-5.4"
[model_providers.localfixture]
name="LocalFixture"
base_url="{url}/v1"
wire_api="responses"
request_max_retries=0
stream_max_retries=0
""")
            args = ["exec", "--ephemeral", "--sandbox", "read-only"]
        else:
            env.update(ANTHROPIC_API_KEY="synthetic-fixture", ANTHROPIC_BASE_URL=url,
                       CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", DISABLE_AUTOUPDATER="1")
            args = ["-p", "--no-session-persistence", "--tools", "Skill", "--"]
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            invoke = "$local-explicit" if tool == "codex" else "/local-explicit"
            for prompt in ["synthetic fixture", invoke]:
                server.requests.clear()
                subprocess.run([binary, *args, prompt], cwd=repo, env=env,
                               capture_output=True, timeout=25)
                check_context(tool, server.requests, prompt == invoke)
        finally:
            server.shutdown()
            worker.join()


def check_context(tool, requests, explicit):
    payload = json.dumps(requests)
    if "synthetic-guidance-check" not in payload:
        raise RuntimeError(f"missing {tool} guidance or no request")
    if ("synthetic-body-explicit-marker" in payload) != explicit:
        raise RuntimeError(f"unexpected manual skill expansion in {tool}")
    if "synthetic-body-normal-marker" in payload:
        raise RuntimeError(f"unexpected ordinary skill expansion in {tool}")
    # Codex can advertise skills by name and path without sending their descriptions.
    catalogued = "synthetic-transfer-normal" in payload or (
        tool == "codex" and re.search(r"local-normal: \(file: [^)]*/local-normal/SKILL\.md\)", payload)
    )
    if not explicit and (not catalogued or "synthetic-transfer-explicit" in payload or
                         "local-explicit" in payload):
        raise RuntimeError(f"unexpected skill catalogue in {tool}")


def prepare(root, source, personal):
    prefix, doc, skills = ((".codex", "AGENTS.md", ".agents") if source == "codex"
                           else (".claude", "CLAUDE.md", ".claude"))
    instructions = root / prefix if personal else root
    instructions.mkdir(parents=True, exist_ok=True)
    (instructions / doc).write_text("synthetic-guidance-check")
    for name in ["explicit", "normal"]:
        folder = root / skills / "skills" / f"local-{name}"
        folder.mkdir(parents=True)
        policy = ""
        if name == "explicit":
            if source == "claude":
                policy = "disable-model-invocation: true\n"
            else:
                (folder / "agents").mkdir()
                (folder / "agents/openai.yaml").write_text("policy:\n  allow_implicit_invocation: false\n")
        (folder / "SKILL.md").write_text(
            f"---\nname: local-{name}\ndescription: synthetic-transfer-{name}\n"
            f"{policy}---\n[Review](asset.md) synthetic-body-{name}-marker\n")
        (folder / "asset.md").write_text("fixture")


def exercise(options, base, target, personal):
    source = "claude" if target == "codex" else "codex"
    repo = base / "source"
    stage = base / "stage"
    first, second = base / "first", base / "second"
    first.mkdir()
    second.mkdir()
    prepare(first if personal else repo, source, personal)
    env = {"PATH": os.defpath, "HOME": str(first), "CAIRN_ROOT": str(base / "dotfiles")}

    def run(*args):
        result = subprocess.run([options.cairn, *args], env=env, capture_output=True, text=True)
        if result.returncode:
            raise RuntimeError(result.stderr)
        return result.stdout

    project = [] if personal else ["--project", "garden"]
    scan = ["--from", source, "--json", *project]
    if not personal:
        scan.extend(["--repo", str(repo)])
    ids = [entry["id"] for entry in json.loads(run("scan", *scan))]
    if len(ids) != 3:
        raise RuntimeError("expected guidance and two skills")
    run("import", *scan, *ids)
    env["HOME"] = str(second)
    run("init")
    args = ["--output", str(stage), "--to", target, "--json", *project, *ids]
    preview = run("diff", *args)
    if run("apply", *args) != preview or json.loads(run("diff", *args)) != []:
        raise RuntimeError("preview changed or repeated plan was nonempty")
    if len(list(stage.rglob("asset.md"))) != 2:
        raise RuntimeError("missing asset")
    client = getattr(options, target)
    if client:
        workspace = base / "workspace"
        workspace.mkdir()
        check_client(client, target, stage if personal else second, workspace if personal else stage)
    print(source, "to", target, "personal" if personal else "project",
          "client checked" if client else "files checked")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cairn", type=Path, default=Path("bin/cairn"))
    parser.add_argument("--codex", type=Path)
    parser.add_argument("--claude", type=Path)
    options = parser.parse_args()
    for name in ["claude", "codex"]:
        client = getattr(options, name)
        if client:
            setattr(options, name, client.resolve(strict=True))
        for personal in [True, False]:
            with tempfile.TemporaryDirectory() as tmp:
                exercise(options, Path(tmp), name, personal)
