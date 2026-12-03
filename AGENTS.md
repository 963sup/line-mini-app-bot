# Repository guide

## Start a task

- Check the Git root, current branch, and working tree. For each path under review or modification, follow the `AGENTS.md` files from the root to its directory. A closer guide takes precedence on conflicting repository instructions.
- When taking over an existing task, follow the [handoff workflow](docs/workflows/development.md#%E4%BA%A4%E6%8E%A5%E7%AF%84%E6%9C%AC).

## Find and change code

- To locate a feature, use the [backend domain index](docs/architecture/boundaries.md#%E6%A5%AD%E5%8B%99%E7%9B%AE%E9%8C%84%E7%B4%A2%E5%BC%95) and the [frontend guide](docs/architecture/frontend.md). For an API operation, find its contract, handler, and consumers in [capabilities.json](api/contract/capabilities.json).
- Start with the relevant source code, contracts, and tests. Follow the [engineering standards](docs/standards/engineering.md) and applicable [topic-specific standards](docs/README.md#%E8%A6%8F%E7%AF%84).
- Choose [development tools](docs/workflows/development.md#%E4%BB%BB%E5%8B%99%E5%B7%A5%E5%85%B7) or [project Skills](docs/workflows/development.md#%E5%B0%88%E6%A1%88-skills) according to the task.
- For cross-tool analysis, load the three MCP servers in the trusted checkout's [.codex/config.toml](.codex/config.toml). Follow the [native indexing and source workflow](docs/workflows/development.md#重用查核結果). Correlate a Graphify node with Repomix source and gopls definitions or references using the same checkout, path and symbol.
- Choose language services, AST and reachability tools, API comparisons and executable tests using the [analysis workflow](docs/workflows/development.md#跨語言分析與驗收). After Cloud setup, use the [local Go proxy and offline caches](docs/workflows/development.md#codex-cloud-安裝與離線使用). Match TypeScript to the owning workspace and scope reachability claims to the selected entry points.
- For an installed project tool, use `scripts/tooling/run <tool> [args...]` from the repository root (from `backend`, use `../scripts/tooling/run`). It preserves the working directory, uses project-installed binaries, and reports missing tools without installing them. Use this entry in read-only sessions. For example, run `../scripts/tooling/run gopls symbols main.go` in `backend`. Point writable caches such as `GOCACHE` at an allowed directory when required.
- For workflows that bootstrap runtimes when missing, run Go through `scripts/tooling/go.sh`, Node package tools through `scripts/tooling/node.sh`, and gcloud through `scripts/tooling/gcloud.sh`. Use `scripts/tooling/in_tmpdir.sh` for one-off projects.

## Verify and release

- Run `pnpm verify:adaptive` after edits or commits. It compares recorded inputs, verifies evidence and selects affected checks. Run `pnpm verify:index` independently for source navigation. Use `pnpm verify:full` for final acceptance and retain the release gate.
- Record acceptance against the [known-issue closure criteria](docs/workflows/verification.md#已知問題結案). Select and run the checks in the [verification workflow](docs/workflows/verification.md#%E9%81%B8%E6%93%87%E6%AA%A2%E6%9F%A5).
- Follow the [governance standards](docs/standards/governance.md) for GitHub writes and production operations. Follow the [release workflow](docs/workflows/release.md#%E5%9C%A8-main-%E9%96%8B%E7%99%BC%E8%88%87%E6%8E%A8%E9%80%81) when pushing or deploying.
