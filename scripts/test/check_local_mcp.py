"""Check local MCP initialization after installing the workspace tools."""

import json
import os
from pathlib import Path
import select
import subprocess
import time


ROOT = Path(__file__).resolve().parents[2]
CACHE = ROOT / ".cache"
TOOLS = CACHE / "codex-mcp"
NODE = ROOT / "scripts/tooling/node.sh"
MINIAPP = ROOT / "frontend/miniapp"


def check(name, command, cwd=ROOT, env=None):
    with subprocess.Popen(
        command, cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE
    ) as process:
        def send(message):
            process.stdin.write((json.dumps(message) + "\n").encode())
            process.stdin.flush()

        try:
            send({
                "jsonrpc": "2.0", "id": 1, "method": "initialize",
                "params": {
                    "protocolVersion": "2025-06-18",
                    "capabilities": {"roots": {"listChanged": False}},
                    "clientInfo": {"name": "workspace-check", "version": "1"},
                },
            })
            deadline = time.monotonic() + 30
            buffer = b""
            while select.select([process.stdout], [], [], max(0, deadline - time.monotonic()))[0]:
                chunk = os.read(process.stdout.fileno(), 65536)
                if not chunk:
                    break
                buffer += chunk
                while b"\n" in buffer:
                    line, buffer = buffer.split(b"\n", 1)
                    message = json.loads(line)
                    if message.get("method") == "roots/list":
                        send({"jsonrpc": "2.0", "id": message["id"],
                              "result": {"roots": [{"uri": ROOT.as_uri()}]}})
                    elif message.get("id") == 1:
                        server = message["result"]["serverInfo"]
                        print(f"{name}: {server['name']} {server['version']}", flush=True)
                        return
                if time.monotonic() >= deadline:
                    break
            raise RuntimeError(f"{name}: no initialize response")
        finally:
            process.stdin.close()
            try:
                process.wait(timeout=2)
            except subprocess.TimeoutExpired:
                process.kill()


def main():
    go_bin = TOOLS / "gopls/bin"
    check("gopls", [go_bin / "gopls", "mcp"], env={
        **os.environ, "PATH": f"{go_bin}:{os.environ['PATH']}",
        "GOTOOLCHAIN": "local", "GOCACHE": str(CACHE / "go-build"),
        "GOMODCACHE": str(CACHE / "go-mod"), "GOPATH": str(CACHE / "gopath"),
    })
    graphify_mcp = TOOLS / "graphify/bin/graphify-mcp"
    with graphify_mcp.open() as entrypoint:
        graphify_python = entrypoint.readline().strip().removeprefix("#!")
    check("graphify", [graphify_python, ROOT / "scripts/tooling/graphify_mcp.py",
                       "--graph", ROOT / "graphify-out/graph.json"])
    check("repomix", [NODE, "node", TOOLS / "repomix/bin/repomix", "--mcp", "--sandbox", ROOT])
    check("shadcn", [NODE, "node", TOOLS / "shadcn/bin/shadcn", "mcp"], MINIAPP)
    check("next-devtools", [NODE, "node", TOOLS / "next-devtools-mcp/bin/next-devtools-mcp"], MINIAPP)


if __name__ == "__main__":
    main()
