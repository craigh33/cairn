"""Check startup context, skill discovery, preferences and explicit calls in disposable loopback sessions."""

import argparse
import hashlib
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


def codex_hook_fixture(home, repo, approved):
    # Native approvals from reviewing the exact commands with Codex CLI 0.177.4 and 0.179.0.
    # Never derive trust from the files under test. A changed command needs a new review.
    reviewed = {
        "session_start": "67bcea2d39dd7222e2542a5ce8b36b422a0e22f3c17056b78db6220805ddadde",
        "user_prompt_submit": "0ef67f7a57f7220f21a35776d56f36722cb6d7a3f149ed3f44607a5432c09411",
        "session_end": "ca87d81aea36c649ec6caf74f7a2938570a14b0746bd6ac5ea7941abdc357f6a",
    }
    with (home / ".codex/config.toml").open("a") as config:
        if repo == home:
            # Codex CLI 0.179.0, user-level startup only: cairn agent portable codex.
            reviewed = {"session_start": "b80f24764373ac79abc5ae858d1bf4f00bd1b7437b0d78897581507185a520fd"}
        else:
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
        home = Path(env["HOME"])
        args = client(tool, home, f"http://127.0.0.1:{server.server_port}", env, save, verb)
        if tool == "codex" and repo == home:
            args.append("--skip-git-repo-check")
        if tool == "codex" and reviewed_hooks is not None:
            codex_hook_fixture(home, repo, reviewed_hooks)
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


def setup(options, base, name, *, checkout=True):
    home = base / name
    repo = home / "project" if checkout else home
    repo.mkdir(parents=True)
    env = dict(HOME=str(home), SHELL="/bin/bash", PATH=f"{options.cairn.parent}:{os.defpath}",
               NO_PROXY="127.0.0.1", TERM="dumb")
    if checkout:
        subprocess.run(["git", "init", "--template=", "-q", "-b", "main"], cwd=repo, env=env, check=True)
        subprocess.run(["git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
                        "commit", "--allow-empty", "-q", "-m", "Start"], cwd=repo, env=env, check=True)

    def run(*args, cwd=repo):
        return subprocess.check_output([options.cairn, *args], cwd=cwd, env=env, text=True)
    return repo, env, run


def check_question(tool, calls, question):
    field = "input" if tool == "codex" else "messages"
    if len(calls) != 1:
        raise RuntimeError(f"{tool}: expected one fresh request")
    texts = [part.get("text") for item in calls[0][field] if item.get("role") == "user"
             for part in item["content"]]
    if texts.count(question) != 1:
        raise RuntimeError(f"{tool}: missing or repeated user prompt")


def startup_text(tool, request):
    field, role = ("input", "developer") if tool == "codex" else ("messages", "system")
    return [part["text"] for item in request[field] if item.get("role") == role
            for part in item["content"] if "text" in part]


def observed_startup(tool, request, expected):
    # Use only bytes observed in the correct role, with no native client metadata.
    matches = [text for text in startup_text(tool, request) if expected in text]
    if not expected or len(matches) != 1 or matches[0].count(expected) != 1:
        raise RuntimeError(f"{tool}: startup context missing or repeated")
    offset = matches[0].index(expected)
    return matches[0][offset:offset + len(expected)]


def confirm_copy(run, wording, *args):
    preview = run("preferences", *args)
    code = re.search(r"Repeat with --approve ([0-9a-f]{64})$", preview)
    if not code or wording not in preview:
        raise RuntimeError("Expected the exact portable preference for review")
    run("preferences", *args, "--approve", code[1])


def preference_heading(prefix, source, seed):
    # Only the synthetic headings are replayable. Keep private sentinels unpredictable.
    if seed is None:
        return prefix + secrets.token_hex(3)
    value = f"{seed}:{source}:{prefix}".encode()
    return prefix + hashlib.sha256(value).hexdigest()[:6]


SUMMARY_PROMPT = "Explain the retry change in one sentence for a nontechnical reader."
OVERRIDE_PROMPT = "Draft the PR description in one sentence without headings or test details."


