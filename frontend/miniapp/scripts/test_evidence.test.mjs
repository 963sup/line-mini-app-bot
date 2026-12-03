import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const reporter = fileURLToPath(new URL("./test_evidence.mjs", import.meta.url));
test("the package gate distinguishes executed cases from skipped cases and file wrappers", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "miniapp-test-evidence-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const path = join(dir, "probe.test.mjs");
  const env = { ...process.env };
  delete env.NODE_TEST_CONTEXT;
  for (const [name, code, filter, passed, status] of [
    ["empty file", "", [], 0, 1],
    ["empty suite", 'describe("suite", () => {});', [], 0, 1],
    ["skip and todo", 'test.skip("skip", () => {}); test.todo("todo");', [], 0, 1],
    ["unmatched filter", 'test("one", () => {});', ["--test-name-pattern=absent"], 0, 1],
    ["executed case", 'test.skip("skip"); test("one", () => {});', [], 1, 0],
    ["failed sibling", 'test("one", () => {}); test("broken", () => assert.fail());', [], 1, 1],
  ]) {
    await writeFile(
      path,
      `import {test,describe} from "node:test"; import assert from "node:assert/strict"; ${code}`,
    );
    const run = spawnSync(
      process.execPath,
      ["--test", "--test-reporter", reporter, ...filter, path],
      { encoding: "utf8", env },
    );
    assert.ifError(run.error);
    assert.equal(run.status, status, `${name}: ${run.stdout}\n${run.stderr}`);
    assert.match(run.stdout, new RegExp(`executed passing tests: ${passed}\\b`), name);
  }
});
