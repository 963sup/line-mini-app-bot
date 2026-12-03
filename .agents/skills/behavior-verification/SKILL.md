---
name: behavior-verification
description: Verify that business rules, state transitions, or API contracts meet observable acceptance cases.
---

## Task and scope

Use the rules in `docs/design` to identify preconditions, inputs, expected responses, and resulting states. For HTTP, LINE, or background entry points, use `api/contract/capabilities.json` to find wiring and consumers. Verify isolated domain rules with their tests. Consult the domain index if the rule owner is unclear.

## Execution

Derive typical, boundary and exceptional inputs from the governing rule. For a computed value, check how absent inputs and rounding reach the consumer. Add denial, dependency failure, integration, and historical regression cases where applicable. Run the smallest relevant Go or frontend tests first, then verify the affected path.

For changed HTTP contracts, compare the original and revised schema with oasdiff, run the code generation check, and exercise the affected operation against an isolated local server. Select emulator, browser and race checks for the state and concurrency involved. See the [contract verification workflow](../../../docs/workflows/verification.md#契約差異與行為).

## Evidence and stopping criteria

For each case, record the rule source, input, expected result, actual output, and test name. Run the assertions and evaluate the results against the task's completion criteria. When the environment limits verification, run the available unit tests and mark cross-layer cases as pending.
