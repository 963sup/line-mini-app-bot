# Repository guide

## Start a task

- Check the Git root, current branch, and working tree. Read the `AGENTS.md` files that apply to your changes.
- When taking over an existing task, follow the [handoff workflow](docs/workflows/development.md#交接範本).

## Find and change code

- To locate a feature, use the [backend domain index](docs/architecture/boundaries.md#業務目錄索引) and the [frontend guide](docs/architecture/frontend.md). For an API operation, find its contract, handler, and consumers in [capabilities.json](api/contract/capabilities.json).
- Start with the relevant source code, contracts, and tests. Follow the [engineering standards](docs/standards/engineering.md) and applicable [topic-specific standards](docs/README.md#規範). For documentation changes, see the [documentation guide](docs/AGENTS.md).
- Choose [development tools](docs/workflows/development.md#任務工具) or [project Skills](docs/workflows/development.md#專案-skills) according to the task.
- Run Go through `scripts/tooling/go.sh`, Node package tools through `scripts/tooling/node.sh`, and gcloud through `scripts/tooling/gcloud.sh`. Use `scripts/tooling/in_tmpdir.sh` for one-off projects.

## Verify and release

- Select and run the checks in the [verification workflow](docs/workflows/verification.md#選擇檢查).
- Follow the [governance standards](docs/standards/governance.md) for GitHub writes and production operations. Follow the [release workflow](docs/workflows/release.md#在-main-開發與推送) when pushing or deploying.
