---
name: next-dev-loop
description: Reproduce routing, interaction, or browser lifecycle issues on actual MINI App pages and verify the fix.
---

# MINI App runtime verification

Start with the target page, initial state, and expected behavior. Follow the [project diagnostic workflow](../../../docs/workflows/nextjs_mcp.md) to locate the running service. Use the provided browser to operate the page. Use a clean test identity by default. Load a specific account state only when verification requires it and you have authorization.

Record the reproduction steps, visible results, and console or network evidence relevant to the failure. If framework diagnostics require MCP, first list the tools the server actually provides. Continue with available observations when a diagnostic is missing, and record the remaining gap.

After the fix, repeat the steps from the same initial state. Use the development server to verify interactions. For routes affected by the production static export, also verify the build output. If a browser is unavailable, run the relevant tests and mark actual page behavior as pending.
