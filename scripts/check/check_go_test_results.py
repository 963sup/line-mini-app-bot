"""Require complete, non-skipped Go test evidence for the requested packages."""
import json
import os
from pathlib import Path
import sys


def verify(lines, packages):
    expected = set(packages)
    finished = set()
    passed = set()
    failures = []
    for number, line in enumerate(lines, 1):
        try:
            event = json.loads(line)
        except (ValueError, TypeError) as error:
            raise ValueError(f"Invalid go test JSON at line {number}") from error
        if not isinstance(event, dict):
            raise ValueError(f"Expected a go test object at line {number}")
        package, test, action = event.get("Package"), event.get("Test"), event.get("Action")
        # go test -json interleaves BuildEvents (ImportPath) and TestEvents (Package).
        if action in ("build-output", "build-fail") and event.get("ImportPath"):
            if action == "build-fail":
                failures.append(f"{event['ImportPath']}: build-fail")
            continue
        if not package or not action:
            raise ValueError(f"Missing go test event identity at line {number}")
        if test:
            if action in ("skip", "fail"):
                failures.append(f"{package}/{test}: {action}")
            if action == "pass" and package in expected:
                passed.add((package, test))
        elif action == "fail":
            failures.append(f"{package}: fail")
        elif action in ("pass", "skip"):
            # A package with no test files is reported as package-level skip.
            finished.add(package)
    missing = expected - finished
    if not expected or missing or failures or not passed:
        raise ValueError(f"Incomplete Go acceptance: missing={sorted(missing)}, failures={failures}, passed_tests={len(passed)}")
    return len(finished & expected), len(passed)


def check_filtered(lines, output, json_output, required_test=None):
    """Forward go test output while requiring evidence of an executed test."""
    missing = set(required_test.splitlines()) if required_test else set()
    passed = False
    for line in lines:
        event = json.loads(line)
        if event.get("Test") and event.get("Action") == "pass":
            missing.discard(event["Test"])
            passed = True
        if json_output:
            output.write(line)
        elif "Output" in event:
            output.write(event["Output"])
        output.flush()
    if missing:
        raise ValueError(f"Filtered run lacks a pass for {', '.join(sorted(missing))}")
    if not passed:
        raise ValueError("Filtered run has no passed test cases; check -run, build tags and prerequisites")


if __name__ == "__main__":
    try:
        if sys.argv[1:] in (["--filtered-text"], ["--filtered-json"]):
            check_filtered(sys.stdin, sys.stdout, sys.argv[1] == "--filtered-json", os.environ.get("GO_ACCEPTANCE_TEST"))
            sys.exit(0)
        with Path(sys.argv[1]).open() as report:
            packages, tests = verify(report, Path(sys.argv[2]).read_text().splitlines())
        print(f"PASS: {packages} packages completed; {tests} test/subtest results passed; no skipped test cases")
    except (ValueError, OSError) as error:
        raise SystemExit(str(error)) from error
