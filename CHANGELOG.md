# Changelog

These entries describe the entry points and limitations at the time of each change. See the [project overview](README.md) for current entry points and [Releases](https://github.com/963sup/line-mini-app-bot/releases) for published versions.

## Unreleased

- Repository checks run on pushes and pull requests targeting `main`. CI and local checks share `pnpm verify` and compare the public API and internal worker contracts against their baselines.
- Resume engineering handoffs from the original issue. Routine documentation checks validate links.

## 2026-11-11 Missed punches and review

- Reused the correction logic to support making up missed punches when no shift exists and correcting existing shifts. Both take effect after manual approval.
- Added request lists for users and authorized groups, rejection reasons, and requester withdrawals. Preserved the allowlist, the ban on self-approval, and the original punch evidence.
- Changed the group shortcut to missed punches. The existing missed clock-out action still finds open shifts, and the immediate clock-out action still records the actual current time.
- The initial missed-punch workflow submits a complete, ended shift. The overlap check is limited to 1,000 records for the same employee and group. Full permission management and recording a missed clock-in for an ongoing shift were deferred.

## Historical unreleased changes

### Added

- MINI App cookie sessions, sliding renewal, and server-side revocation at sign-out.
- Group leave requests, a group attendance headcount board, and a personal missed clock-out check.
- React workflows for monthly attendance records, corrections, and review.
- Architecture, implementation contracts, naming, and acceptance documentation for personal and group workflows on the Go LINE platform.
- Web Geolocation API standards for permissions, data validation, and physical-device testing.
- Project skills, source records, the Samber skills lockfile, and skills CLI tool management.
- Dedicated Graphify and Repomix exclusions, Git attributes, and a security reporting policy.

### Changed

- Moved the Codex Cloud bootstrap entry point to `scripts/bootstrap.sh`. Organized automation scripts by responsibility and moved the API capability inventory and Redocly configuration to `api/contract/` and `api/codegen/`, respectively.
- Added attendance, leave, and missed clock-out entry points to the LINE group menu. Simplified the attendance menu and removed the connection status.
- Consolidated container Rich Menu assets under `/assets/line/richmenu` and updated read permissions for the non-root user.
- Updated documentation for sessions, React, and deployment settings. Added troubleshooting guidance, historical snapshot labels, and cleanup rules for older versions.
- Standardized application deployment on Cloud Run. Implemented the Cloud Tasks entry point for summaries and deferred an always-on worker. ADC, IAM, and live integration acceptance were left to target-environment verification.
- Explicitly excluded `.agents`, `.claude`, `agent`, and `skills-lock.json` from Graphify, Repomix, and deployment inputs. Analysis continued to include `.codex`.
- Expanded root documentation to cover Codex Cloud tool entry points, analysis limits, and artifact handling. Set an explicit Go tab width in EditorConfig.

### Implementation status at the time

- The HTTP service wired together the LINE webhook, MINI App, attendance, and summary modules. It had no health-check route. Live services, devices, and deployment still required separate acceptance checks.
- User-level Codex plugins were kept outside Git. Installation was documented at the former path `docs/development/tooling/agents/skills.md`.
