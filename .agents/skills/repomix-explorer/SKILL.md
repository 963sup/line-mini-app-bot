---
name: repomix-explorer
description: Explore broad source patterns and cross-module integrations with scoped Repomix bundles.
---

# Repomix exploration

Use the [development workflow](../../../docs/workflows/development.md#repomix-來源範圍) to select or reuse a bundle. Inspect its file list and verify conclusions against the working tree. Follow references beyond the selected paths, including ignored or generated consumers, when they affect the result.

For a scoped bundle, use the installed Repomix via `scripts/tooling/node.sh node .cache/codex-mcp/repomix/bin/repomix --include '<paths>' --output '<temporary-output>'`. Rebuild if included source or scope has changed or its freshness is unknown. For an explicitly needed full-repository bundle, run `scripts/tooling/repomix_full.sh` to update `.artifacts/repomix-full.xml`. Check its source SHA, file list, and relevant working-tree changes before reuse. Keep credentials and private data out of bundles. Report the source locations and behavior that answer the question.
