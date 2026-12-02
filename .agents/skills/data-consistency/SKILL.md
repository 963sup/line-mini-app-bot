---
name: data-consistency
description: Verify data invariants across Firestore transactions, concurrent operations, idempotent processing, event redelivery, and partial failures.
---

## Task and scope

Use `docs/architecture/persistence.md` to identify the write owner, transaction read and write sets, versions or leases, external side effects, and event receipts.

## Execution

For a Summary lease takeover, arrange two workers, a duplicate event, and a delivery failure after commit. Follow the emulator workflow in `docs/workflows/verification.md`. Fix the event ID, initial version, and execution order, then read the persisted state again.

## Evidence and stopping criteria

Compare record counts, versions, pending events, and side-effect counts after each commit and retry. Identify the schedules exercised and the invariant checked after each one. Support broader concurrency claims with the transaction or version conditions in the implementation. If the emulator is unavailable, use a fake to verify application decisions and document which transaction isolation properties still need verification.
