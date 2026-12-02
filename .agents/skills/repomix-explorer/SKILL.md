---
name: repomix-explorer
description: Create a Repomix source bundle for handoff, comparison, or a requested deliverable from a source working tree and an explicit file scope.
---

# Repomix source bundling

1. Follow the [development workflow](../../../docs/workflows/development.md#repomix-%E4%BE%86%E6%BA%90%E7%AF%84%E5%9C%8D) to list the files to deliver and exclude credentials and private data. Identify the working tree and baseline SHA. Use `scripts/tooling/repomix_full.sh` only when a full source bundle is explicitly needed.
2. From the repository root, run `scripts/tooling/node.sh node .cache/codex-mcp/repomix/bin/repomix --include '<paths>' --style xml --parsable-style --output '<temporary-output>'`. Parse the resulting XML and check the bundled file list and its contents against the working tree. When tests, fixtures, and generated consumers are needed, check the ignore rules and verify each file.
3. Report the output location, source SHA, scope, omissions, and verification results. When reusing a bundle, follow the [rules for reusing verification results](../../../docs/workflows/development.md#%E9%87%8D%E7%94%A8%E6%9F%A5%E6%A0%B8%E7%B5%90%E6%9E%9C) and compare its contents with relevant uncommitted and untracked files. Rebuild the bundle when the source changes. After verification, remove temporary source copies created for the task and retain the deliverable.
4. If the tool is unavailable and the task only requires evidence for comparison or handoff, provide the original paths and relevant excerpts. If a Repomix artifact was specifically requested, report the missing tool and the outstanding artifact.
