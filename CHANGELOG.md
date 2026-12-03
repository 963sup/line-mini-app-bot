# Changelog

## v0.1.0

Initial development baseline for the LINE MINI App and Go backend.

- Repository owners and collaborators manage issues, discussions, labels, milestones, wiki pages, project references and work journals through scoped permissions.
- Journal creation, listing and detail reads use the owning repository. Feed and Dashboard filter by repository and work date.
- LINE attendance, corrections, leave and summary delivery use authenticated operations and replay-safe receipts.
- Attendance group and record lists use indexed pagination. Both responses return the required `queryMode: "indexed"` field.

[Product overview](README.md) · [Public API](api/contract/openapi.yaml) · [Verification](docs/workflows/verification.md)
