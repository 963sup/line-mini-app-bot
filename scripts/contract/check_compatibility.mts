import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const ignored = new Set(["description", "summary", "example", "examples", "externalDocs", "tags"]);
function normalize(value: unknown, preserveKeys = false, literal = false): unknown {
  if (Array.isArray(value)) return value.map((entry) => normalize(entry, preserveKeys, literal));
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.entries(value)
        .filter(([key]) => literal || preserveKeys || !ignored.has(key))
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([key, entry]) => [
          key,
          normalize(
            entry,
            [
              "security",
              "properties",
              "schemas",
              "responses",
              "headers",
              "content",
              "encoding",
              "securitySchemes",
              "paths",
              "$defs",
            ].includes(key),
            literal || (!preserveKeys && ["const", "default", "enum"].includes(key)),
          ),
        ]),
    );
  return value;
}
type QueryParameter = {
  in?: string;
  name?: string;
  required?: boolean;
  schema?: { type?: string; default?: unknown };
  content?: unknown;
};
// Existing callers may omit a newly introduced optional query parameter.
function existingRequestSurface(before: unknown, after: unknown): unknown {
  if (!before || typeof before !== "object" || !after || typeof after !== "object") return after;
  const previous = (before as { parameters?: QueryParameter[] }).parameters ?? [];
  const next = (after as { parameters?: QueryParameter[] }).parameters;
  if (!Array.isArray(next) || !Array.isArray(previous)) return after;
  const parameters = next.filter(
    (param) =>
      !param ||
      param.in !== "query" ||
      typeof param.name !== "string" ||
      param.required === true ||
      !["string", "number", "integer", "boolean"].includes(param.schema?.type ?? "") ||
      param.schema?.default !== undefined ||
      param.content !== undefined ||
      previous.some((old) => old?.in === "query" && old.name === param.name),
  );
  const result: { parameters?: QueryParameter[] } = { ...after, parameters };
  if (!parameters.length && !("parameters" in before)) delete result.parameters;
  return result;
}

type Document = {
  paths?: Record<string, Record<string, unknown>>;
  security?: unknown;
  servers?: unknown;
  components?: { securitySchemes?: unknown };
};
type ApprovedChange = { operation: string; before: string; after: string };

export function contractFingerprint(value: unknown): string {
  return createHash("sha256")
    .update(JSON.stringify(normalize(value)) ?? "undefined")
    .digest("hex");
}

export function incompatibleOperations(
  before: Document,
  after: Document,
  approvals: readonly ApprovedChange[] = [],
  onApproval?: (operation: string) => void,
  onPendingOperation?: (change: ApprovedChange) => void,
): string[] {
  const changes: string[] = [];
  const same = (a: unknown, b: unknown) =>
    JSON.stringify(normalize(a)) === JSON.stringify(normalize(b));
  for (const key of ["security", "servers"] as const)
    if (!same({ [key]: before[key] }, { [key]: after[key] })) changes.push(key);
  if (
    !same(
      { securitySchemes: before.components?.securitySchemes },
      { securitySchemes: after.components?.securitySchemes },
    )
  )
    changes.push("securitySchemes");
  for (const [path, item] of Object.entries(before.paths || {})) {
    // A new path-level parameter or server applies to every existing operation.
    for (const key of ["parameters", "servers"]) {
      if (!(key in item) && after.paths?.[path]?.[key] !== undefined)
        changes.push(key.toUpperCase() + " " + path);
    }
    for (const [method, operation] of Object.entries(item)) {
      // OpenAPI path item prose does not affect any operation.
      if (method === "summary" || method === "description") continue;
      const next = after.paths?.[path]?.[method];
      if (same(operation, item.parameters ? next : existingRequestSurface(operation, next)))
        continue;
      const key = `${method.toUpperCase()} ${path}`;
      if (
        approvals.some(
          (approval) =>
            approval.operation === key &&
            approval.before === contractFingerprint(operation) &&
            approval.after === contractFingerprint(next),
        )
      ) {
        onApproval?.(key);
        continue;
      }
      onPendingOperation?.({
        operation: key,
        before: contractFingerprint(operation),
        after: contractFingerprint(next),
      });
      changes.push(key);
    }
  }
  return changes;
}