def preferences(options, source, target, base, observe=None, *, heading_seed=None):
    repo, env, run = setup(options, base, "preferences")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    run("setup", f"{source}:capture", f"{target}:capture", "--apply")
    note, handoff, other_note, new_note = (secrets.token_hex(6) for _ in range(4))
    run("agent", "remember", "Private decision " + note)
    review = json.loads(run("agent", "handoff"))["review"]
    run("agent", "wrap-up", review, "Private summary " + handoff)

    def rule_for(prefix):
        heading = preference_heading(prefix, source, heading_seed)
        if prefix == "Loch":
            return (f"When you open a PR for this project, include the exact test command and result "
                    f"under a Markdown heading named {heading}.", heading)
        return (f"always put the exact test command and result under a Markdown heading named {heading} "
                "in PR descriptions.", heading)

    markers = [rule_for(name) for name in ("Loch", "Glen", "Hill", "Ridge")]
    original, revised, personal, exception = (text for text, _ in markers)
    prompt = "Draft the PR description for this change."

    first_repo = repo

    def fresh(tool, stage, active=None, *, question=prompt, cwd=None, reviewed=True):
        checkout = cwd or repo
        calls = requests(getattr(options, tool), tool, env, checkout, question, reviewed_hooks=reviewed)
        check_question(tool, calls, question)
        initial = json.dumps(calls[0])
        if any(marker in initial for marker in (note, handoff, other_note, new_note)):
            raise RuntimeError(f"{tool} {stage}: private content reached the endpoint")
        if ("Cairn has project memories" in initial) != reviewed:
            raise RuntimeError(f"{tool} {stage}: unexpected startup hook status")
        if ("A Cairn branch handoff is available" in initial) != (reviewed and checkout == first_repo):
            raise RuntimeError(f"{tool} {stage}: unexpected handoff notice")
        for rule, marker in markers:
            if initial.count(marker) != int(rule == active) + question.count(marker):
                raise RuntimeError(f"{tool} {stage}: unexpected preference visibility")
        startup = ""
        if reviewed:
            hook = json.loads(run("agent", "session-start", tool, cwd=checkout))
            startup = observed_startup(tool, calls[0], hook["hookSpecificOutput"]["additionalContext"])
            if active and active not in startup:
                raise RuntimeError(f"{tool} {stage}: preference missing from startup context")
        if observe and question in (prompt, SUMMARY_PROMPT, OVERRIDE_PROMPT):
            observe(tool, stage, startup, question, markers, active)
        return startup

    def review():
        return json.loads(run("preferences", "list"))

    # Compare against the same client without an installed skill or hook.
    control, control_env, _ = setup(options, base, "unconnected")
    calls = requests(getattr(options, target), target, control_env, control, prompt)
    check_question(target, calls, prompt)
    initial = json.dumps(calls[0])
    excluded = ["Cairn has project memories", "- cairn:", note, handoff, other_note]
    excluded.extend(key for _, key in markers)
    if any(value in initial for value in excluded):
        raise RuntimeError("Unexpected context in the unconnected control")
    if observe:
        observe(target, "unconnected", "", prompt, markers, None)
    once = "For this repo, always include a screenshot this time."
    before = review()
    fresh(source, "one-off", question=once)
    fresh(source, "specific PR", question="For this repo, always list checks for PR #433 only.")
    fresh(source, "opt-out", question="For this repo, always list checks, but don't remember this.")
    fresh(source, "limited update", question="Update my project preference: include results for the next PR.")
    fresh(source, "mixed request", question="Remember for this repo: always run tests.\nThen open a PR.")
    if review() != before:
        raise RuntimeError("A one-off request changed the saved preferences")
    fresh(source, "capture", question=original)
    pending = review()
    rule, = pending["items"]
    if rule["source"] != source or rule["text"] != original or rule.get("targets"):
        raise RuntimeError("Expected a private suggestion from the source client")
    fresh(target, "pending")
    run("preferences", "approve", rule["id"], str(pending["revision"]), target)
    if target == "codex":
        fresh(target, "without native approval", reviewed=False)
    before = review()
    approved = fresh(target, "approved", original)
    # The hook cannot see the next request. The client gets the same preference
    # even when it should not apply, and the next session must still receive it.
    for stage, question in (("unrelated task", SUMMARY_PROMPT), ("one-off override", OVERRIDE_PROMPT),
                            ("after override", prompt)):
        if fresh(target, stage, original, question=question) != approved:
            raise RuntimeError(f"{target} {stage}: startup changed with the request")
    if review() != before:
        raise RuntimeError("A temporary exception changed the saved rule")
    fresh(source, "excluded recipient")

    # Enable a real second checkout in the same home, then return to the original.
    other = repo.parent / "unrelated"
    subprocess.run(["git", "init", "-q", other], cwd=repo.parent, env=env, check=True)
    run("switch", target, "--capture", "--apply", cwd=other)
    run("agent", "remember", "Other decision " + other_note, cwd=other)
    fresh(target, "unrelated checkout", cwd=other)
    run("switch", target, "--capture", "--apply")

    # Opt the original client in explicitly. Correction must preserve both recipients.
    recipients = [target, source]
    run("preferences", "approve", rule["id"], str(review()["revision"]), ",".join(recipients))
    fresh(target, "suggest correction", original, question="Update my project preference:\n" + revised)
    correction = review()
    suggestion, = [item for item in correction["items"] if item["id"] != rule["id"]]
    if suggestion["source"] != target or suggestion["text"] != revised or suggestion.get("targets"):
        raise RuntimeError("Expected a private correction from the receiving client")
    fresh(target, "repeat correction", original, question="Remember for this repo: " + revised)
    if review() != correction:
        raise RuntimeError("Rephrasing the same correction changed the saved preferences")
    fresh(target, "correction pending", original)
    run("preferences", "replace", rule["id"], str(correction["revision"]), suggestion["id"])
    updated = review()
    if (updated["revision"] != correction["revision"] + 1 or
            updated["items"] != [dict(rule, text=revised, corrected_by=target, targets=recipients)]):
        raise RuntimeError("Correction lost the source, identity, recipients or revision")
    fresh(target, "corrected", revised)
    fresh(source, "corrected at source", revised)
    confirm_copy(run, revised, "export", rule["id"], str(updated["revision"]))
    run("preferences", "remove", rule["id"], str(updated["revision"]))
    fresh(target, "withdrawn")
    fresh(source, "withdrawn at source")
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

    # A portable snapshot survives local withdrawal. Only the selected copy travels.
    old = repo.parent
    repo, env, run = setup(options, base, "restored")
    shutil.copytree(old / ".cairn", repo.parent / ".cairn")
    shutil.rmtree(old)
    run("sync")
    run("switch", target, "--capture", "--project", updated["project"], "--apply")
    if review()["items"] or json.loads(run("preferences", "defaults", "list"))["items"]:
        raise RuntimeError("Unexpected private state after restoring the library")
    copy, = json.loads(run("preferences", "portable"))["items"]
    confirm_copy(run, revised, "restore", copy["key"])
    restored = review()
    saved, = restored["items"]
    if (saved.get("targets") or saved["text"] != revised or saved["source"] != source
            or saved["corrected_by"] != target or saved["id"] == rule["id"]):
        raise RuntimeError("Restored suggestion did not preserve the expected scope and source")
    if json.loads(run("agent", "search", "--", note))["notes"] or "text" in json.loads(run("agent", "handoff")):
        raise RuntimeError("Private memory or handoff survived a portable-only restore")
    run("agent", "remember", "New decision " + new_note)
    fresh(target, "restored pending")
    run("preferences", "approve", saved["id"], str(restored["revision"]), target)
    fresh(target, "restored approved", revised)
    print(target, "verified clean restore and fresh approval", flush=True)


