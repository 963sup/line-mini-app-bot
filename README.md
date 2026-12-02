# LINE MINI App Bot

LINE MINI App Bot is a Go and Next.js monorepo that integrates the LINE Messaging API, LINE MINI App, Firestore, and Google Cloud. In production, a single Go service on Cloud Run serves the HTTP API, webhook, and statically exported frontend.

## Project structure

| Path                | Responsibility                                                          |
| ------------------- | ----------------------------------------------------------------------- |
| `backend/`          | Go business modules, identity, platform adapters, transport, and wiring |
| `api/`              | OpenAPI contracts, code generation configuration, and TypeScript client |
| `frontend/miniapp/` | Next.js Pages Router MINI App                                           |
| `assets/`           | Application assets, including LINE Rich Menu assets                     |
| `scripts/db/`       | Firestore configuration tools                                           |
| `docs/`             | Current engineering documentation                                       |

The backend entry point is `backend/main.go`. Dependencies are wired in `backend/internal/bootstrap/`. The authoritative HTTP contracts are in `api/contract/`.

## Architecture

- [Documentation index](docs/README.md)
- [Architecture overview](docs/architecture/overview.md)
- [Architecture boundaries and dependency direction](docs/architecture/boundaries.md)
- [Integration architecture](docs/architecture/integration.md)
- [LINE integration architecture](docs/architecture/line.md)
- [Deployment architecture](docs/architecture/deployment.md)
- [Architecture decisions](docs/decisions/README.md)

The project uses a modular monolith with a lightweight hexagonal architecture. The domain and application layers contain business rules. Adapters isolate HTTP, LINE, Firestore, and cloud SDKs. Bootstrap wires the components together.

## Technology

| Area       | Technology                                                        |
| ---------- | ----------------------------------------------------------------- |
| Backend    | Go, `net/http`, Firestore, Cloud Storage, OpenTelemetry           |
| Frontend   | Next.js, React, TypeScript, Tailwind CSS                          |
| Contract   | OpenAPI, oapi-codegen, openapi-typescript                         |
| Platform   | LINE Messaging API, LINE MINI App with LIFF                       |
| Deployment | Docker, Cloud Build, Artifact Registry, Cloud Run, Secret Manager |

See the [Go module](backend/go.mod), [frontend package](frontend/miniapp/package.json), [API client package](api/client/package.json), and `pnpm-lock.yaml` for exact versions.

## Configuration

The service does not load `.env` automatically. See the variable names and examples in [`.env.example`](.env.example). The parsing logic and requirements are defined in `backend/internal/bootstrap/`. Inject production secrets through a controlled environment or Secret Manager. Never commit LINE tokens, channel secrets, API keys, or cloud credentials.

- [Configuration management](docs/operations/configuration.md)
- [Security standards](docs/standards/security.md)
- [External systems](docs/references/external_systems.md)

## Development and verification

Install workspace dependencies from the repository root.

```bash
scripts/tooling/node.sh pnpm install --frozen-lockfile
```

Select the checks that match the scope of your changes.

```bash
scripts/tooling/go.sh -C backend test ./...
scripts/tooling/go.sh -C backend vet ./...
scripts/tooling/go.sh -C backend build ./...
scripts/tooling/node.sh pnpm --filter @repo/miniapp check
scripts/tooling/node.sh pnpm --filter @repo/miniapp test
git diff --check
```

Run `scripts/tooling/node.sh pnpm verify` for full repository verification. Set up the browser environment and contract baselines first, as described in the [verification workflow](docs/workflows/verification.md#%E5%AE%8C%E6%95%B4%E5%84%B2%E5%AD%98%E5%BA%AB%E9%A9%97%E8%AD%89).

Use the current `package.json`, Go module, and [CI workflow](.github/workflows/check.yml) for task and build commands. Verify integrations with LINE, Firestore, Cloud Run, and physical devices separately.

- [Development workflow](docs/workflows/development.md)
- [Refactoring workflow](docs/workflows/refactoring.md)
- [Verification workflow](docs/workflows/verification.md)
- [Release workflow](docs/workflows/release.md)
- [Contributing guide](CONTRIBUTING.md)
- [Security reporting](SECURITY.md)

## Engineering standards

- [Engineering decisions](docs/standards/engineering.md)
- [Documentation](docs/standards/documentation.md)
- [Architecture](docs/standards/architecture.md)
- [Backend](docs/standards/backend.md)
- [Frontend](docs/standards/frontend.md)
- [API](docs/standards/api.md)
- [Security](docs/standards/security.md)
- [Testing](docs/standards/testing.md)

The root [AGENTS.md](AGENTS.md) provides repository-wide agent guidance. Module guides add requirements specific to their directories.

## Repository analysis

Use scoped Repomix bundles or code graphs to locate relevant code when needed. Verify the results against the current source, contracts, and tests. Store aggregated output outside the repository or in an ignored directory. Use source verification and integration tests as evidence of correctness.

The project has not adopted an open-source license. Rights are reserved under [LICENSE](LICENSE).