type Audience = "public" | "worker";
type Evidence = {
  audience: string;
  method: string;
  path: string;
  operationId: string;
  owner: string;
  specification: string;
  adapter: string;
  handler: string;
  core: string;
  consumers: string[];
};

const methods = new Set(["get", "post", "put", "patch", "delete", "options", "head", "trace"]);

// This inventory also records compatible additions. Only the compatibility gate decides approvals.
export function contractReview(
  audience: Audience,
  before: Document,
  after: Document,
  approvals: readonly ApprovedChange[],
  baseEvidence: readonly Evidence[],
  currentEvidence: readonly Evidence[],
) {
  const approved = new Set<string>();
  const transitions = new Map<string, ApprovedChange>();
  const pending = new Set(
    incompatibleOperations(
      before,
      after,
      audience === "public" ? approvals : [],
      (key) => approved.add(key),
      (change) => transitions.set(change.operation, change),
    ),
  );
  function surface(doc: Document, evidence: readonly Evidence[]) {
    const entries = new Map<
      string,
      { fingerprint: string; operationId: string | null; evidence: Evidence | null }
    >();
    const capture = (key: string, value: unknown, method?: string, path?: string) => {
      if (value === undefined) return;
      const id =
        method &&
        typeof value === "object" &&
        value !== null &&
        "operationId" in value &&
        typeof value.operationId === "string"
          ? value.operationId
          : null;
      const source = id
        ? evidence.find(
            (entry) =>
              entry.audience === (audience === "public" ? "public" : "internal") &&
              entry.operationId === id &&
              entry.path === path &&
              entry.method === method?.toUpperCase(),
          )
        : undefined;
      entries.set(key, {
        fingerprint: contractFingerprint(path === undefined ? { [key]: value } : value),
        operationId: id,
        evidence: source ?? null,
      });
    };
    capture("security", doc.security);
    capture("servers", doc.servers);
    capture("securitySchemes", doc.components?.securitySchemes);
    for (const [path, item] of Object.entries(doc.paths ?? {})) {
      for (const [method, value] of Object.entries(item)) {
        if (["description", "summary"].includes(method)) continue;
        capture(
          method.toUpperCase() + " " + path,
          value,
          methods.has(method) ? method : undefined,
          path,
        );
      }
    }
    return entries;
  }
  const previous = surface(before, baseEvidence);
  const current = surface(after, currentEvidence);
  const changes = [];
  for (const key of [...new Set([...previous.keys(), ...current.keys()])].sort()) {
    const old = previous.get(key) ?? null;
    const next = current.get(key) ?? null;
    if (old?.fingerprint === next?.fingerprint && !pending.has(key)) continue;
    const gate = pending.has(key) ? "pending" : approved.has(key) ? "approved" : "compatible";
    // Shared declarations have no operationId of their own. Attach the operations
    // in their review scope so the reviewer can inspect inheritance and overrides.
    const isOperation = methods.has(key.split(" ", 1)[0].toLowerCase());
    const scopedOperations = (entries: typeof previous) =>
      [...entries.entries()]
        .filter(
          ([route, entry]) =>
            entry.operationId !== null &&
            (!key.includes(" ") || route.slice(route.indexOf(" ")) === key.slice(key.indexOf(" "))),
        )
        .map(([operation, entry]) => ({
          operation,
          operationId: entry.operationId,
          evidence: entry.evidence,
        }));
    changes.push({
      key,
      gate,
      before: old,
      after: next,
      transition: transitions.get(key),
      ...(isOperation
        ? {}
        : {
            scopeOperations: {
              before: scopedOperations(previous),
              after: scopedOperations(current),
            },
          }),
    });
  }
  return {
    audience,
    baseFingerprint: contractFingerprint(before),
    candidateFingerprint: contractFingerprint(after),
    changes,
  };
}

