import assert from "node:assert/strict";
import { test } from "node:test";
import { incompatibleOperations } from "../contract/check_compatibility.mts";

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
