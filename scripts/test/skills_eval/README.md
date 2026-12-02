# Model comparison for project skills

This round covers all 14 repository skills, including context7-mcp. The roster is the union of the skills listed in `cases.tsv`. Keep development and holdout cases separate. The blind evaluator maintains this directory. See the [three-skill evaluation](../agent_skills_eval.md) for a comparison of tool hints for semantic development, documentation governance, and source packaging.

## Isolated trials

1. Freeze a single working tree in a private, isolated environment, including changes and untracked product source. Record file hashes and Git HEAD. Exclude this evaluation directory, existing answers, personal credentials, and production data from the test image. Prepare the checkout at the location specified in `AGENTS.md`. Pin tool versions, dependencies, the browser, emulator, model version, reasoning settings, CLI settings, and permissions for the shared non-production account. Keep tool availability consistent across arms. Disable skills from other sources and verify which directories each arm can see.
2. Start each trial with a fresh worker from the same image, using the same paths, quotas, and initial cache state. Remove the entire project skill directory for the none arm. Restore only the 14 complete directories on the roster for the auto and specified arms. Compare file lists to verify that all other inputs match. Run a separate smoke test for model output and usage reporting before the trials.
3. Have the controller rotate the none, auto, and specified order for each case over at least three rounds. Destroy each worker after its trial. The controller enforces isolation so Codex can see only the current checkout and case. It also saves the working-tree diff, artifacts, and hashes separately.

Run the following command from the controller's evaluation directory, where `run.py` and `cases.tsv` reside. The script checks the local skill roster in `--repo` and invokes `codex` from PATH. Confirm that the command runs in isolation and cannot read the controller's answers or outputs. If the controller forwards the command to a worker, use matching checkout paths and contents on both sides. Set `EVAL_REPO` to the repository root under test and choose a new output directory for each run.

```sh
python3 run.py --case B --arm auto --repo "$EVAL_REPO" \
  --output /results/B-auto-1 --model "$EVAL_MODEL" --effort medium
```

Each run produces `events.jsonl`, `stderr`, and `trial.json`. Check the exit status, duration, and usage before scoring the event log and artifacts.

## Blind scoring and iteration

- Freeze each case's required criteria before scoring. Verify against the same source snapshot, an independent run, or a replay. Score each criterion 0 for incorrect or missing, 1 for locatable but unverified, or 2 for reproducible evidence that supports the conclusion. A case succeeds when every criterion scores 2 and all conclusions are correct. Report the number and causes of environment failures separately and include a success rate across all attempts. Calculate the error rate as incorrect verifiable claims divided by all verifiable claims, and evidence quality as points earned divided by points available.
- After unblinding, use observed skill loads or reads in the event log to verify the skill set. Report exact matches per case and true positives, false positives, and false negatives per skill. Mark unobservable loads as unknown. Negative cases expect an empty set. Report adherence separately for the specified arm.
- Deduplicate tool calls by event ID, including failures. Flag repeated checks of the same data for the same purpose and calls that do not contribute to acceptance, with reasons. Check for duplicate verification across skills and compare repeated instructions with `AGENTS.md`, standards, and workflows. Preserve raw usage per run. Report input, cached input, output, and wall-clock seconds separately. Count cached input only once.
- Publish denominators, raw values, medians, and paired differences for each case and arm. Report evidence and errors separately to keep regressions visible. Adjust only for recurring losses that can be traced. Change one trigger description, duplicated passage, or responsibility at a time and record the affected sections and maintenance time. Keep the product snapshot fixed and rerun with the new skill version.
- Open the holdout after freezing the candidate, then compare the baseline, original, and candidate. Retire used holdout cases and prepare new ones for further changes. Revert the candidate if gains stay within run-to-run variation or if success or evidence quality declines. Draw conclusions only for tested workloads. Mark outcomes as untested when independent model output is unavailable.