function readEvidence(directory: string): Evidence[] {
  const catalog = join(directory, "api/contract/capabilities.json");
  return existsSync(catalog) ? JSON.parse(readFileSync(catalog, "utf8")).operations : [];
}

function run(command: string, args: string[], cwd = root, input?: Buffer): Buffer {
  const result = spawnSync(command, args, { cwd, input, maxBuffer: 64 * 1024 * 1024 });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`${command} failed: ${result.stderr.toString()}`);
  return result.stdout;
}
function main() {
  const base = process.argv[process.argv.indexOf("--base") + 1];
  if (!process.argv.includes("--base") || !base || base.startsWith("-"))
    throw new Error("Specify --base <Git commit>; no implicit compatibility baseline");
  const audience = process.argv.includes("--audience")
    ? process.argv[process.argv.indexOf("--audience") + 1]
    : "both";
  if (!["public", "worker", "both"].includes(audience))
    throw new Error("--audience must be public, worker, or both");
  const contracts =
    audience === "public"
      ? ["openapi"]
      : audience === "worker"
        ? ["internal_openapi"]
        : ["openapi", "internal_openapi"];
  const sha = run("git", ["rev-parse", "--verify", `${base}^{commit}`])
    .toString()
    .trim();
  const tempRoot = resolve(root, ".cache/tmp");
  mkdirSync(tempRoot, { recursive: true });
  const temporary = mkdtempSync(join(tempRoot, "api-compatibility-"));
  try {
    run("tar", ["-x", "-C", temporary], root, run("git", ["archive", sha, "api/contract"]));
    const pending: string[] = [];
    const review = process.argv.includes("--review-report");
    const reports: ReturnType<typeof contractReview>[] = [];
    const baseEvidence = review ? readEvidence(temporary) : [];
    const currentEvidence = review ? readEvidence(root) : [];
    for (const entry of contracts) {
      const baseline = join(temporary, "api/contract", `${entry}.yaml`);
      const documents = [
        entry === "internal_openapi" && !existsSync(baseline)
          ? join(temporary, "api/contract/internal-openapi.yaml")
          : baseline,
        join(root, "api/contract", `${entry}.yaml`),
      ].map((source, index) => {
        const output = join(temporary, `${entry}-${index}.json`);
        run("pnpm", [
          "exec",
          "redocly",
          "bundle",
          "--config",
          "api/codegen/redocly.yaml",
          "--dereferenced",
          "--ext",
          "json",
          source,
          "-o",
          output,
        ]);
        return JSON.parse(readFileSync(output, "utf8")) as Document;
      });
      const approvals: ApprovedChange[] =
        entry === "openapi"
          ? JSON.parse(
              readFileSync(join(root, "api/contract/approved-public-changes.json"), "utf8"),
            )
          : [];
      if (review) {
        reports.push(
          contractReview(
            entry === "openapi" ? "public" : "worker",
            documents[0],
            documents[1],
            approvals,
            baseEvidence,
            currentEvidence,
          ),
        );
      }
      const fingerprints = new Map<string, string>();
      const changes = incompatibleOperations(
        documents[0],
        documents[1],
        approvals,
        (operation) =>
          (review ? console.error : console.log)(
            `Approved public contract transition against ${sha}: ${operation}`,
          ),
        (change) => fingerprints.set(change.operation, `${change.before} -> ${change.after}`),
      );
      if (changes.length)
        pending.push(
          `${entry}:\n${changes.map((key) => (fingerprints.has(key) ? `${key}  ${fingerprints.get(key)}` : key)).join("\n")}`,
        );
    }
    if (review) {
      const candidateHead = run("git", ["rev-parse", "--verify", "HEAD"]).toString().trim();
      console.log(
        JSON.stringify({ schemaVersion: 1, baseCommit: sha, candidateHead, reports }, null, 2),
      );
    }
    if (pending.length)
      throw new Error(
        `Contract changes require compatibility review against ${sha}:\n${pending.join("\n")}`,
      );
    (review ? console.error : console.log)(
      `PASS: supported ${audience} operation checks passed against ${sha}; additive operations and documentation permitted`,
    );
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
}
if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) main();
