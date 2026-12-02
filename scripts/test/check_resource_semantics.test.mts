import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync, readdirSync } from "node:fs";
import {
  checkResourceSemantics,
  type ResourceEntry,
} from "../contract/check_resource_semantics.mts";

const resource: ResourceEntry = {
  entity: "PunchResponse",
  collection: "punches",
  path: "/punches",
  owner: "attendance.punch",
  kind: "command-result",
};
const owners = { "attendance.punch": {}, other: {} };
const operations = [{ path: "/punches", owner: "attendance.punch" }];

test("a command result keeps its existing public type and route", () => {
  assert.doesNotThrow(() => checkResourceSemantics([resource], owners, operations));
});

test("resource ownership must match its actual operation", () => {
  assert.throws(
    () => checkResourceSemantics([{ ...resource, owner: "other" }], owners, operations),
    /differs/,
  );
  assert.throws(
    () => checkResourceSemantics([{ ...resource, owner: "missing" }], owners, operations),
    /Unknown resource owner/,
  );
});

test("unknown representations and duplicate routes fail closed", () => {
  assert.throws(
    () =>
      checkResourceSemantics(
        [{ ...resource, kind: "aggregate" as ResourceEntry["kind"] }],
        owners,
        operations,
      ),
    /Unknown resource representation/,
  );
  assert.throws(
    () => checkResourceSemantics([resource, resource], owners, operations),
    /Duplicate/,
  );
});

test("Project owner routes share the owner kind and ID used by the response and copy source", () => {
  const directory = new URL("../../api/contract/project/", import.meta.url);
  const read = (name: string) => JSON.parse(readFileSync(new URL(name, directory), "utf8"));
  const { schemas, parameters } = read("projects.yaml").components;
  const ownerIdRef = { $ref: "../common/ownership.yaml#/components/schemas/OwnerId" };
  assert.deepEqual(schemas.ProjectOwnerId, ownerIdRef);
  const ownership = read("../common/ownership.yaml");
  const id = new RegExp(ownership.components.schemas.OwnerId.pattern);
  const repository = read("../repository/repositories.yaml");
  const list = repository.paths["/api/v1/repositories"].get;
  const ownerFilter = list.parameters.find(
    (parameter: { name?: string }) => parameter.name === "ownerId",
  );
  assert.deepEqual(ownerFilter.schema, ownerIdRef);
  assert.ok(id.test("12345678-aaaa-4aaa-8aaa-aaaaaaaaaaaa"));
  assert.ok(!id.test("U" + "a".repeat(32)));
  assert.ok(!id.test("a".repeat(32)));
  assert.deepEqual(schemas.Project.properties.ownerId, parameters.ProjectOwnerIdPath.schema);
  const copy = read("owner_projects.yaml").components.schemas;
  const copies = Object.values(copy) as {
    properties?: { copyFrom?: { properties: { ownerId: unknown } } };
  }[];
  assert.deepEqual(
    copies.flatMap((s) =>
      s.properties?.copyFrom ? [s.properties.copyFrom.properties.ownerId] : [],
    ),
    [{ $ref: "./projects.yaml#/components/schemas/ProjectOwnerId" }],
  );
  for (const name of readdirSync(directory).filter((name) => name.endsWith(".yaml"))) {
    const paths = read(name).paths ?? {};
    for (const [path, methods] of Object.entries(paths)) {
      if (!path.includes("/{ownerType}/{ownerId}/")) continue;
      for (const op of Object.values(
        methods as Record<string, { parameters: { $ref?: string }[] }>,
      )) {
        for (const param of ["ProjectOwnerTypePath", "ProjectOwnerIdPath"]) {
          assert.ok(
            op.parameters.some((p) => p.$ref === "./projects.yaml#/components/parameters/" + param),
            path,
          );
        }
      }
    }
  }
});