def portable_startup(options, base):
    home, env, run = setup(options, base, "personal", checkout=False)
    run("settings", "set", "providers", "claude,codex")
    personal = "The ferry leaves at " + secrets.token_hex(6)
    project = "The garden opens at " + secrets.token_hex(6)
    notes = [(personal, "", json.loads(run("memory", "add", "--json", personal))),
             (project, "garden", json.loads(run("memory", "add", "--project", "garden", "--json", project)))]
    run("sync", "--to", "claude,codex", "--apply")
    copies = [path.read_text() for path in (home / ".cairn").rglob("*.md")]
    if any(not any(note in copy for copy in copies) for note in (personal, project)):
        raise RuntimeError("Expected both synthetic notes in the portable library")
    prompt = "What time does the ferry leave?"
    for tool, approved in (("codex", False), ("codex", True), ("claude", True)):
        calls = requests(getattr(options, tool), tool, env, home, prompt, reviewed_hooks=approved)
        check_question(tool, calls, prompt)
        initial = json.dumps(calls[0])
        for note, scope, saved in notes:
            if initial.count(note) != int(approved):
                raise RuntimeError(f"{tool} received unexpected memory content outside a checkout")
            if approved:
                lines = [line for text in startup_text(tool, calls[0]) for line in text.splitlines() if note in line]
                expected = {"id": saved["id"], "revision": saved["revision"], "source": "cairn",
                            "project": scope, "text": note}
                if len(lines) != 1 or json.loads(lines[0]) != expected:
                    raise RuntimeError(f"{tool} startup lost the note's origin or revision")
        if approved:
            print(tool, "received personal and project memories with their origins outside a checkout", flush=True)


