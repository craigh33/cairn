"""Check skill discovery, preference delivery and explicit calls in disposable loopback sessions."""

import argparse
import json
import os
import re
import secrets
import shutil
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path


def claude_events(model, command):
    stop = "tool_use" if command else "end_turn"
    usage = {"input_tokens": 1, "output_tokens": 1}
    message = dict(type="message", role="assistant", id="msg_local", model=model,
                   content=[], stop_reason=None, usage=usage)
    if command:
        block = dict(type="tool_use", id="toolu_local", name="Bash", input={})
        delta = dict(type="input_json_delta", partial_json=json.dumps({"command": command}))
    else:
        block = dict(type="text", text="")
        delta = dict(type="text_delta", text="Done")
    yield dict(type="message_start", message=message)
    yield dict(type="content_block_start", index=0, content_block=block)
    yield dict(type="content_block_delta", index=0, delta=delta)
    yield dict(type="content_block_stop", index=0)
    yield dict(type="message_delta", delta=dict(stop_reason=stop, stop_sequence=None), usage=usage)
    yield dict(type="message_stop")


def codex_events(command):
    if command:
        item = dict(type="function_call", id="fc_1", call_id="call_1", name="exec_command",
                    arguments=json.dumps({"cmd": command, "login": False}))
    else:
        item = dict(type="message", id="msg_1", role="assistant",
                    content=[dict(type="output_text", text="Done")])
    yield dict(type="response.created", response={"id": "resp_1"})
    yield dict(type="response.output_item.done", item=item)
    yield dict(type="response.completed", response={"id": "resp_1", "output": [item]})


