import assert from "node:assert/strict";
import { test } from "node:test";
import { contractFingerprint, incompatibleOperations } from "../contract/check_compatibility.mts";

const original = {
  paths: {
    "/items": {
      post: {
        requestBody: {
          schema: {
            type: "object",
            properties: { description: { type: "string" } },
            required: ["description"],
          },
        },
        responses: { "200": { schema: { type: "string", enum: ["a", "b"] } } },
      },
    },
  },
};
test("adding an operation and changing prose preserves existing contract", () => {
  const after = structuredClone(original);
  Object.assign(after.paths, { "/new": { get: { description: "new" } } });
  Object.assign(after.paths["/items"].post, { summary: "new prose" });
  assert.deepEqual(incompatibleOperations(original, after), []);
});
test("path item prose can change while the underlying operation stays protected", () => {
  const before = { paths: { "/items": { summary: "List", description: "Items", get: {} } } };
  assert.deepEqual(incompatibleOperations(before, { paths: { "/items": { get: {} } } }), []);
  assert.deepEqual(incompatibleOperations(before, { paths: {} }), ["GET /items"]);
});
test("removed operations, changed fields named description and response enums fail closed", () => {
  assert.deepEqual(incompatibleOperations(original, { paths: {} }), ["POST /items"]);
  const field = structuredClone(original);
  field.paths["/items"].post.requestBody.schema.properties.description.type = "number";
  assert.deepEqual(incompatibleOperations(original, field), ["POST /items"]);
  const response = structuredClone(original);
  response.paths["/items"].post.responses["200"].schema.enum.pop();
  assert.deepEqual(incompatibleOperations(original, response), ["POST /items"]);
});
test("authentication changes are compared even without operation changes", () => {
  assert.deepEqual(incompatibleOperations({ security: [{ bearer: [] }] }, { security: [] }), [
    "security",
  ]);
  assert.deepEqual(
    incompatibleOperations({ components: { securitySchemes: { bearer: { type: "http" } } } }, {}),
    ["securitySchemes"],
  );
});

test("optional query input permits old requests while required or defaulted input needs review", () => {
  const doc = (param?: object) => ({
    paths: { "/items": { get: param ? { parameters: [param] } : {} } },
  });
  const query = { in: "query", name: "filter", schema: { type: "string" } };
  assert.deepEqual(incompatibleOperations(doc(), doc(query)), []);
  for (const param of [
    { ...query, required: true },
    { ...query, schema: { type: "string", default: "active" } },
  ])
    assert.deepEqual(incompatibleOperations(doc(), doc(param)), ["GET /items"]);
  assert.deepEqual(incompatibleOperations(doc(query), doc()), ["GET /items"]);
});

test("new inherited request obligations and server overrides require review", () => {
  const before = { paths: { "/items": { get: {} } } };
  const parameters = [{ in: "header", name: "x-version", required: true }];
  const servers = [{ url: "https://example.com" }];
  const after = { paths: { "/items": { get: {}, parameters, servers } } };
  assert.deepEqual(incompatibleOperations(before, after), ["PARAMETERS /items", "SERVERS /items"]);
});

test("an approved transition matches only the exact before and after operation", () => {
  const after = structuredClone(original);
  after.paths["/items"].post.requestBody.schema.required.push("other");
  const approvals = [
    {
      operation: "POST /items",
      before: contractFingerprint(original.paths["/items"].post),
      after: contractFingerprint(after.paths["/items"].post),
    },
  ];
  const accepted: string[] = [];
  assert.deepEqual(
    incompatibleOperations(original, after, approvals, (key) => accepted.push(key)),
    [],
  );
  assert.deepEqual(accepted, ["POST /items"]);
  const pending: typeof approvals = [];
  assert.deepEqual(
    incompatibleOperations(original, after, [], undefined, (change) => pending.push(change)),
    ["POST /items"],
  );
  assert.deepEqual(pending, approvals);
  const changedAgain = structuredClone(after);
  changedAgain.paths["/items"].post.responses["200"].schema.enum.pop();
  assert.deepEqual(incompatibleOperations(original, changedAgain, approvals), ["POST /items"]);
  const differentBaseline = structuredClone(original);
  differentBaseline.paths["/items"].post.responses["200"].schema.enum.push("c");
  assert.deepEqual(incompatibleOperations(differentBaseline, after, approvals), ["POST /items"]);
  assert.deepEqual(incompatibleOperations(original, { ...after, security: [] }, approvals), [
    "security",
  ]);
});

test("literal schema values and security scheme names retain keys matching prose keywords", () => {
  const schema = (value: unknown) => ({
    paths: { "/items": { post: { requestBody: { schema: { enum: [value] } } } } },
  });
  assert.deepEqual(
    incompatibleOperations(schema({ description: "one" }), schema({ description: "two" })),
    ["POST /items"],
  );
  assert.deepEqual(incompatibleOperations({ security: [{ tags: [] }] }, { security: [{}] }), [
    "security",
  ]);
  const secured = (required: object[]) => ({
    paths: { "/items": { get: { security: required } } },
  });
  assert.deepEqual(incompatibleOperations(secured([{ tags: [] }]), secured([{}])), ["GET /items"]);
});
