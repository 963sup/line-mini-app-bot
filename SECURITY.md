# Security policy

## Scope and supported versions

The project has yet to announce stable releases or long-term support. Security fixes target the development version maintained by the project. Follow the [release workflow](docs/workflows/release.md) for production acceptance.

This policy covers the repository's code, configuration, and credential handling. Report vulnerabilities in third-party services through their official channels.

## Report a vulnerability

Keep secrets, tokens, private locations, LINE personal information, and exploitable details out of public issues, pull requests, logs, and chats.

If GitHub private vulnerability reporting is available, use the [private advisory form](https://github.com/963sup/line-mini-app-bot/security/advisories/new). If the form is unavailable, use the public contact information on the maintainer's GitHub profile to request a private channel. Keep vulnerability details private until that channel is available.

The project has no designated security inbox, response deadline, bounty, or remediation SLA.

## Useful report contents

- Affected commits or versions, components, and required environment.
- Minimal reproduction steps, expected and actual results, and scope of impact.
- Evidence with sensitive information redacted. Use test accounts and test data.
- Suggested fixes or mitigations, if available. Limit testing to authorized services and data.

## Credential exposure

Revoke or rotate exposed credentials first. Review permissions and usage records before addressing historical data. Deleting files from Git leaves exposed tokens valid until they are revoked or rotated.

Inject LINE secrets and Google credentials securely. Keep them out of Git and analysis artifacts.

## Review boundaries

The Firestore server SDK uses IAM and bypasses Security Rules. The backend must still authorize access to personal and group resources.

Treat browser coordinates, postback data, and frontend profiles as untrusted input.

Review the origin and permissions of third-party skills, plugins, and updates. Deployment and external actions require their own authorization.

Report any live-channel or physical-device checks that were skipped. Security scans and tests cover only the cases they exercise.

## Analysis artifacts and cloud development

Graphify graphs, Repomix source bundles, coverage reports, profiles, and tool logs can contain code, configuration, or personal information. Keep these artifacts in a controlled workspace. Inspect them before sharing and keep them out of Git and public reports.

Use only non-secret examples in `.env.example`. Inject real credentials securely through the environment.

Ignore rules control which files each tool includes. Revoke exposed secrets directly and handle already tracked files explicitly.

Graphify and Repomix both exclude tools and installed copies under `.agents`, as well as `.claude`, `agent`, and `skills-lock.json`. Repomix explicitly includes `.agents/AGENTS.md` and `.agents/README.md` as exceptions. Inspect the actual output before sharing.

Keep existing security scans and exclusions in place when investigating coverage gaps.

Verify Codex Cloud installation, MCP connectivity, application tests, and live-service permissions independently.
