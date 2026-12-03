"""Run development checks for changes since HEAD (or the supplied base revision)."""
import argparse
import os
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[2]


def output(*args):
    return subprocess.check_output(args, cwd=ROOT)


def select(paths):
    environment = os.environ.copy()
    commands = []
    go_files = set()
    api = False
    docs = False
    full = False
    for name in paths:
        path = Path(name)
        if name.startswith("docs/") and path.suffix == ".md":
            docs = True
        elif (path.parent == Path("scripts/generate") and
              (path.name.startswith("api_generate") or path.name.endswith("_dispatch.mts"))) or name in {
                  "scripts/contract/check_dispatch.mts", "scripts/test/check_dispatch.test.mts",
                  "scripts/test/api_generate.test.mts",
              }:
            api = True
        elif name.startswith("backend/") and path.suffix == ".go" and (
            (ROOT / path).is_file() or path.name.endswith(".gen.go")
        ):
            if path.name.endswith(".gen.go"):
                api = True
            go_files.add(path)
        else:
            full = True

    if api:
        commands.append(["pnpm", "api:check"])
    if go_files and not full:
        # Test imports are separate from normal imports in go list.
        template = ('{{.Dir}}\t{{.ImportPath}}\t{{join .Imports " "}}\t'
                    '{{join .TestImports " "}} {{join .XTestImports " "}}')
        rows = output("scripts/tooling/go.sh", "-C", "backend", "list",
                      "-f", template, "./...").decode().splitlines()
        packages = {}
        dirs = {}
        for row in rows:
            directory, package, imports, tests = row.split("\t")
            dirs[Path(directory)] = package
            packages[package] = (set(imports.split()), set(tests.split()))
        if any(ROOT / p.parent not in dirs for p in go_files):
            full = True
        else:
            owners = {dirs[ROOT / p.parent] for p in go_files}
            changed = {dirs[ROOT / p.parent] for p in go_files
                       if not p.name.endswith("_test.go")}
            while True:
                dependents = {pkg for pkg, (imports, _) in packages.items() if imports & changed}
                if dependents <= changed:
                    break
                changed.update(dependents)
            targets = owners | changed | {pkg for pkg, (_, tests) in packages.items()
                                          if tests & changed}
            if any("MINIAPP_BROWSER_EXPORT" in test.read_text()
                   for directory, package in dirs.items() if package in targets
                   for test in directory.glob("*_test.go")):
                environment["MINIAPP_BROWSER_EXPORT"] = str(ROOT / "frontend/miniapp/out")
                commands.append(["pnpm", "--filter", "@repo/miniapp", "build"])
            commands.append(["bash", "scripts/test/firestore_emulator.sh", *sorted(targets)])
    if docs:
        commands.append(["pnpm", "docs:check"])
    if full:
        commands = [["pnpm", "verify:full"]]
    return commands, environment


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", default="HEAD")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--path", action="append", help="check only this repository-relative path (repeatable)")
    options = parser.parse_args()
    revision = output("git", "rev-parse", "--verify", "--end-of-options",
                      options.base + "^{commit}").decode().strip()
    paths = set(options.path) if options.path else set(os.fsdecode(name) for name in (
        output("git", "diff", "--no-renames", "--name-only", "-z", revision, "--") +
        output("git", "ls-files", "--others", "--exclude-standard", "-z")
    ).split(b"\0") if name)
    commands, environment = select(paths)
    if not commands:
        print("No changed files.")
    for command in commands:
        print("+", *command, flush=True)
        if not options.dry_run:
            subprocess.run(command, cwd=ROOT, env=environment, check=True)


if __name__ == "__main__":
    main()
