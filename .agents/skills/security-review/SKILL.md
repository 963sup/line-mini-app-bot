---
name: security-review
description: Review authentication, authorization, resource ownership, and tenant isolation through defensive denial cases.
---

## Task and scope

Use `docs/architecture/identity.md` and `docs/standards/security.md` to map credentials, principals, tenants, resources, and trust boundaries. Trace the path from the entry point to data access.

## Execution

For Repository writes, cover anonymous users, expired credentials, authorized members, users from another organization, and users whose access was revoked. Use synthetic identities and existing tests to check least privilege, error responses, sensitive fields, and log redaction.

## Evidence and stopping criteria

Record the expected decision, actual result, and data before and after denial for each case. Include status codes for HTTP entry points. Require evidence for allowed and denied cases for each required control. If test identities or the emulator are unavailable, identify the controls in source and list the unverified cases. Redact identifying data from the output.
