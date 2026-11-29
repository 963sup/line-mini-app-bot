#!/usr/bin/env python3
"""Start Graphify MCP with a Codex-compatible stdio transport.

Graphify 0.9.123's MCP SDK transport does not consume Codex's non-interactive
pipe. Keep Graphify's server and protocol handling, replacing only pipe I/O.
"""

import argparse
import asyncio
import sys
from contextlib import asynccontextmanager

import anyio
import mcp.types as types
from graphify import serve as graphify_serve
from mcp.shared.message import SessionMessage


@asynccontextmanager
async def stdio_server():
    read_writer, read_stream = anyio.create_memory_object_stream(0)
    write_stream, write_reader = anyio.create_memory_object_stream(0)

    async def read_stdin() -> None:
        async with read_writer:
            while line := await asyncio.to_thread(sys.stdin.readline):
                try:
                    message = types.JSONRPCMessage.model_validate_json(line)
                except Exception as exc:
                    await read_writer.send(exc)
                else:
                    await read_writer.send(SessionMessage(message))

    async def write_stdout() -> None:
        async with write_reader:
            async for session_message in write_reader:
                output = session_message.message.model_dump_json(by_alias=True, exclude_none=True)
                sys.stdout.write(output + "\n")
                sys.stdout.flush()

    reader = asyncio.create_task(read_stdin())
    writer = asyncio.create_task(write_stdout())
    try:
        await asyncio.sleep(0)
        yield read_stream, write_stream
    finally:
        reader.cancel()
        writer.cancel()
        await asyncio.gather(reader, writer, return_exceptions=True)


async def run(graph_path: str) -> None:
    server = graphify_serve._build_server(graph_path)
    async with stdio_server() as streams:
        await asyncio.sleep(0)
        await server.run(streams[0], streams[1], server.create_initialization_options())


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("graph_path", nargs="?")
    parser.add_argument("--graph", dest="graph_flag")
    parser.add_argument("--transport", choices=("stdio",), default="stdio")
    args = parser.parse_args()
    graph_path = args.graph_flag or args.graph_path or graphify_serve._default_graph_json()
    if args.transport != "stdio":
        parser.error("this Codex wrapper supports only stdio")
    asyncio.run(run(graph_path))


if __name__ == "__main__":
    main()
