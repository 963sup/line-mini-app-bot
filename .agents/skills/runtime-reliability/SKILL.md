---
name: runtime-reliability
description: Diagnose production incidents and verify deployments and recovery across Cloud Run, Cloud Tasks, Pub/Sub, and LINE delivery.
---

## Task and scope

Use `docs/workflows/release.md` and `docs/architecture/execution.md` to identify the revision, time window, impact, and last known healthy version.

## Execution

Compare error rates, latency, and backlog in Metrics. Correlate Logs, Traces, worker attempts, and LINE responses by request or event ID. For Summary, distinguish scheduling, lease acquisition, generation, and push delivery. Follow the governance workflow to verify candidate traffic, recovery, or rollback.

## Evidence and stopping criteria

Record query filters, time windows, and before-and-after metrics. Confirm that new requests succeed and the backlog drains. If cloud read access is unavailable, reconstruct observed events from timestamped, de-identified logs. Release gate tests verify candidate selection and recovery logic. Production timelines and recovery status require evidence from the release in question.
