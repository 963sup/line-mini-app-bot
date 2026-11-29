---
name: repomix-explorer
description: Explore broad source patterns and cross-module integrations with scoped Repomix bundles.
---

# Repomix exploration

Use the [development workflow](../../../docs/workflows/development.md#repomix-來源範圍) to select or reuse a bundle. Inspect its file list and verify conclusions against the working tree. Follow references beyond the selected paths, including ignored or generated consumers, when they affect the result.

For a local bundle, run `scripts/tooling/node.sh npx repomix --include '<paths>' --output '<temporary-output>'`. Keep credentials and private data out of bundles. Report the source locations and behavior that answer the question.
