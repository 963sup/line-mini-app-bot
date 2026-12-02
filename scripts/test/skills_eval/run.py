"""Run one independent model trial inside a freshly restored disposable worker."""
import argparse
import csv
import hashlib
import json
from pathlib import Path
import subprocess
import time

p = argparse.ArgumentParser(description=__doc__)
for field in ("case", "arm", "repo", "output", "model", "effort"):
    p.add_argument("--" + field, required=True)
a = p.parse_args()
repo = Path(a.repo).resolve()
out = Path(a.output).resolve()
with Path(__file__).with_name("cases.tsv").open() as cases:
    rows = list(csv.DictReader(cases, delimiter="\t"))
roster = {name for row in rows for name in row["skills"].split(",") if name != "-"}
matches = [row for row in rows if row["id"] == a.case]
if len(matches) != 1:
    p.error("case ID must identify exactly one case")
case = matches[0]
answer_keys = ("scripts/test/skills_eval/cases.tsv", "scripts/test/agent_skills_eval.md")
if any((repo / key).exists() for key in answer_keys):
    p.error("worker checkout contains evaluation answers; use an isolated product snapshot")
if a.arm not in ("none", "auto", "specified") or out.is_relative_to(repo):
    p.error("invalid arm or output inside checkout")
skills = repo / ".agents/skills"
installed = sorted(f.parent.name for f in skills.glob("*/SKILL.md"))
if set(installed) != (set() if a.arm == "none" else roster):
    p.error(f"unexpected skill inventory {installed}")
expected = [] if case["skills"] == "-" else case["skills"].split(",")
prompt = case["task"]
if a.arm == "specified":
    if set(expected) - set(installed):
        p.error("required skill absent")
    prompt += "\n指定使用 " + "、".join(expected) if expected else "\n本題不使用 Skill。"
out.mkdir(parents=True, exist_ok=False)
cmd = ["codex", "exec", "--ephemeral", "--json", "-C", str(repo), "-m", a.model,
       "-c", f'model_reasoning_effort="{a.effort}"', "-s", "workspace-write", "-"]
start = time.monotonic()
with (out / "events.jsonl").open("w") as log, (out / "stderr").open("w") as err:
    try:
        status = subprocess.run(cmd, input=prompt, text=True, stdout=log, stderr=err,
                                timeout=1800).returncode
    except subprocess.TimeoutExpired:
        status = 124
elapsed = time.monotonic() - start
# A completed CLI trial needs a readable transcript, model output and usable
# counters. Task correctness is scored separately by the blind evaluator.
usage = []
has_answer = False
last_type = None
evidence_error = None
with (out / "events.jsonl").open("rb") as stream:
    for number, line in enumerate(stream, 1):
        try:
            event = json.loads(line)
        except (ValueError, UnicodeError):
            evidence_error = f"Invalid JSON event at line {number}"
            break
        if not isinstance(event, dict) or not isinstance(event.get("type"), str):
            evidence_error = f"Invalid event envelope at line {number}"
            break
        last_type = event["type"]
        item = event.get("item")
        if last_type == "item.completed" and isinstance(item, dict) and item.get("type") == "agent_message":
            answer = item.get("text")
            has_answer |= isinstance(answer, str) and bool(answer.strip())
        if last_type == "turn.completed":
            counters = event.get("usage")
            if not isinstance(counters, dict) or any(
                type(counters.get(key)) is not int or counters[key] < 0
                for key in ("input_tokens", "output_tokens")
            ):
                evidence_error = f"Incomplete token usage at line {number}"
                break
            cached = counters.get("cached_input_tokens")
            if cached is not None and (type(cached) is not int or not 0 <= cached <= counters["input_tokens"]):
                evidence_error = f"Invalid cached usage at line {number}"
                break
            usage.append(counters)
if not evidence_error and (last_type != "turn.completed" or not has_answer):
    evidence_error = "Missing final completion event or model output"
trial_status = status or (2 if evidence_error else 0)
meta = dict(case=a.case, arm=a.arm, cmd=cmd, elapsed_seconds=elapsed, status=trial_status, codex_exit_code=status,
            evidence_error=evidence_error, usage=usage, installed=installed, prompt_sha256=hashlib.sha256(prompt.encode()).hexdigest())
(out / "trial.json").write_text(json.dumps(meta, indent=2))
raise SystemExit(trial_status)
