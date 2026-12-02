# API contract guide

- For shared error formats, consult the [transport schema](contract/common/transport.yaml). For business operations, consult the [resource model](../docs/design/model/resource_model.md).
- Follow the [API standards](../docs/standards/api.md) when editing `contract/`.
- After changing a contract or generator input, run `scripts/tooling/node.sh pnpm api:generate` followed by `scripts/tooling/node.sh pnpm api:check` from the repository root.
