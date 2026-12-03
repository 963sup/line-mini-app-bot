# /// script
# requires-python = ">=3.11"
# dependencies = ["mcp==2.3.0"]
# ///
"""Exercise the project MCP launch configuration using the official MCP client."""
import argparse
import asyncio
from pathlib import Path
import tomllib

from mcp import Client, StdioServerParameters, types

ROOT = Path(__file__).resolve().parents[2]
TOOLS = ROOT / ".cache/codex-mcp"
MINIAPP = ROOT / "frontend/miniapp"
SYMBOL = "SyncLINENavigation"
DEFINITION = "backend/internal/bootstrap/line_navigation.go"

REQUIRED = {
    "gopls": {"go_workspace", "go_search", "go_symbol_references", "go_diagnostics"},
    "graphify": {"query_graph"},
    "repomix": {"pack_codebase", "grep_repomix_output", "read_repomix_output"},
    "shadcn": {"get_project_registries", "search_items_in_registries", "view_items_in_registries", "get_add_command_for_items"},
    "next-devtools": {"nextjs_index", "nextjs_call"},
}


async def call(client, name, arguments, expected=None):
    result = await client.call_tool(name, arguments)
    text = "\n".join(part.text for part in result.content if part.type == "text")
    if result.is_error or (expected and expected not in text):
        raise RuntimeError(f"{name} failed to confirm {expected!r}: {text[:1200]}")
    return result.structured_content


async def verify(name, params):
    async def roots(_context):
        return types.ListRootsResult(roots=[types.Root(uri=Path(params.cwd).as_uri())])

    async with asyncio.timeout(180), Client(params, list_roots_callback=roots) as client:
        page = await client.list_tools()
        names = {tool.name for tool in page.tools}
        while page.next_cursor:
            page = await client.list_tools(cursor=page.next_cursor)
            names.update(tool.name for tool in page.tools)
        missing = REQUIRED[name] - names
        if missing:
            raise RuntimeError(f"{name}: missing tools {sorted(missing)}")
        if name == "graphify":
            await call(client, "query_graph", {"question": SYMBOL}, DEFINITION)
        elif name == "gopls":
            await call(client, "go_workspace", {}, "backend/go.mod")
            await call(client, "go_search", {"query": SYMBOL}, "line_navigation.go")
        elif name == "repomix":
            if "pack_remote_repository" in names:
                raise RuntimeError("Repomix started outside sandbox mode")
            packed = await call(client, "pack_codebase", {
                "directory": ".", "includePatterns": f"backend/main.go,{DEFINITION}",
            })
            if packed["totalFiles"] != 2:
                raise RuntimeError(f"Unexpected pack size: {packed['totalFiles']}")
            found = await call(client, "grep_repomix_output", {
                "outputId": packed["outputId"], "pattern": SYMBOL,
            })
            lines = "\n".join(found["formattedOutput"])
            if f"bootstrap.{SYMBOL}(" not in lines or f"func {SYMBOL}(" not in lines:
                raise RuntimeError(f"Missing caller or definition: {lines}")
        print(f"{name}: verified ({len(names)} tools)", flush=True)


async def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--analysis-only", action="store_true")
    args = parser.parse_args()
    config = tomllib.loads((ROOT / ".codex/config.toml").read_text())
    for name in ("graphify", "repomix", "gopls"):
        await verify(name, StdioServerParameters(**config["mcp_servers"][name], cwd=ROOT))
    if not args.analysis_only:
        for name, command in [("shadcn", ["shadcn/bin/shadcn", "mcp"]),
                              ("next-devtools", ["next-devtools-mcp/bin/next-devtools-mcp"])]:
            await verify(name, StdioServerParameters(
                command=str(ROOT / "scripts/tooling/node.sh"),
                args=["node", str(TOOLS / command[0]), *command[1:]], cwd=MINIAPP,
            ))


if __name__ == "__main__":
    asyncio.run(main())