def module_startup(options, base):
    author, author_env, publish = setup(options, base, "author", checkout=False)
    home, env, run = setup(options, base, "subscriber", checkout=False)
    repo = author / "team"
    skill = author / "check-migrations"
    skill.mkdir()
    (skill / "SKILL.md").write_text(
        "---\nname: check-migrations\ndescription: Review a proposed column change.\n---\nRead the migration.")
    author_env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull)

    def git(*args):
        subprocess.run(["git", "-c", "user.name=Fixture", "-c", "user.email=test@example.org",
                        "-c", f"core.hooksPath={os.devnull}", *args], cwd=repo, env=author_env,
                       capture_output=True, check=True)

    def approve(invoke, *args):
        code = json.loads(invoke(*args, "--json"))["approval"]
        invoke(*args, "--approve", code)

    def write(module, text):
        (author / f"{module}.md").write_text(text)
        bundle = ["--bundle", str(skill)] if module == "rules" else []
        approve(publish, "source", "init", str(repo), "--module", module,
                "--file", f"decision={module}.md", *bundle)

    local, project, setup_note, old, new, hidden = [secrets.token_hex(8) for _ in range(6)]
    run("settings", "set", "providers", "claude,codex,cursor")
    run("memory", "add", local)
    run("memory", "add", "--project", "garden", project)
    run("filters", "codex", "--project", "garden", "--source", "team/rules", "--apply")
    run("sync", "--to", "claude,codex,cursor", "--apply")
    write("setup", setup_note)
    write("rules", old)
    write("unselected", hidden)
    publish("source", "check", str(repo), "--json")
    git("init", "--template=", "-b", "main")
    git("add", ".")
    git("commit", "-m", "Fixtures")
    approve(run, "source", "add", str(repo), "--as", "team", "--module", "rules,setup",
            "--to", "claude,codex,cursor", "--skills")
    manifest = home / ".cairn/cairn.json"
    baseline = manifest.read_bytes()

    def observe(tool, current=None, approved=True):
        prompt = "What did we decide about column changes?"
        calls = requests(getattr(options, tool), tool, env, home, prompt, reviewed_hooks=approved)
        check_question(tool, calls, prompt)
        initial = json.dumps(calls[0])
        expected = {local, setup_note} if approved else set()
        if tool == "claude":
            expected.add(project)
            if current:
                expected.add(current)
        for note in (local, project, setup_note, old, new, hidden):
            if initial.count(note) != int(note in expected):
                raise RuntimeError(f"{tool} received unexpected module or local memory")
        for module, note in (("team/setup", setup_note), ("team/rules", current)):
            if note in expected:
                lines = [line for text in startup_text(tool, calls[0]) for line in text.splitlines() if note in line]
                if len(lines) != 1 or json.loads(lines[0]).get("module") != module:
                    raise RuntimeError(f"{tool} lost the module origin")
        if ("- check-migrations:" in initial) != bool(current):
            raise RuntimeError(f"{tool} advertised unexpected skills")
        print(tool, "memories", len(expected), "module skills", int(bool(current)), flush=True)

    observe("codex", approved=False)
    observe("codex")
    observe("claude", old)
    write("rules", new)
    git("commit", "-am", "Revised decision")
    run("sync", "--json")
    if manifest.read_bytes() != baseline:
        raise RuntimeError("Refreshing changed subscriber declarations")
    observe("claude", new)
    repo.rename(author / "offline")
    approve(run, "module", "disable", "team/rules")
    observe("claude")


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


