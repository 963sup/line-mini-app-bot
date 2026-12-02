---
name: semantic-development
description: Locate the owner of a business rule, wiring across layers, or affected consumers when they are unclear.
---

# Semantic development

1. Follow [AGENTS.md](../../../AGENTS.md) to check the working tree and applicable guidance. State the requirement as an observable result. Establish the baseline from existing entry points, contracts, rule owners, and tests. If they disagree, record the documented promise and current behavior separately.
2. Trace the intent through rules, contracts, entry points, and wiring to implementation symbols and acceptance checks. Trace proposed or changed symbols back through references, wiring, data, and consumers to the affected rules and checks. Expand the search only when a question crosses a boundary. Record paths, symbols, and unchecked areas that could affect the decision.
3. Make the smallest in-scope correction where the rule is owned. Follow the [verification workflow](../../../docs/workflows/verification.md) and choose checks proportional to risk. Verify success, denial, compatibility, or redelivery as applicable to the affected rule. Report the commands run, results, and applicable conditions. Mark tests found in source as pending if they were never run. For reviews and analysis, deliver the evidence.

## Choose tools based on what remains unknown

| What to verify                                                                           | How to check                                                                                                                                                                                                                                                                                                                                                                                                         |
| ---------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Current rules, wiring, configuration, and dynamic or cross-language calls                | Use `rg` and the working tree to confirm declarations, actual wiring, and consumers. Trace generated code to its source and compare the generated output when needed.                                                                                                                                                                                                                                                |
| Go definitions, references, interface implementations, and diagnostics                   | Follow the Go symbol verification steps below using native gopls MCP or the CLI.                                                                                                                                                                                                                                                                                                                                     |
| Cross-domain paths that targeted lookup could not resolve                                | Use Graphify to inspect a small set of candidate edges. Check source and coverage against the [graph workflow](../../../docs/workflows/development.md#%E9%87%8D%E7%94%A8%E6%9F%A5%E6%A0%B8%E7%B5%90%E6%9E%9C). Verify every edge that affects a decision against source or wiring. A missing edge leaves the dependency question open. If tools or freshness are insufficient, trace imports, wiring, and contracts. |
| Known files scattered across the repository that need bundling for handoff or comparison | Use the [source bundling guide](../repomix-explorer/SKILL.md) with the known file list. Read files directly when targeted inspection is sufficient.                                                                                                                                                                                                                                                                  |
| Public promises or observable results                                                    | Confirm expectations against designs and contracts. Verify behavior through the affected entry points and checks actually run. Record the version, environment, scope, and unverified cases.                                                                                                                                                                                                                         |

Tool output supports conclusions within its source and coverage. Follow the [rules for reusing verification results](../../../docs/workflows/development.md#%E9%87%8D%E7%94%A8%E6%9F%A5%E6%A0%B8%E7%B5%90%E6%9E%9C) to confirm that the artifacts match the working tree. Run `bash scripts/tooling/rebuild_go_index.sh all` only when the user requests the full Go index. For a single artifact, specify `graph`, `bundle`, or `packages`. Check affected contracts, documentation, and checks together. Before delivery, verify that each acceptance criterion has evidence and report blocked checks and their impact. Continue querying only when it could change a decision or address an acceptance gap.

## Go symbol verification

1. When locating a known symbol or investigating an unfamiliar package, use semantic tools to verify its definition, type, and package. If MCP is available, use `go_workspace` to confirm the Go module includes `backend/go.mod`, `go_search` to find candidate symbols, and `go_file_context` or `go_package_api` for package context as needed. Read the relevant source directly for small changes with a clear target.
2. Verify definitions and references before editing multiple files or renaming a symbol. Use `go_symbol_references` for package-level symbols, fields, and methods, with an absolute file path and a symbol name such as `T.M`. Use the CLI commands below to resolve the symbol at a cursor position, find interface implementations, or trace the call hierarchy. Follow bootstrap wiring and caller source to identify the implementation actually injected. Also check strings, configuration, reflection, and cross-language contracts.
3. After editing, run `go_diagnostics` or `gopls check` on the affected Go files, then run the relevant package checks from the verification workflow. Interpret results in light of the loaded modules, packages, build tags, platform, and test conditions. If MCP is unavailable or lacks the needed tools, use the CLI. If both are unavailable, inspect source and run applicable Go package or compile checks, then report gaps in type reference coverage.

Set up the CLI environment from the repository root, then run commands from inside the Go module. Positions use `file:line:column` with one-based line and column numbers.

```bash
repo_root=$(pwd)
gopls_bin="$repo_root/.cache/codex-mcp/gopls/bin"
export PATH="$gopls_bin:$PATH" GOTOOLCHAIN=local
export GOCACHE="$repo_root/.cache/go-build"
export GOMODCACHE="$repo_root/.cache/go-mod"
export GOPATH="$repo_root/.cache/gopath"
cd "$repo_root/backend"
```

| Check                                    | CLI                                                                          |
| ---------------------------------------- | ---------------------------------------------------------------------------- |
| Definitions and source locations         | `gopls definition file:line:column`                                          |
| References and interface implementations | `gopls references file:line:column`, `gopls implementation file:line:column` |
| Call hierarchy                           | `gopls call_hierarchy file:line:column`                                      |
| File symbols and diagnostics             | `gopls symbols file`, `gopls check file`                                     |

The workflow draws on [use-lsp-when-coding](https://github.com/bchh-s/codex-gopls-mcp/blob/HEAD/skills/use-lsp-when-coding/SKILL.md) and [gopls-mcp](https://github.com/xieyuschen/gopls-mcp/blob/HEAD/plugin/skills/gopls-mcp/SKILL.md).
