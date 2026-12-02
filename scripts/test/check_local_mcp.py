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


REQUIRED_TOOLS = {
    "gopls": {"go_workspace", "go_search", "go_symbol_references", "go_diagnostics"},
    "graphify": {"query_graph"},
    "repomix": {"pack_codebase", "read_repomix_output"},
    "shadcn": {"get_project_registries", "search_items_in_registries", "view_items_in_registries", "get_add_command_for_items"},
    "next-devtools": {"nextjs_index", "nextjs_call"},
}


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
            names = set()
            cursors = set()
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
                              "result": {"roots": [{"uri": cwd.as_uri()}]}})
                    elif message.get("id") == 1:
                        server = message["result"]["serverInfo"]
                        send({"jsonrpc": "2.0", "method": "notifications/initialized"})
                        send({"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
                    elif message.get("id") == 2:
                        page = message["result"]
                        names.update(tool["name"] for tool in page["tools"])
                        cursor = page.get("nextCursor")
                        if cursor:
                            if cursor in cursors:
                                raise RuntimeError(f"{name}: repeated tool-list cursor")
                            cursors.add(cursor)
                            send({"jsonrpc": "2.0", "id": 2, "method": "tools/list",
                                  "params": {"cursor": cursor}})
                            continue
                        missing = REQUIRED_TOOLS[name] - names
                        if missing:
                            raise RuntimeError(f"{name}: missing documented tools {sorted(missing)}")
                        print(f"{name}: {server['version']} " + ", ".join(sorted(names)), flush=True)
                        return
                if time.monotonic() >= deadline:
                    break
            raise RuntimeError(f"{name}: incomplete initialization or tool discovery")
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