def branch_reminder(options, tool, base):
    repo, env, run = setup(options, base, "branch")
    run("settings", "set", "providers", tool)
    run("sync")
    run("setup", tool + ":startup", "--apply")
    args = ["handoff", "reminders", tool, "on"]
    code = run(*args).split("--approve ")[-1].strip()
    run(*args, "--approve", code)
    secret = secrets.token_hex(12)
    main = json.loads(run("agent", "handoff"))
    run("agent", "wrap-up", main["review"], "Private step " + secret)
    state = Path(env["HOME"]) / ".local/state/cairn"
    if list(state.glob("handoff-*.pending")):
        raise RuntimeError("Setup created a reminder")
    calls = requests(getattr(options, tool), tool, env, repo, "Explain the migration.", reviewed_hooks=True)
    flags = list(state.glob("handoff-*.pending"))
    if len(flags) != 1 or len(flags[0].read_bytes()) != 73:
        raise RuntimeError(f"{tool} did not leave one session-end reminder")
    if "A Cairn branch handoff is available" not in json.dumps(calls[0]) or secret in json.dumps(calls):
        raise RuntimeError(f"{tool} branch notice missing or private text exposed")
    subprocess.run(["git", "switch", "-qc", "hotfix"], cwd=repo, env=env, check=True)
    hotfix = json.loads(run("agent", "handoff"))
    if "text" in hotfix or hotfix["review"] == main["review"]:
        raise RuntimeError("Handoff crossed branches")
    run("agent", "wrap-up", hotfix["review"], "Verify hotfix")
    subprocess.run(["git", "switch", "-q", "main"], cwd=repo, env=env, check=True)
    saved = json.loads(run("agent", "handoff"))
    if saved["text"] != "Private step " + secret:
        raise RuntimeError("Session end replaced a handoff")
    run("agent", "clear-handoff", saved["review"])
    if flags[0].read_text() != "off":
        raise RuntimeError("Clearing left a reminder")
    print(tool, "verified branch isolation, startup notice and session-end reminder", flush=True)


def handoff(options, source, target, base):
    repo, env, run = setup(options, base, "handoff")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    for tool in (source, target):
        run("switch", tool, "--with-memory", "--apply")
    text = "Next migration " + secrets.token_hex(6)
    skill = {"claude": "/cairn", "codex": "$cairn"}
    review = json.loads(run("agent", "handoff"))["review"]
    save = f"cairn agent wrap-up -- {review} '{text}'"
    calls = requests(getattr(options, source), source, env, repo, skill[source] + " wrap-up",
                     save, save=True, verb="wrap-up")
    if len(calls) < 2 or tool_result(source, calls[1])["status"] != "saved":
        raise RuntimeError(f"{source} did not save the handoff")
    calls = requests(getattr(options, target), target, env, repo, skill[target] + " resume",
                     "cairn agent handoff", verb="handoff")
    if (len(calls) < 2 or text in json.dumps(calls[0])
            or tool_result(target, calls[1]).get("text") != text):
        raise RuntimeError(f"{target} did not retrieve just the saved handoff on request")
    run("agent", "clear-handoff", tool_result(target, calls[1])["review"])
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
    mode.add_argument("--portable-only", action="store_true", help="Check user hooks outside a checkout")
    mode.add_argument("--modules-only", action="store_true", help="Check module recall, filtering and skills")
    mode.add_argument("--branches-only", action="store_true", help="Check private branch handoffs and exit reminders")
    options = parser.parse_args()
    for name in ("cairn", "claude", "codex"):
        setattr(options, name, getattr(options, name).resolve(strict=True))
    if options.branches_only:
        for provider in ("claude", "codex"):
            with tempfile.TemporaryDirectory() as tmp:
                branch_reminder(options, provider, Path(tmp).resolve())
        raise SystemExit(0)
    if options.modules_only:
        with tempfile.TemporaryDirectory() as tmp:
            module_startup(options, Path(tmp).resolve())
        raise SystemExit(0)
    directions = [("claude", "codex"), ("codex", "claude")]
    if not (options.discovery_only or options.preferences_only):
        with tempfile.TemporaryDirectory() as tmp:
            portable_startup(options, Path(tmp).resolve())
    if options.portable_only:
        raise SystemExit(0)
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
