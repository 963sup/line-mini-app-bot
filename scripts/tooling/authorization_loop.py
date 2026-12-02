"""Run at most four local authorization acceptance turns for the current worktree."""
import argparse
from contextlib import ExitStack
import fcntl
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import uuid

ROOT = Path(__file__).resolve().parents[2]
CHECKLIST = ROOT / "docs/workflows/authorization_acceptance.md"
LIMIT = 4
STALL = 2
TIMEOUT = 1200
PROMPT = """在目前 work 工作樹依 docs/workflows/authorization_acceptance.md 執行一輪授權治理。
先查核工作樹、適用的 AGENTS.md、docs/design、api/contract 及唯一驗收清單。勿更動控制程式與 .cache/codex-authorization。
從業務規則推導並驗證一組原子操作；修正缺口，執行本機測試，只將有可追溯跨層證據的操作列為完整驗收。
更新唯一清單的「已拆解小計」及證據。保留已有變更。不切換分支、不提交、推送、部署或讀寫正式資料。
不啟動其他代理、CLI 迴圈或背景工作。本輪完畢即返回。"""


def checklist_status():
    rows = [line for line in CHECKLIST.read_text().splitlines() if line.startswith("| **已拆解小計**")]
    if len(rows) != 1:
        raise ValueError("expected one atomic-operation subtotal")
    total, done, pending = [int(v.strip().strip("*")) for v in rows[0].split("|")[3:6]]
    if min(done, pending) < 0 or total != done + pending:
        raise ValueError("inconsistent checklist subtotal")
    gates = CHECKLIST.read_text().split("## 全庫驗收\n", 1)[1].split("\n## ", 1)[0]
    checks = [line for line in gates.splitlines() if line.startswith("- [")]
    complete = pending == 0 and bool(checks) and all(line.startswith("- [x]") for line in checks)
    return done, complete


def saved_session(session):
    home = Path(os.getenv("CODEX_HOME", Path.home() / ".codex"))
    for folder in ("sessions", "archived_sessions"):
        for path in (home / folder).glob(f"**/rollout-*-{session}.jsonl"):
            with path.open() as stream:
                meta = json.loads(stream.readline())
            payload = meta.get("payload", {})
            if (meta.get("type") == "session_meta" and payload.get("id") == session
                    and Path(payload.get("cwd", "")).resolve() == ROOT):
                return True
    return False


def save(path, state):
    temp = path.with_suffix(".tmp")
    temp.write_text(json.dumps(state) + "\n")
    temp.replace(path)


def run(state, path):
    if state["status"] != "ready":
        return state["status"]
    while state["used"] < LIMIT and state["stalled"] < STALL:
        branch = subprocess.check_output(["git", "branch", "--show-current"], cwd=ROOT, text=True)
        if branch.strip() != "work":
            return "wrong-branch"
        before, complete = checklist_status()
        if complete:
            return "checklist-complete"
        session = state.get("session")
        if session and not saved_session(session):
            session = None
        state.update(used=state["used"] + 1, status="in-flight", session=session)
        state.pop("exit_code", None)
        save(path, state)
        code = launch(session, path, state)
        if code:
            state.update(status="error", exit_code=code)
        else:
            after, complete = checklist_status()
            state.update(status="ready", stalled=0 if after > before else state["stalled"] + 1)
        save(path, state)
        if code:
            return "error"
        if complete:
            return "checklist-complete"
    return "iteration-limit" if state["used"] >= LIMIT else "no-progress"


def session_from_events(events):
    events.seek(0)
    for line in events:
        try:
            event = json.loads(line)
        except (ValueError, UnicodeError):
            continue
        if event.get("type") == "thread.started":
            return str(uuid.UUID(event["thread_id"]))
    return None


def launch(session, path, state):
    cmd = ["codex", "-a", "never", "exec", "-s", "workspace-write", "--json"]
    if session:
        cmd.extend(["resume", session])
    cmd.append(PROMPT)
    log = path.parent / f"turn-{state['used']}.jsonl"
    print(f"turn {state['used']}/{LIMIT}: {'resume' if session else 'new'}", flush=True)
    with log.open("x+b") as events:
        process = subprocess.Popen(cmd, cwd=ROOT, start_new_session=True,
                                   stdin=subprocess.DEVNULL, stdout=events)
        try:
            code = process.wait(timeout=TIMEOUT)
        except subprocess.TimeoutExpired:
            code = 124
        finally:
            if process.poll() is None:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
            identified = session_from_events(events)
            if identified:
                state["session"] = identified
                save(path, state)
    if not code and (not identified or (session and session != identified)):
        print("CLI did not confirm the expected thread", file=sys.stderr)
        return 1
    return code


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("session", nargs="?", type=uuid.UUID, help="optional initial local session")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--acknowledge-stop", action="store_true",
                        help="after inspecting a failed or interrupted turn, resume the remaining budget")
    args = parser.parse_args()
    checklist_status()
    folder = ROOT / ".cache/codex-authorization"
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    with ExitStack() as locks:
        lock = locks.enter_context((folder / "lock").open("a"))
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        path = folder / "state.json"
        if path.exists():
            state = json.loads(path.read_text())
        else:
            state = dict(used=0, stalled=0, status="ready", session=None)
            for old in sorted(folder.glob("*/state.json")):
                old_lock = locks.enter_context((old.parent / "lock").open("a"))
                fcntl.flock(old_lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                previous = json.loads(old.read_text())
                state["used"] += previous["used"]
                state["stalled"] += previous["stalled"]
                if previous["status"] != "ready":
                    state["status"] = previous["status"]
                state["session"] = old.parent.name
            if args.session:
                state["session"] = str(args.session)
        if args.check:
            print(json.dumps(state))
            return
        if args.acknowledge_stop and state["status"] in ("error", "in-flight"):
            log = folder / f"turn-{state['used']}.jsonl"
            if log.exists():
                with log.open("rb") as events:
                    state["session"] = session_from_events(events) or state.get("session")
            state["status"] = "ready"
            save(path, state)
        result = run(state, path)
        print(result, json.dumps(state))
        if result not in ("iteration-limit", "no-progress", "checklist-complete"):
            sys.exit(1)


if __name__ == "__main__":
    main()
