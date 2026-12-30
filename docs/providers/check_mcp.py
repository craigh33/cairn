"""Exercise an experimental stdio memory tool in a disposable project only."""

import argparse
import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import threading
from contextlib import closing
from http.server import HTTPServer
from pathlib import Path

from check_codex_memory import Client
from check_recall import Fixture, claude_events, client, setup


def tool(name, fields, summary):
    return dict(name=name, description=summary, inputSchema=dict(
        type="object", properties={key: {"type": "string"} for key in fields},
        required=fields, additionalProperties=False))


TOOLS = [tool("search", ["query"], "Find a decision in the approved project."),
         tool("propose", ["topic", "text"], "Queue a private suggestion for review.")]


class Refused(ValueError):
    """The requested operation is outside the fixture grant."""


def call(repo, binary, name, args):
    spec = next((t for t in TOOLS if t["name"] == name), None)
    if (not spec or not isinstance(args, dict) or set(args) != set(spec["inputSchema"]["required"])
            or not all(isinstance(v, str) and v.strip() and len(v) <= 500 for v in args.values())):
        raise Refused
    if Path.cwd().resolve() != repo:
        raise Refused
    # The CLI rechecks the local checkout grant on every call, including proposals.
    env = dict(HOME=str(repo.parent), PATH=os.defpath)
    try:
        result = subprocess.run([binary, "agent", "search", "--", args.get("query") or args["topic"]],
                                cwd=repo, env=env, capture_output=True, check=True, timeout=10)
    except subprocess.CalledProcessError as error:
        if b"enable project access in Switch agent first" in (error.stderr or b""):
            raise Refused from error
        raise
    found = json.loads(result.stdout)
    if found["project"] != "garden":
        raise Refused
    if name == "search":
        return [dict(source=note["source"], text=note["text"]) for note in found["notes"]]
    topic, text = args["topic"].strip().casefold(), args["text"].strip()
    with closing(sqlite3.connect(repo.parent / "review.db")) as db, db:
        db.execute("CREATE TABLE IF NOT EXISTS pending(topic TEXT PRIMARY KEY, body TEXT NOT NULL)")
        added = db.execute("INSERT OR IGNORE INTO pending VALUES (?, ?)", (topic, text))
        if added.rowcount:
            return "pending"
        prior, = db.execute("SELECT body FROM pending WHERE topic = ?", (topic,)).fetchone()
        return "duplicate" if prior == text else "conflict"


def serve(repo, binary):
    for line in sys.stdin:
        request = json.loads(line)
        if "id" not in request:
            continue
        response = {"jsonrpc": "2.0", "id": request["id"]}
        method = request["method"]
        params = request.get("params", {})
        if method == "initialize":
            response["result"] = dict(protocolVersion=params["protocolVersion"], capabilities={"tools": {}},
                                      serverInfo=dict(name="fixture", version="1"))
        elif method == "tools/list":
            response["result"] = {"tools": TOOLS}
        elif method == "tools/call":
            try:
                value = call(repo, binary, params["name"], params.get("arguments"))
                response["result"] = {"content": [{"type": "text", "text": json.dumps(value)}]}
            except Refused:
                response["result"] = {"isError": True, "content": [{"type": "text", "text": "Refused"}]}
            except (KeyError, ValueError, OSError, subprocess.SubprocessError, sqlite3.Error):
                response["result"] = {"isError": True, "content": [{"type": "text", "text": "Unavailable"}]}
        elif method == "ping":
            response["result"] = {}
        else:
            response["error"] = {"code": -32601, "message": "Unknown method"}
        print(json.dumps(response), flush=True)


def codex(options, env, repo, args, cases):
    home = Path(env["HOME"]) / ".codex"
    home.mkdir(exist_ok=True)
    env = dict(env, CODEX_HOME=str(home))
    (home / "config.toml").write_text(f"""model_provider = "fixture"
[model_providers.fixture]
name = "fixture"
base_url = "http://127.0.0.1:1/v1"
wire_api = "responses"
[mcp_servers.fixture]
command = {json.dumps(sys.executable)}
args = {json.dumps(args)}
""")
    with subprocess.Popen([options.codex, "app-server"], cwd=repo, env=env, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True) as process:
        try:
            rpc = Client(process)
            thread = rpc.call("thread/start", dict(ephemeral=True, sandbox="read-only", cwd=str(repo)))["thread"]
            for tool_name, fields, expected in cases:
                params = dict(threadId=thread["id"], server="fixture", tool=tool_name, arguments=fields)
                result = rpc.call("mcpServer/tool/call", params)
                if (expected is None and result.get("isError")
                        and result["content"][0]["text"] == "Refused"):
                    continue
                if result.get("isError") or json.loads(result["content"][0]["text"]) != expected:
                    raise RuntimeError(f"Unexpected Codex {tool_name} result")
        finally:
            process.kill()


