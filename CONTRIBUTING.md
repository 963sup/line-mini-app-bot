# Contributing

1. Work directly on `main`. Check the remote revision and working tree before you start.
2. Update the relevant documentation. Define acceptance criteria and address gaps in regression coverage according to the [engineering standards](docs/standards/engineering.md).
3. Run the checks that apply to your changes and report the results, failures, and gaps in evidence. See the [verification workflow](docs/workflows/verification.md).
4. Follow the applicable gates for each commit and push in the [release workflow](docs/workflows/release.md).

Keep secrets, tool caches, and generated analysis output out of Git. Report vulnerabilities privately under the [security policy](SECURITY.md).

## Development and verification

Install dependencies using the [project setup](README.md#development-and-verification). Choose commands and prerequisites from the [verification workflow](docs/workflows/verification.md#選擇檢查). For documentation changes, run `scripts/tooling/node.sh pnpm docs:check`. Limit formatting changes to the files in scope.

## Analysis and commits

Use scoped search, code graphs, or Repomix bundles when needed to locate relationships. Verify what you find against the current source and contracts. List formats the tools cannot parse and the scope of any exclusions. Keep sensitive-data exclusions in place. Limit `.dockerignore` and `.gcloudignore` inclusions to actual build inputs.

Review the staged diff and artifact exclusions before committing. Preserve other contributors' local changes.

Report the commands you ran, failures, and integrations that still need verification. Verify cloud deployments and physical devices separately from tool installation and MCP connectivity.

Keep generated analysis bundles, graphs, and profiles in the workspace. Check for sensitive content before sharing them under the [security policy](SECURITY.md).
