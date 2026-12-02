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
if (repo / "scripts/test/skills_eval/cases.tsv").exists():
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
events = []
for line in (out / "events.jsonl").read_text().splitlines():
    try:
        events.append(json.loads(line))
    except ValueError:
        pass
usage = [e["usage"] for e in events if e.get("usage")]
completed = bool(events and events[-1].get("type") == "turn.completed"
                 and events[-1].get("usage"))
trial_status = status or (0 if completed else 2)
meta = dict(case=a.case, arm=a.arm, cmd=cmd, elapsed_seconds=elapsed, status=trial_status, codex_exit_code=status,
            usage=usage, installed=installed, prompt_sha256=hashlib.sha256(prompt.encode()).hexdigest())
(out / "trial.json").write_text(json.dumps(meta, indent=2))
raise SystemExit(trial_status)
