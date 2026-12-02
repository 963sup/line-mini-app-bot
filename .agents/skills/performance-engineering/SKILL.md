---
name: performance-engineering
description: Use benchmarks, profiling, and before-and-after comparisons to evaluate CPU, memory, latency, throughput, and Firestore query costs.
---

## Task and scope

Specify the workload, improvement target, and metrics that must stay within their limits. Use `next-bundle-optimizer` for work limited to Next.js initial load.

## Execution

Follow the local data path benchmark in `docs/workflows/verification.md`. Keep the machine, data volume, cache state, and concurrency fixed. Warm up, then alternate runs of the baseline and changed versions. Record throughput, latency distributions, and read and write counts. Use Go benchmarks and pprof to locate CPU or allocation hotspots.

## Evidence and stopping criteria

Report sample sizes, variability, units, and correctness results. Include pricing assumptions in cost estimates. Claim a net improvement only when the gain exceeds observed variation and all guardrails pass. If a profiler is unavailable, compare timings and operation counts first. Stop the version comparison if the environments differ.
