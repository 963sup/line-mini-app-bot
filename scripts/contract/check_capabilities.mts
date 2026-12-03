import assert from "node:assert/strict";
import { readdirSync, readFileSync, realpathSync, statSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { checkDispatch, type DispatchOperation } from "./check_dispatch.mts";

import { checkResourceSemantics, type ResourceEntry } from "./check_resource_semantics.mts";

type Json = null | boolean | number | string | Json[] | { [key: string]: Json };
interface Operation extends DispatchOperation {
  owner: string;
  core: string;
  specification: string;
  consumers: string[];
}
interface Diagnostic {
  operationId: string;
  method: string;
  path: string;
  contract: string;
  adapter: string;
  handler: string;
  specification: string;
  consumers: string[];
}
interface LineEntry {
  owner: string;
  action: string;
  binding: string;
  adapter: string;
  handler: string;
}
interface Inventory {
  schemaVersion: number;
  operations: Operation[];
  capabilities: Record<
    string,
    { contract?: string; core?: string; adapter?: string; document?: string; specification: string }
  >;
  resources: ResourceEntry[];
  operationPaths: Record<string, string>;
  diagnostics: Diagnostic[];
  lineDispatch: {
    wiring: string;
    specification: string;
    earlyCommands: LineEntry[];
    observers: LineEntry[];
    commands: LineEntry[];
  };
  events: {
    owner: string;
    contract: string;
    adapter: string;
    handler: string;
    action: string;
    note: string;
  }[];
}
const root = realpathSync(resolve(import.meta.dirname, "../.."));
const contract = join(root, "api/contract");
const methods = new Set(["get", "post", "put", "patch", "delete", "head", "options", "trace"]);

function source(name: string): string {
  const path = realpathSync(resolve(root, name));
  assert(path.startsWith(root + sep) && statSync(path).isFile(), `Missing source: ${name}`);
  return readFileSync(path, "utf8");
}

function record(value: Json | undefined): Record<string, Json> {
  assert(
    value !== null && typeof value === "object" && !Array.isArray(value),
    "Expected JSON object",
  );
  return value;
}

function* references(value: Json): Generator<string> {
  if (Array.isArray(value)) {
    for (const child of value) yield* references(child);
  } else if (value && typeof value === "object") {
    if (Object.hasOwn(value, "$ref")) {
      assert(typeof value.$ref === "string", "Expected string reference");
      yield value.$ref;
    }
    for (const child of Object.values(value)) yield* references(child);
  }
}

function pointer(value: Json | undefined, fragment: string): Json {
  assert(value !== undefined, "Missing contract document");
  if (!fragment) return value;
  assert(fragment.startsWith("/"), `Invalid JSON pointer: ${fragment}`);
  for (const part of fragment.slice(1).split("/")) {
    const key = part.replaceAll("~1", "/").replaceAll("~0", "~");
    assert(
      value !== null && typeof value === "object" && Object.hasOwn(value, key),
      `Missing JSON pointer: ${fragment}`,
    );
    value = Array.isArray(value) ? value[Number(key)] : value[key];
    assert(value !== undefined, `Missing JSON pointer: ${fragment}`);
  }
  return value;
}

function reference(path: string, ref: string): [string, string] {
  const hash = ref.indexOf("#");
  const file = hash < 0 ? ref : ref.slice(0, hash);
  return [
    file ? realpathSync(resolve(dirname(path), file)) : path,
    hash < 0 ? "" : ref.slice(hash + 1),
  ];
}

function hasHandler(text: string, handler: string): boolean {
  assert(/^[A-Za-z_]\w*$/.test(handler), `Invalid handler name: ${handler}`);
  return new RegExp(String.raw`func\s+(?:\([^)]*\)\s*)?${handler}\(`).test(text);
}

const inventory = JSON.parse(source("api/contract/capabilities.json")) as Inventory;
assert.equal(inventory.schemaVersion, 2, "Unsupported inventory format");
for (const capability of Object.values(inventory.capabilities)) {
  source(capability.specification);
  for (const file of [capability.document, capability.adapter, capability.core]) {
    if (file) source(file);
  }
}
const docs = new Map<string, Json>();
for (const entry of readdirSync(contract, { recursive: true, withFileTypes: true })) {
  if (!entry.isFile() || !entry.name.endsWith(".yaml")) continue;
  const path = realpathSync(join(entry.parentPath, entry.name));
  docs.set(path, JSON.parse(readFileSync(path, "utf8")) as Json);
}
const roots = new Map([
  [join(contract, "openapi.yaml"), "public"],
  [join(contract, "internal_openapi.yaml"), "internal"],
]);
const graph = new Map<string, Set<string>>();
for (const [path, document] of docs) {
  const dependencies = new Set<string>();
  for (const ref of references(document)) {
    const [target, fragment] = reference(path, ref);
    assert(docs.has(target), `External or missing reference: ${path}: ${ref}`);
    pointer(docs.get(target), fragment);
    if (target !== path) dependencies.add(target);
    assert(
      roots.has(path) || !roots.has(target),
      `Capability references composition root: ${path}: ${ref}`,
    );
  }
  graph.set(path, dependencies);
}
const visiting = new Set<string>();
const visited = new Set<string>();
function visit(path: string) {
  assert(!visiting.has(path), `Cyclic contract dependency: ${path}`);
  if (visited.has(path)) return;
  visiting.add(path);
  for (const target of graph.get(path) ?? []) visit(target);
  visiting.delete(path);
  visited.add(path);
}
for (const path of docs.keys()) visit(path);

const operations = new Map<string, [string, string, string, string]>();
function onlyRef(value: Json): string {
  const item = record(value);
  assert(
    Object.keys(item).length === 1 && typeof item.$ref === "string",
    "Expected a reference-only entry in composition root",
  );
  return item.$ref;
}
for (const [path, audience] of roots) {
  const document = record(docs.get(path));
  for (const group of Object.values(record(document.components ?? {}))) {
    for (const item of Object.values(record(group))) onlyRef(item);
  }
  for (const [route, item] of Object.entries(record(document.paths))) {
    const [target, fragment] = reference(path, onlyRef(item));
    for (const [method, operation] of Object.entries(record(pointer(docs.get(target), fragment)))) {
      if (!methods.has(method)) continue;
      const id = record(operation).operationId;
      assert(
        typeof id === "string" && !operations.has(id),
        `Missing or duplicate operationId: ${id}`,
      );
      operations.set(id, [audience, method.toUpperCase(), route, target]);
    }
  }
}

const registered = new Set<string>();
for (const operation of inventory.operations) {
  const id = operation.operationId;
  assert(!registered.has(id), `Duplicate inventory operation: ${id}`);
  registered.add(id);
  const file = inventory.capabilities[operation.owner]?.contract;
  assert(file, `Missing capability contract: ${id}`);
  assert.deepEqual(
    operations.get(id),
    [operation.audience, operation.method, operation.path, realpathSync(resolve(contract, file))],
    `Operation ownership/route mismatch: ${id}`,
  );
  const text = source(operation.adapter);
  assert(hasHandler(text, operation.handler), `Missing adapter method: ${id}`);
  assert(
    !["http.NewServeMux()", "r.URL.Query().Get(", 'r.PathValue("'].some((part) =>
      text.includes(part),
    ),
    `Adapter re-parses generated routing: ${id}`,
  );
  source(operation.core);
  source(operation.specification);
  for (const consumer of operation.consumers) {
    const text = source(consumer);
    assert(
      operation.audience !== "public" || text.includes(`"${operation.path}"`),
      `Stale consumer: ${id}: ${consumer}`,
    );
  }
}
checkDispatch(source, inventory.operations);
assert.deepEqual(registered, new Set(operations.keys()), "Unowned operations");
const owned = Object.values(inventory.capabilities).flatMap((capability) =>
  capability.contract ? [realpathSync(resolve(contract, capability.contract))] : [],
);
assert.deepEqual(
  new Set(docs.keys()),
  new Set([
    ...roots.keys(),
    ...owned,
    join(contract, "common/transport.yaml"),
    join(contract, "common/ownership.yaml"),
  ]),
  "Unclassified contract source (assign its capability first)",
);

checkResourceSemantics(inventory.resources, inventory.capabilities, inventory.operations);
for (const { entity, collection, path } of inventory.resources) {
  assert(
    /^[A-Z]/.test(entity) && entity.toLowerCase() !== collection && collection.endsWith("s"),
    `Review singular entity/plural collection: ${entity}/${collection}`,
  );
  assert.equal(path.split("/").at(-1), collection, `Collection path mismatch: ${path}`);
  assert(
    [...docs.values()].some((doc) =>
      Object.hasOwn(record(record(record(doc).components ?? {}).schemas ?? {}), entity),
    ),
    `Missing resource schema: ${entity}`,
  );
}
const operationRoutes = new Set([...operations.values()].map(([, , route]) => route));
for (const route of Object.keys(inventory.operationPaths)) {
  assert(operationRoutes.has(route), `Missing operation for declared path: ${route}`);
}
for (const [, , route] of operations.values()) {
  assert(
    Object.hasOwn(inventory.operationPaths, route) ||
      inventory.resources.some(({ path }) => route === path || route.startsWith(path + "/")),
    `Unclassified operation path: ${route}`,
  );
}
for (const event of inventory.events) {
  assert(Object.hasOwn(inventory.capabilities, event.owner), "Unknown event capability");
  source(event.contract);
  assert(hasHandler(source(event.adapter), event.handler), "Missing event adapter");
  assert(event.owner && event.action && event.note, "Incomplete event contract");
}

const frontendRoutes = new Map(
  [
    ...inventory.operations.filter(({ audience }) => audience === "public"),
    ...inventory.diagnostics,
  ].map((operation) => [`${operation.method} ${operation.path}`, operation]),
);
for (const operation of inventory.diagnostics) {
  const contractText = source(operation.contract);
  assert(
    contractText.includes(`  ${operation.path}:\n`),
    `Missing diagnostic path: ${operation.path}`,
  );
  assert(
    contractText.includes(`operationId: ${operation.operationId}\n`),
    `Missing diagnostic operation: ${operation.operationId}`,
  );
  const adapter = source(operation.adapter);
  assert(
    hasHandler(adapter, operation.handler),
    `Missing diagnostic handler: ${operation.handler}`,
  );
  assert(
    adapter.includes(`"${operation.method} ${operation.path}"`),
    `Missing diagnostic registration: ${operation.path}`,
  );
  source(operation.specification);
  for (const consumer of operation.consumers) {
    assert(
      source(consumer).includes(`"${operation.path}"`),
      `Stale diagnostic consumer: ${consumer}`,
    );
  }
}
const frontend = join(root, "frontend/miniapp/src");
for (const file of readdirSync(frontend, { recursive: true, withFileTypes: true })) {
  if (!file.isFile() || !/\.tsx?$/.test(file.name)) continue;
  const path = relative(root, join(file.parentPath, file.name));
  const calls = source(path).matchAll(
    /\.\s*(GET|POST|PUT|PATCH|DELETE)\s*\(\s*["'](\/api\/[^"']+)["']/g,
  );
  for (const [, method, route] of calls) {
    const operation = frontendRoutes.get(`${method} ${route}`);
    assert(operation, `Unregistered frontend operation: ${method} ${route} in ${path}`);
    assert(
      operation.consumers.includes(path),
      `Unlisted consumer: ${operation.operationId}: ${path}`,
    );
  }
}

const dispatch = inventory.lineDispatch;
const wiring = source(dispatch.wiring);
source(dispatch.specification);
for (const [stage, entries] of [
  ["EarlyCommands", dispatch.earlyCommands],
  ["Observers", dispatch.observers],
  ["Commands", dispatch.commands],
] as const) {
  const header = new RegExp(`^\\s+${stage}: `, "m").exec(wiring);
  assert(header, `Missing LINE dispatch stage: ${stage}`);
  const start = header.index + header[0].length;
  const end = wiring.indexOf("\n\t\t},", start);
  assert(end > start, `Missing LINE dispatch stage boundary: ${stage}`);
  const lines = wiring.slice(start, end).trim().split("\n").slice(1);
  assert.equal(lines.length, entries.length, `LINE dispatch count differs: ${stage}`);
  for (const [index, entry] of entries.entries()) {
    assert(
      Object.hasOwn(inventory.capabilities, entry.owner) || entry.owner === "navigation",
      `Unknown LINE owner: ${entry.owner}`,
    );
    assert(
      entry.action && hasHandler(source(entry.adapter), entry.handler),
      `Missing LINE handler: ${entry.action}`,
    );
    assert(
      lines[index]?.includes(entry.binding),
      `LINE dispatch differs: ${stage}/${entry.action}`,
    );
  }
}
console.log(
  `PASS: ${operations.size} operations, ${inventory.diagnostics.length} diagnostics, ${docs.size} contract sources, ${inventory.events.length} event entries, ${dispatch.earlyCommands.length + dispatch.observers.length + dispatch.commands.length} LINE dispatch entries; ownership, consumers, references, naming and dispatch`,
);