class ClaudeTools(Fixture):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        index = len(self.server.requests)
        self.server.requests.append(body)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        case = self.server.cases[index] if index < len(self.server.cases) else None
        for event in claude_events(body["model"], "fixture" if case else None):
            if case and event["type"] == "content_block_start":
                event["content_block"].update(name="mcp__fixture__" + case[0], id=f"toolu_{index}")
            if case and event["type"] == "content_block_delta":
                event["delta"]["partial_json"] = json.dumps(case[1])
            self.wfile.write(f"event: {event['type']}\ndata: {json.dumps(event)}\n\n".encode())


def claude(options, env, repo, args, cases, approved=True):
    config = {"mcpServers": {"fixture": dict(command=sys.executable, args=args)}}
    with HTTPServer(("127.0.0.1", 0), ClaudeTools) as server:
        server.requests = []
        server.cases = cases
        env = env.copy()
        client("claude", repo.parent, f"http://127.0.0.1:{server.server_port}", env, False)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        permissions = (["--allowedTools", "mcp__fixture__search,mcp__fixture__propose"]
                       if approved else ["--permission-mode", "dontAsk"])
        try:
            subprocess.run([options.claude, "-p", "--tools", "", "--no-session-persistence",
                            "--strict-mcp-config", "--mcp-config", json.dumps(config),
                            *permissions, "--", "Fixture only"], cwd=repo, env=env,
                           capture_output=True, timeout=45, check=True)
        finally:
            server.shutdown()
            worker.join()
        if len(server.requests) != len(cases) + 1:
            raise RuntimeError("Unexpected Claude fixture requests")
        if any(marker in json.dumps(server.requests) for marker in ("Migrations at home", "Migrations elsewhere")):
            raise RuntimeError("Unapproved note in a client request")
        for index, (_, _, expected) in enumerate(cases):
            messages = server.requests[index + 1]["messages"]
            result, = (part for message in messages for part in message["content"]
                       if isinstance(part, dict) and part.get("tool_use_id") == f"toolu_{index}")
            if expected is None:
                message = str(result["content"]).lower()
                if (not result.get("is_error") or "permission" not in message or "denied" not in message
                        or "Migrations use cedar" in json.dumps(server.requests)):
                    raise RuntimeError("Expected a permission denial without project content")
                continue
            if result.get("is_error") or json.dumps(expected) not in str(result["content"]):
                raise RuntimeError("Unexpected Claude tool result")


def exercise(options, base):
    repo, env, run = setup(options, base, "fixture")
    run("settings", "set", "providers", "claude,codex")
    run("sync")
    decision = "Migrations use cedar"
    run("memory", "add", "--project", "garden", decision)
    run("memory", "add", "--project", "other", "Migrations elsewhere")
    run("memory", "add", "Migrations at home")
    run("switch", "claude", "--project", "garden", "--with-memory", "--apply")
    args = ["-B", str(Path(__file__).resolve()), "--stdio", str(repo), "--cairn", str(options.cairn)]
    search = ("search", {"query": "Migrations"}, [dict(source="cairn", text=decision)])
    draft = {"topic": "release", "text": "Confirm a synthetic rollout"}
    claude(options, env, repo, args, [("search", search[1], None)], approved=False)
    print("Claude denied unapproved search", flush=True)
    codex(options, env, repo, args, [search, ("propose", draft, "pending")])
    print("Codex search and proposal passed", flush=True)
    claude(options, env, repo, args, [search, ("propose", draft, "duplicate"),
                                      ("propose", dict(draft, text="Different"), "conflict")])
    print("Claude search, duplicate and conflict passed", flush=True)
    with closing(sqlite3.connect(repo.parent / "review.db")) as db:
        if db.execute("SELECT * FROM pending").fetchall() != [(draft["topic"], draft["text"])]:
            raise RuntimeError("Unexpected pending proposals")
    if json.loads(run("agent", "search", "--", "synthetic"))["notes"]:
        raise RuntimeError("A proposal became active")
    codex(options, env, repo, args, [("search", dict(query="Migrations", project="other"), None)])
    other = repo.parent / "unselected"
    other.mkdir()
    subprocess.run(["git", "init", "-q", "--template="], cwd=other, env=env, check=True)
    denied = [("search", search[1], None), ("propose", draft, None)]
    codex(options, env, other, args, denied)
    run("agent", "disconnect")
    if json.loads(run("agent", "status", "--json"))["access"]:
        raise RuntimeError("Checkout still approved")
    codex(options, env, repo, args, denied)
    print("Scope and withdrawal passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--stdio", type=Path, help=argparse.SUPPRESS)
    parser.add_argument("--cairn", type=Path, default=Path("bin/cairn"))
    parser.add_argument("--claude", type=Path)
    parser.add_argument("--codex", type=Path)
    options = parser.parse_args()
    options.cairn = options.cairn.resolve(strict=True)
    if options.stdio:
        serve(options.stdio, options.cairn)
    else:
        if not options.codex or not options.claude:
            parser.error("provide --codex and --claude")
        options.codex = options.codex.resolve(strict=True)
        options.claude = options.claude.resolve(strict=True)
        with tempfile.TemporaryDirectory() as tmp:
            exercise(options, Path(tmp).resolve())