class Fixture(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path.split("?")[0] not in ("/v1/messages", "/v1/responses"):
            self.send_error(404)
            return
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        command = None if self.server.requests else self.server.command
        self.server.requests.append(body)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        events = claude_events(body["model"], command) if "messages" in body else codex_events(command)
        for event in events:
            self.wfile.write(f"event: {event['type']}\ndata: {json.dumps(event)}\n\n".encode())

    def log_message(self, *args):
        pass


def client(tool, home, url, env, save, verb=None):
    if tool == "claude":
        env.update(ANTHROPIC_API_KEY="synthetic-fixture", ANTHROPIC_BASE_URL=url,
                   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1", DISABLE_AUTOUPDATER="1")
        verb = verb or ("remember" if save else "search")
        return ["-p", "--no-session-persistence", "--tools", "Skill,Bash",
                "--allowedTools", f"Bash(cairn agent {verb}:*)", "--"]
    profile = home / ".codex"
    profile.mkdir(mode=0o700, exist_ok=True)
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
    args = ["exec", "--ephemeral", "--sandbox"]
    if save:
        return args + ["workspace-write", "--add-dir", str(home / ".local/state/cairn")]
    return args + ["read-only"]


def tool_result(tool, request):
    if tool == "claude":
        for msg in request["messages"]:
            for part in msg["content"]:
                if isinstance(part, dict) and part.get("tool_use_id") == "toolu_local":
                    return json.loads(part["content"])
    else:
        for item in request["input"]:
            if item.get("type") == "function_call_output" and item.get("call_id") == "call_1":
                for line in item["output"].splitlines():
                    if line.startswith('{"project":'):
                        return json.loads(line)
    raise RuntimeError(f"{tool} did not return a Cairn result. Check shell access and sandbox support.")


def codex_hook_fixture(repo, approved):
    # Native approvals from reviewing Cairn's two exact commands with Codex CLI 0.177.4.
    # Never derive trust from the files under test. A changed command needs a new review.
    reviewed = {
        "session_start": "67bcea2d39dd7222e2542a5ce8b36b422a0e22f3c17056b78db6220805ddadde",
        "user_prompt_submit": "0ef67f7a57f7220f21a35776d56f36722cb6d7a3f149ed3f44607a5432c09411",
    }
    with (repo.parent / ".codex/config.toml").open("a") as config:
        config.write(f'\n[projects.{json.dumps(str(repo))}]\ntrust_level="trusted"\n')
        if not approved:
            return
        for event, digest in reviewed.items():
            key = json.dumps(f"{repo}/.codex/hooks.json:{event}:0:0")
            config.write(f'[hooks.state.{key}]\ntrusted_hash="sha256:{digest}"\n')


def requests(binary, tool, env, repo, prompt, command=None, save=False, flags=(), verb=None,
             reviewed_hooks=None):
    with HTTPServer(("127.0.0.1", 0), Fixture) as server:
        server.requests = []
        server.command = command
        env = env.copy()
        args = client(tool, repo.parent, f"http://127.0.0.1:{server.server_port}", env, save, verb)
        if tool == "codex" and reviewed_hooks is not None:
            codex_hook_fixture(repo, reviewed_hooks)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            subprocess.run([binary, *flags, *args, prompt], env=env, cwd=repo,
                           capture_output=True, timeout=60, check=True)
        finally:
            server.shutdown()
            worker.join()
        if not server.requests:
            raise RuntimeError(f"{tool} made no request to the fixture")
        return server.requests


def invoke(binary, tool, env, repo, decision, save):
    prefix = "/cairn " if tool == "claude" else "$cairn "
    question = "Remember this migration decision." if save else "What did we decide about migrations?"
    # Only locally generated fixture text ever enters a shell command.
    command = (f"cairn agent remember -- '{decision}'" if save
               else "cairn agent search -- 'migrations'")
    calls = requests(binary, tool, env, repo, prefix + question, command, save)
    if len(calls) < 2:
        raise RuntimeError(f"{tool} did not complete the tool call")
    initial = json.dumps(calls[0])
    if "cairn agent remember" not in initial or decision in initial:
        raise RuntimeError(f"{tool} did not start with just the skill and the question")
    return tool_result(tool, calls[1])


def discovery(options, base):
    repo, env, run = setup(options, base, "discovery")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    run("switch", "claude", "--with-memory", "--apply")
    run("switch", "codex", "--with-memory", "--apply")
    decision = "Migrations use " + secrets.token_hex(6)
    run("agent", "remember", decision)
    prompt = "What did we decide about migrations?"
    # The endpoint returns a final answer immediately, without requesting a tool.
    for tool, flags, described in [
        ("claude", (), True),
        ("codex", (), False),
        ("codex", ("--disable", "omit_skill_descriptions"), True),
    ]:
        calls = requests(getattr(options, tool), tool, env, repo, prompt, flags=flags)
        initial = json.dumps(calls[0])
        if prompt not in initial or "- cairn:" not in initial:
            raise RuntimeError(f"{tool} did not advertise the skill")
        if ("Recall or save project decisions in Cairn" in initial) != described:
            raise RuntimeError(f"Unexpected skill description visibility in {tool} {flags}")
        if decision in initial or "cairn agent remember" in initial:
            raise RuntimeError(f"{tool} included note content or expanded the skill before selection")
        print(tool, *flags, "advertised the skill", "with" if described else "without", "its description")


def setup(options, base, name):
    home = base / name
    repo = home / "project"
    repo.mkdir(parents=True)
    env = dict(HOME=str(home), SHELL="/bin/bash", PATH=f"{options.cairn.parent}:{os.defpath}",
               NO_PROXY="127.0.0.1", TERM="dumb")
    subprocess.run(["git", "init", "-q"], cwd=repo, env=env, check=True)

    def run(*args, cwd=repo):
        return subprocess.check_output([options.cairn, *args], cwd=cwd, env=env, text=True)
    return repo, env, run


def preferences(options, source, target, base):
    repo, env, run = setup(options, base, "preferences")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    for tool in (source, target):
        run("switch", tool, "--capture", "--apply")
    note, handoff, other_note = (secrets.token_hex(6) for _ in range(3))
    run("agent", "remember", "Private decision " + note)
    run("agent", "wrap-up", "0", "Private summary " + handoff)
    loch, glen = "Loch" + secrets.token_hex(6), "Glen" + secrets.token_hex(6)
    original = f"always include test results under {loch} in PR descriptions."
    revised = f"always list test commands and outcomes under {glen} in PR descriptions."
    hill, ridge = "Hill" + secrets.token_hex(6), "Ridge" + secrets.token_hex(6)
    personal = f"Summarise changes under {hill} in PR descriptions."
    exception = f"Summarise changes under {ridge} in PR descriptions."
    markers = ((original, loch), (revised, glen), (personal, hill), (exception, ridge))
    prompt = "Draft the PR description for this change."

    def fresh(tool, stage, active=None, *, suggest=None, cwd=repo, reviewed=True):
        question = "For this repo, " + suggest if suggest else prompt
        calls = requests(getattr(options, tool), tool, env, cwd, question, reviewed_hooks=reviewed)
        initial = json.dumps(calls[0])
        if len(calls) != 1 or question not in initial:
            raise RuntimeError(f"{tool} {stage}: expected one first request with the fixture prompt")
        if any(marker in initial for marker in (note, handoff, other_note)):
            raise RuntimeError(f"{tool} {stage}: private content reached the endpoint")
        # A notice proves the hook ran even when there should be no preference.
        if ("Cairn has project memories" in initial) != reviewed:
            raise RuntimeError(f"{tool} {stage}: unexpected startup hook status")
        if ("A Cairn project handoff is available" in initial) != (reviewed and cwd == repo):
            raise RuntimeError(f"{tool} {stage}: unexpected handoff notice")
        for rule, marker in markers:
            if initial.count(marker) != int(rule in (active, suggest)):
                raise RuntimeError(f"{tool} {stage}: unexpected preference visibility")
        if active:
            field, role = ("input", "developer") if tool == "codex" else ("messages", "system")
            if not any(item.get("role") == role and active in json.dumps(item) for item in calls[0][field]):
                raise RuntimeError(f"{tool} {stage}: preference missing from startup context")

    def review():
        return json.loads(run("preferences", "list"))

    fresh(source, "capture", suggest=original)
    pending = review()
    rule, = pending["items"]
    if rule["source"] != source or rule["text"] != original or rule.get("targets"):
        raise RuntimeError("Expected a private suggestion from the source client")
    fresh(target, "pending")
    run("preferences", "approve", rule["id"], str(pending["revision"]), target)
    if target == "codex":
        fresh(target, "without native approval", reviewed=False)
    fresh(target, "approved", original)
    fresh(source, "excluded recipient")

    # Enable a real second checkout in the same home, then return to the original.
    other = repo.parent / "unrelated"
    subprocess.run(["git", "init", "-q", other], cwd=repo.parent, env=env, check=True)
    run("switch", target, "--capture", "--apply", cwd=other)
    run("agent", "remember", "Other decision " + other_note, cwd=other)
    fresh(target, "unrelated checkout", cwd=other)
    run("switch", target, "--capture", "--apply")

    fresh(target, "suggest correction", original, suggest=revised)
    correction = review()
    suggestion, = [item for item in correction["items"] if item["id"] != rule["id"]]
    if suggestion["source"] != target or suggestion["text"] != revised or suggestion.get("targets"):
        raise RuntimeError("Expected a private correction from the receiving client")
    fresh(target, "correction pending", original)
    run("preferences", "replace", rule["id"], str(correction["revision"]), suggestion["id"])
    updated = review()
    if (updated["revision"] != correction["revision"] + 1 or
            updated["items"] != [dict(rule, text=revised, corrected_by=target, targets=[target])]):
        raise RuntimeError("Correction lost the source, identity, recipients or revision")
    fresh(target, "corrected", revised)
    run("preferences", "remove", rule["id"], str(updated["revision"]))
    fresh(target, "withdrawn")
    if review()["items"]:
        raise RuntimeError("Preference remained in review after withdrawal")
    print(source, "to", target, "verified approval, scope, correction and withdrawal on fresh requests",
          flush=True)

    def confirm(*args, cwd=repo):
        preview = run("preferences", "defaults", *args, cwd=cwd)
        code = re.search(r"Repeat with --approve ([0-9a-f]{64})$", preview)
        if not code or personal not in preview or any(value not in preview for value in args[2:]):
            raise RuntimeError("Expected a reviewable personal default")
        run("preferences", "defaults", *args, "--approve", code[1], cwd=cwd)

    def portable():
        return {p: p.read_bytes() for p in (repo.parent / ".cairn").rglob("*") if p.is_file()}

    before = portable()
    confirm("add", personal)
    default, = json.loads(run("preferences", "defaults", "list"))["items"]
    key = default["id"]
    fresh(target, "private default")
    confirm("use", key, target)
    fresh(target, "opted in", personal)
    fresh(source, "excluded from default")
    run("switch", target, "--capture", "--apply", cwd=other)
    fresh(target, "other checkout without opt-in", cwd=other)
    confirm("use", key, target, exception, cwd=other)
    fresh(target, "checkout exception", exception, cwd=other)
    if not before or portable() != before:
        raise RuntimeError("Using a personal default changed portable dotfiles")
    confirm("off", key, cwd=other)
    fresh(target, "checkout default off", cwd=other)
    run("switch", target, "--capture", "--apply")
    fresh(target, "original checkout still opted in", personal)
    if portable() != before:
        raise RuntimeError("Turning off a personal default changed portable dotfiles")
    print(target, "verified private defaults, checkout exceptions and opt-out", flush=True)


def native_topic(options, base):
    repo, env, run = setup(options, base, "existing")
    key = re.sub("[^A-Za-z0-9]", "-", str(repo))
    topics = repo.parent / ".claude/projects" / key / "memory"
    topics.mkdir(parents=True)
    decision = "Migrations use " + secrets.token_hex(6)
    (topics / "MEMORY.md").write_text("[Migration plan](plan.md)")
    (topics / "plan.md").write_text(decision)
    run("settings", "set", "providers", "claude,codex")
    if json.loads(run("sync", "--json"))["claude_topics"] != 1:
        raise RuntimeError("Expected one Claude auto-memory topic")
    run("memory", "add", "Migrations for personal use")
    run("memory", "add", "--project", "other", "Migrations for another project")
    run("switch", "codex", "--with-memory", "--apply")
    found = invoke(options.codex, "codex", env, repo, decision, False)
    if (len(found["notes"]) != 1 or found["notes"][0]["source"] != "claude"
            or found["notes"][0]["text"] != decision):
        raise RuntimeError("Expected only the matching Claude project topic")
    if (repo / "AGENTS.md").exists() or (topics / "plan.md").read_text() != decision:
        raise RuntimeError("Unexpected provider file change")
    print("Codex recalled an existing Claude auto-memory topic in isolation", flush=True)


def vault_recall(options, base):
    repo, env, run = setup(options, base, "vault")
    folder = repo.parent / "Hill notes" / "Work" / "Decisions"
    folder.mkdir(parents=True)
    decision = "Migrations use " + secrets.token_hex(6)
    raw = "---\naliases: [private]\n---\n" + decision
    note = folder / "Plan.md"
    note.write_text(raw)
    (folder / "Other.md").write_text("Migrations for another project")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    run("vault", "connect", str(folder), "--note", note.name, "--here", "--agents", "--apply")
    for tool in ("claude", "codex"):
        run("switch", tool, "--with-memory", "--apply")
        found = invoke(getattr(options, tool), tool, env, repo, decision, False)
        if (len(found["notes"]) != 1 or found["notes"][0]["source"] != "obsidian"
                or found["notes"][0]["text"] != decision):
            raise RuntimeError(f"{tool} did not recall just the approved vault body")
    run("vault", "disconnect", "--apply")
    if invoke(options.codex, "codex", env, repo, decision, False)["notes"] or note.read_text() != raw:
        raise RuntimeError("Vault was modified or still searchable after disconnect")
    print("Claude and Codex recalled only the selected Obsidian decision", flush=True)


def handoff(options, source, target, base):
    repo, env, run = setup(options, base, "handoff")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    for tool in (source, target):
        run("switch", tool, "--with-memory", "--apply")
    text = "Next migration " + secrets.token_hex(6)
    skill = {"claude": "/cairn", "codex": "$cairn"}
    save = f"cairn agent wrap-up -- 0 '{text}'"
    calls = requests(getattr(options, source), source, env, repo, skill[source] + " wrap-up",
                     save, save=True, verb="wrap-up")
    if len(calls) < 2 or tool_result(source, calls[1])["status"] != "saved":
        raise RuntimeError(f"{source} did not save the handoff")
    calls = requests(getattr(options, target), target, env, repo, skill[target] + " resume",
                     "cairn agent handoff", verb="handoff")
    if (len(calls) < 2 or text in json.dumps(calls[0])
            or tool_result(target, calls[1]).get("text") != text):
        raise RuntimeError(f"{target} did not retrieve just the saved handoff on request")
    run("agent", "clear-handoff", "1")
    if "text" in json.loads(run("agent", "handoff")):
        raise RuntimeError("Cleared handoff still visible")
    print(source, "handed off to", target, "and cleared the private summary", flush=True)


def exercise(options, source, target, base):
    decision = "Migrations use " + secrets.token_hex(6)

    repo, env, run = setup(options, base, "first")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    run("switch", source, "--with-memory", "--apply")
    saved = invoke(getattr(options, source), source, env, repo, decision, True)
    if saved["status"] != "saved" or len(saved["notes"]) != 1:
        raise RuntimeError(f"{source} did not save the fixture")
    print(source, "saved a private project decision", flush=True)
    note_id = saved["notes"][0]["id"]
    run("memory", "push", note_id)
    repo, env, run = setup(options, base, "second")
    shutil.copytree(base / "first/.cairn", repo.parent / ".cairn")
    shutil.rmtree(base / "first")
    run("sync")
    run("switch", target, "--project", saved["project"], "--with-memory", "--apply")
    found = invoke(getattr(options, target), target, env, repo, decision, False)
    if (found["project"] != saved["project"] or len(found["notes"]) != 1
            or found["notes"][0]["id"] != note_id or found["notes"][0]["text"] != decision):
        raise RuntimeError(f"{target} failed to recall the restored decision")
    print(target, "recalled the exact decision after a clean restore", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cairn", type=Path, default=Path("bin/cairn"))
    parser.add_argument("--claude", type=Path, required=True)
    parser.add_argument("--codex", type=Path, required=True)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--discovery-only", action="store_true", help="Inspect skill discovery without tool calls")
    mode.add_argument("--preferences-only", action="store_true", help="Check fresh sessions with project hooks")
    options = parser.parse_args()
    for name in ("cairn", "claude", "codex"):
        setattr(options, name, getattr(options, name).resolve(strict=True))
    directions = [("claude", "codex"), ("codex", "claude")]
    if not options.preferences_only:
        with tempfile.TemporaryDirectory() as tmp:
            discovery(options, Path(tmp).resolve())
    if not options.discovery_only:
        for source, target in directions:
            with tempfile.TemporaryDirectory() as tmp:
                preferences(options, source, target, Path(tmp).resolve())
    if not (options.discovery_only or options.preferences_only):
        with tempfile.TemporaryDirectory() as tmp:
            native_topic(options, Path(tmp).resolve())
        with tempfile.TemporaryDirectory() as tmp:
            vault_recall(options, Path(tmp).resolve())
        for source, target in directions:
            with tempfile.TemporaryDirectory() as tmp:
                exercise(options, source, target, Path(tmp).resolve())
            with tempfile.TemporaryDirectory() as tmp:
                handoff(options, source, target, Path(tmp).resolve())
