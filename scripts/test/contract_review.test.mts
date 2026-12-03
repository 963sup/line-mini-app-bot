import assert from "node:assert/strict";
import { test } from "node:test";
import { contractFingerprint, contractReview } from "../contract/check_compatibility.mts";

test("review joins historical and candidate evidence and preserves the exact approval gate", () => {
  const old = { operationId: "readOld", responses: { 200: {} } };
  const next = { operationId: "readNew", responses: { 204: {} } };
  const before = { paths: { "/item": { get: old }, "/gone": { post: old } } };
  const after = { paths: { "/item": { get: next }, "/new": { put: next } } };
  const evidence = {
    method: "GET",
    path: "/item",
    owner: "item",
    handler: "Read",
    adapter: "item.go",
    core: "service.go",
    consumers: ["view.ts"],
    specification: "design.md",
    audience: "internal",
    operationId: "readOld",
  };
  const changes = contractReview(
    "worker",
    before,
    after,
    [],
    [evidence],
    [{ ...evidence, operationId: "readNew" }],
  ).changes;
  assert.deepEqual(
    changes.map(({ key, gate }) => [key, gate]),
    [
      ["GET /item", "pending"],
      ["POST /gone", "pending"],
      ["PUT /new", "compatible"],
    ],
  );
  assert.equal(changes[0].before?.evidence?.operationId, "readOld");
  assert.equal(changes[0].after?.evidence?.operationId, "readNew");
  assert.equal(changes[1].after, null);
  assert.deepEqual(changes[1].transition, {
    operation: "POST /gone",
    before: contractFingerprint(old),
    after: contractFingerprint(undefined),
  });
  assert.equal(changes[2].transition, undefined);
  assert.equal(changes[2].before, null);
  const approvals = [
    { operation: "GET /item", before: contractFingerprint(old), after: contractFingerprint(next) },
  ];
  const approved = contractReview("public", before, after, approvals, [evidence], []).changes;
  assert.equal(approved[0].gate, "approved");
  assert.equal(approved[0].after?.fingerprint, approvals[0].after);
  assert.equal(approved[0].before?.evidence, null);
  assert.equal(approved[1].gate, "pending");
});

test("batch review includes changed inherited requirements and compatible query additions, omitting prose", () => {
  const get = { operationId: "browse" };
  const query = { name: "cursor", in: "query", schema: { type: "string" } };
  const before = { paths: { "/items": { get }, "/detail": { get } } };
  const after = {
    security: [],
    paths: {
      "/items": { get: { ...get, parameters: [query] } },
      "/detail": { servers: [], get: { ...get, summary: "Prose" } },
    },
  };
  const changes = contractReview("public", before, after, [], [], []).changes;
  assert.deepEqual(
    changes.map(({ key, gate }) => [key, gate]),
    [
      ["GET /items", "compatible"],
      ["SERVERS /detail", "pending"],
      ["security", "pending"],
    ],
  );
  assert.deepEqual(
    changes[1].scopeOperations?.after.map(({ operation }) => operation),
    ["GET /detail"],
  );
  assert.equal(changes[2].scopeOperations?.after.length, 2);
});

test("worker changes stay pending and document-security fingerprints preserve scheme names", () => {
  const doc = (name: string) => ({
    components: { securitySchemes: { [name]: { type: "http" } } },
    paths: { "/job": { post: { operationId: name } } },
  });
  const before = doc("summary");
  const after = doc("description");
  const approvals = [
    {
      operation: "POST /job",
      before: contractFingerprint(before.paths["/job"].post),
      after: contractFingerprint(after.paths["/job"].post),
    },
  ];
  const report = contractReview("worker", before, after, approvals, [], []);
  assert.notEqual(report.baseFingerprint, report.candidateFingerprint);
  assert.deepEqual(
    report.changes.map(({ key, gate }) => [key, gate]),
    [
      ["POST /job", "pending"],
      ["securitySchemes", "pending"],
    ],
  );
  assert.notEqual(report.changes[1].before?.fingerprint, report.changes[1].after?.fingerprint);
});
