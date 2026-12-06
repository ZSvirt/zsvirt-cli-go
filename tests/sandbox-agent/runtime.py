"""Run an installed CLI/Skill with an external Codex process and a scoped loopback gateway.

This harness forwards only the fixture's approved tenant actions. It injects the
real tenant credential on the gateway side and passes a synthetic token to the
agent. Raw runs belong in a gitignored test directory.
"""
from contextlib import contextmanager
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import parse_qs, urlsplit
import json
import os
import subprocess
import time

BASE = "/api/v1alpha1/sandboxes"
FILES = {"input.csv", "sum.py", "result.txt"}
FIXTURE_TOKEN = "synthetic-agent-acceptance"


class DropResponse(Exception):
    """Fault fixture closed the connection after admitting the request."""


class TenantGateway:
    def __init__(self, tunnel_port, token, template, reference):
        self.tunnel_port = tunnel_port
        self.token = token
        self.template = template
        self.reference = reference
        self.sandbox_id = None
        self.executions = set()
        self.mode = "new"
        self.trace = []

    def permits(self, verb, path, query, body):
        if path == BASE:
            if self.mode == "new" and verb == "POST" and self.sandbox_id is None:
                content = json.loads(body)
                return (content.get("templateVersion") == self.template
                        and content.get("reference") == self.reference
                        and 60 <= content.get("ttlSeconds", 900) <= 900)
            return verb == "GET" and parse_qs(query).get("reference") == [self.reference]
        prefix = f"{BASE}/{self.sandbox_id}"
        if not self.sandbox_id or not (path == prefix or path.startswith(prefix + "/")):
            return False
        route = path.removeprefix(prefix)
        if verb == "GET":
            if route in ("", "/connect"):
                return True
            if route.startswith("/files/"):
                return route.removeprefix("/files/") in FILES
            parts = route.split("/")
            return (len(parts) in (3, 4) and parts[1] == "executions"
                    and parts[2] in self.executions and (len(parts) == 3 or parts[3] == "events"))
        if self.mode == "cleanup":
            return verb == "DELETE" and route == ""
        if self.mode not in ("new", "repair"):
            return False
        if verb == "PUT":
            return route.startswith("/files/") and route.removeprefix("/files/") in FILES and len(body) < 4096
        if verb == "POST" and route == "/executions":
            return json.loads(body).get("argv") == ["python3", "sum.py"]
        return False

    def forwarded(self, verb, path, query, body, headers):
        conn = HTTPConnection("127.0.0.1", self.tunnel_port, timeout=65)
        try:
            h = {"Authorization": "Bearer " + self.token}
            for name in ("Accept", "Content-Type", "Idempotency-Key", "X-Content-SHA256", "Last-Event-ID"):
                if headers.get(name):
                    h[name] = headers[name]
            conn.request(verb, path + (f"?{query}" if query else ""), body=body or None, headers=h)
            res = conn.getresponse()
            data = res.read((8 << 20) + 1)
            if len(data) > 8 << 20:
                raise ValueError("fixture response exceeded gateway limit")
            if verb == "POST" and res.status in (200, 202):
                if path == BASE:
                    self.sandbox_id = json.loads(data)["sandboxId"]
                elif path.endswith("/executions"):
                    self.executions.add(json.loads(data)["executionId"])
            return (res.status,
                    {name: res.headers[name] for name in ("Content-Type", "X-Content-SHA256", "X-Execution-ID")
                     if res.headers[name]}, data)
        finally:
            conn.close()


@contextmanager
def gateway(service):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def fixture_body(self):
            if self.headers.get("Transfer-Encoding") == "chunked":
                data = bytearray()
                while True:
                    line = self.rfile.readline(128)
                    n = int(line.split(b";", 1)[0].strip(), 16)
                    if n == 0:
                        if self.rfile.readline(128) != b"\r\n":
                            raise ValueError("unexpected chunk trailer")
                        return bytes(data)
                    if n + len(data) > 8192:
                        raise ValueError("fixture request too large")
                    data += self.rfile.read(n)
                    if self.rfile.read(2) != b"\r\n":
                        raise ValueError("malformed chunk")
            size = int(self.headers.get("Content-Length", "0"))
            if size < 0 or size > 8192:
                raise ValueError("fixture request too large")
            return self.rfile.read(size)

        def process(self):
            request = urlsplit(self.path)
            verb = self.command
            if self.headers.get("Authorization") != "Bearer " + FIXTURE_TOKEN:
                self.send_error(403)
                return
            try:
                body = self.fixture_body()
            except ValueError:
                self.send_error(400)
                return
            row = {"method": verb, "path": request.path, "query": request.query,
                   "key": self.headers.get("Idempotency-Key"), "cursor": self.headers.get("Last-Event-ID")}
            service.trace.append(row)
            try:
                if not service.permits(verb, request.path, request.query, body):
                    row["blocked"] = True
                    response = (403, {"Content-Type": "application/json"}, b'{"error":"FORBIDDEN"}')
                else:
                    response = service.forwarded(verb, request.path, request.query, body, self.headers)
                code, headers, data = response
            except DropResponse:
                row["droppedResponse"] = True
                self.close_connection = True
                return
            except (ValueError, OSError):
                code, headers, data = 503, {"Content-Type": "application/json"}, b'{"error":"GUEST_UNAVAILABLE"}'
            row["status"] = code
            self.send_response(code)
            for key, value in headers.items():
                self.send_header(key, value)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        do_GET = do_POST = do_PUT = do_DELETE = process

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


def run_agent(binary, project, prompt, endpoint, installer=None):
    """Return final agent text and the untouched structured event log."""
    project.mkdir()
    binary = Path(binary).resolve()
    installer = Path(installer).resolve() if installer else binary
    subprocess.run([installer, "skill", "install", "--agent", "codex", "--scope", "project",
                    "--project", project, "--name", "zsvirt-sandbox"], check=True, capture_output=True)
    subprocess.run([installer, "skill", "install", "--agent", "codex", "--scope", "project",
                    "--project", project], check=True, capture_output=True)
    env = {key: value for key, value in os.environ.items() if not key.startswith("ZSVIRT_")}
    env.update(PATH=str(binary.parent) + os.pathsep + env["PATH"],
               ZSVIRT_SANDBOX_ENDPOINT=endpoint, ZSVIRT_SANDBOX_TOKEN=FIXTURE_TOKEN)
    begin = time.monotonic()
    with (project / "events.jsonl").open("w") as events, (project / "stderr.log").open("w") as stderr:
        process = subprocess.run(
            ["codex", "exec", "--skip-git-repo-check", "--ephemeral", "--json",
             "--sandbox", "workspace-write", "-c", "sandbox_workspace_write.network_access=true",
             "-C", project, "-"],
            input=prompt, text=True, env=env, stdout=events, stderr=stderr, timeout=260,
        )
    records = [json.loads(line) for line in (project / "events.jsonl").read_text().splitlines() if line]
    messages = [x["item"].get("text", "") for x in records if x.get("type") == "item.completed"
                and x.get("item", {}).get("type") == "agent_message"]
    if process.returncode or not messages:
        raise RuntimeError(f"External Agent session failed, see {project.name}")
    return {"response": messages[-1], "seconds": round(time.monotonic() - begin, 2),
            "completed": any(row.get("type") == "turn.completed" for row in records)}
