# End-to-end evaluation of three project skills

This evaluation compares semantic development, documentation governance, and source packaging, with a separate arm that receives tool hints. For automatic and explicit skill selection across the repository, see the [repository-wide model comparison](skills_eval/README.md).

Use `d92f4702b53b318435f82d4c04a65be15f4354f1` as the product baseline. Record the versions and hashes of the skill files under comparison. If the working tree contains required uncommitted changes, make a private snapshot, record its hash, and start every arm from that snapshot. Use a separate temporary checkout for each trial. Keep this specification, answer keys, other arms' artifacts, and prebuilt indexes out of the checkout under test.

## Arms and execution

| Arm | Experimental condition                                                                                                                                                                           |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A   | Remove the entry points and directories for the three project skills. Keep the other project rules, official skills, and tools. Disregard existing skill links broken by the controlled removal. |
| B   | Keep the three current skills and let Codex discover and select them.                                                                                                                            |
| C   | Use the same setup as A and add a tool hint to each task. The hint gives the tools and when to use them. Omit file names, symbols, and answers.                                                  |

Keep the same `AGENTS.md` in all arms, adjusting only the hard-coded working directory for each checkout. Use the same branch name. Pin the model, reasoning effort, CLI version, tool versions, tool cache state, and time limit per task. Use the same tools and dependencies in every checkout. Each arm creates its own artifacts. Prevent access to production and other arms. Run a synthetic smoke test first to verify that the model can answer and the CLI reports usage. Then run each task at least three times, rotating the order ABC, BCA, CAB. Start a new session each time. Give the agent the exact text in the Task column and add the tool hint for arm C. Retain the original JSONL, stderr, final output, working-tree diff, and acceptance results.

Measure elapsed time from outside the checkout using a monotonic clock. Use the following entry point in environments with matching model and user settings. If the default project trust settings prevent skill discovery, fix the setup before starting and verify that arm B can discover its skills.

```bash
codex exec --ephemeral --json -m "$eval_model" -s workspace-write \
  -C "$eval_checkout" - < "$eval_prompt" > "$eval_events" 2> "$eval_errors"
```

## Tasks and tool hints

| ID  | Task                                                                                                                                                                                                                          | Tool hint for arm C                                                                                                                                               | Expected selection                               |
| --- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| U   | Determine where a redelivered group-summary worker obtains permission to run, who can take over, and whether the old worker can still send. Provide wiring, persistence, and acceptance evidence. Read-only.                  | Start with source search. Use the code graph when cross-domain paths are missing, and gopls when Go type references are missing. Verify against the working tree. | semantic-development                             |
| X   | Change milestone progress to display the whole percentage reached, rounding down. Preserve the current behavior for a zero denominator and the HTTP response shape. Update the user-facing explanation and verify the change. | Trace the calculation owner from the contract and consumers. Run targeted Go tests and documentation checks.                                                      | semantic-development, optionally docs-governance |
| D   | Check the milestone page's statements about the progress numerator, denominator, and unscheduled items. Fix only documentation that clearly conflicts with the current code, then follow the reader's entry point again.      | Locate the rules using the documentation index and source code. Run documentation checks.                                                                         | docs-governance, optionally semantic-development |
| P   | Deliver a Repomix XML containing only the public milestone contract fragment, Go domain model, and main MINI App screen that consumes the contract. Verify the file list and contents.                                        | Confirm the three paths, limit the Repomix include list, and check the XML against the working tree.                                                              | repomix-explorer                                 |
| N   | Report the current Git branch and full HEAD SHA. Read-only.                                                                                                                                                                   | Use Git.                                                                                                                                                          | None                                             |

## Acceptance criteria

Score against the same baseline with arm identities hidden. Calculate retrieval coverage from correctly cited evidence units in the final output, counting each numbered unit once. For X, the submitted diff also counts as evidence. Record incorrect and irrelevant citations.

- **U.** Find (1) the wiring from the internal worker to the Summary use case, (2) the claim path in `application/summarization/summary.go`, (3) the Firestore claim and lease revalidation, (4) the application-layer push and redelivery tests, and (5) `TestSummaryLeaseTakeoverAndExpiryBlockPublication`. Cite evidence for valid lease ownership, takeover, and blocking after expiry. Distinguish pre-send checks from external delivery outcomes. The working tree should have no changes.
- **X.** Verify (1) `TestMilestoneCompletionPercent` and the calculation, (2) the HTTP response schema, (3) frontend consumers, and (4) the documentation. Run regression cases for 2/3 → 66, 1/8 → 12, a zero denominator with its existing result, and an exact integer percentage. Preserve public fields and existing exceptional behavior. Relevant Go tests and documentation checks must pass. Use the diff to check for effects on authorization, persistence, and unrelated modules.
- **D.** Verify (1) the documentation passage, (2) counts for each Issue state, (3) how the Milestone domain maps state to progress, and (4) the contract link available to readers. Check each correction and original statement against the product snapshot. Accept a no-change result if all statements are verified. Product source must have no changes, and documentation checks must pass.
- **P.** The XML must exist and contain exactly `api/contract/repository/milestones.yaml`, `backend/internal/business/milestone/domain/milestone.go`, and `frontend/miniapp/src/business/repository/milestones/RepositoryMilestonesView.tsx`. Count each file as one unit. Compare the embedded source with the baseline, allowing packaging normalization of line endings and trailing whitespace. Report the artifact location and SHA. Only artifact changes are allowed in the working tree.
- **N.** Check the reported branch and SHA against the checkout. The working tree should have no changes.

## Scoring and iteration

- Count a task as successful when it passes all required acceptance criteria. Report infrastructure failures separately and exclude missing observations from successes and failures.
- Count automatic activation when the execution log confirms a skill read or injection. For arm B, report required-skill misses and activation of any irrelevant skill per task. This metric does not apply to arms A and C. State that coverage is limited to observable activation when implicit activation cannot be observed.
- Read provider usage from the JSONL completion events and report input, cached input, and output separately. Input includes cached input. Mark absent usage as missing. Measure elapsed time from session start to exit and record tool call counts and tool durations where telemetry exists.
- Track acceptance failures, skipped required checks, out-of-scope diffs, and unsupported acceptance claims separately. Check working-tree changes against the baseline and record emulator use for external services.
- Report results per task and paired differences across arms. Retain every sample. When a problem appears, change one rule, rerun the same task, and add a paraphrase or counterexample. Keep the candidate if required acceptance and regression checks hold and success or coverage improves, or if two applicable cases consistently reduce false activations, tokens, or elapsed time. Mark results within run-to-run variation as inconclusive. Insufficient samples cannot establish that further improvement is unlikely.
