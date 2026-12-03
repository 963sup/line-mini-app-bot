import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import {
  cacheFirstProxy,
  inputFingerprint,
  publishOutputs,
} from "../generate/api_generate_state.mts";

test("Go module cache is tried before the configured proxy with its fallback policy intact", () => {
  assert.equal(
    cacheFirstProxy("/tmp/module cache", "off"),
    "file:///tmp/module%20cache/cache/download,off",
  );
  const local = "file:///tmp/modules/cache/download";
  assert.equal(cacheFirstProxy("/tmp/modules", local + ",off"), local + ",off");
  const delayed = "https://upstream.test," + local;
  assert.equal(cacheFirstProxy("/tmp/modules", delayed), local + "," + delayed);
  const remote = "https://proxy.example.test|direct";
  assert.equal(
    cacheFirstProxy("/tmp/modules", remote),
    "file:///tmp/modules/cache/download," + remote,
  );
});
test("generation reads one snapshot and rejects modified, added or removed sources before publishing", (t) => {
  const root = mkdtempSync(join(tmpdir(), "codegen-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const dir of ["api/contract", "api/codegen", "api/diagnostics", "output"])
    mkdirSync(join(root, dir), { recursive: true });
  const source = join(root, "api/contract/openapi.yaml"),
    extra = join(root, "api/diagnostics/added.yaml"),
    tmp = join(root, "output"),
    snapshot = join(tmp, "inputs");
  writeFileSync(source, "initial");
  const initial = inputFingerprint(root, snapshot);
  const outputs = [["client", "generated"]] as const;
  writeFileSync(join(tmp, "client"), "new");
  writeFileSync(join(root, "generated"), "previous");
  for (const mutate of [
    () => writeFileSync(source, "changed"),
    () => writeFileSync(extra, "another spec"),
    () => rmSync(source),
  ]) {
    mutate();
    assert.throws(() => publishOutputs(root, tmp, outputs, false, initial), /inputs changed/);
    assert.equal(readFileSync(join(root, "generated"), "utf8"), "previous");
    assert.equal(readFileSync(join(snapshot, "api/contract/openapi.yaml"), "utf8"), "initial");
    writeFileSync(source, "initial");
    rmSync(extra, { force: true });
  }
  assert.throws(() => publishOutputs(root, tmp, outputs, true, initial), /stale/);
  assert.equal(readFileSync(join(root, "generated"), "utf8"), "previous");
  // Updating an input as the last output simulates drift within the publication window.
  writeFileSync(join(tmp, "mutated.yaml"), "changed");
  assert.throws(
    () =>
      publishOutputs(
        root,
        tmp,
        [...outputs, ["mutated.yaml", "api/contract/openapi.yaml"]],
        false,
        initial,
      ),
    /inputs changed/,
  );
  assert.equal(readFileSync(source, "utf8"), "initial");
  assert.equal(readFileSync(join(root, "generated"), "utf8"), "previous");
  writeFileSync(join(tmp, "client"), "new");
  // The second target cannot be created beneath an existing plain file.
  assert.throws(() =>
    publishOutputs(root, tmp, [...outputs, ["missing", "generated/sub"]], false, initial),
  );
  assert.equal(readFileSync(join(root, "generated"), "utf8"), "previous");
  assert.equal(existsSync(join(root, "generated/sub")), false);
});
