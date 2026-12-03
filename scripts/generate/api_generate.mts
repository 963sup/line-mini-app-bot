import { spawnSync } from "node:child_process";
import {
  mkdtempSync,
  rmSync,
  mkdirSync,
  openSync,
  closeSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { cacheFirstProxy, inputFingerprint, publishOutputs } from "./api_generate_state.mts";

import { repositoryDispatch } from "./repository_dispatch.mts";

const root = fileURLToPath(new URL("../../", import.meta.url));
const tempRoot = resolve(root, ".cache/tmp");
mkdirSync(tempRoot, { recursive: true });

function run(command: string, args: string[], cwd = root, env = process.env) {
  const result = spawnSync(command, args, { cwd, env, stdio: "inherit" });
  if (result.error) throw result.error;
  if (result.status !== 0)
    throw new Error(command + " failed (" + (result.signal ?? result.status) + ")");
}

const outputs = [
  ["geolocation.ts", "api/client/src/generated/geolocation.ts"],
  ["schema.ts", "api/client/src/generated/schema.ts"],
  ["api.gen.go", "backend/internal/transport/http/api/generated/public/api.gen.go"],
  ["repository_dispatch.gen.go", "backend/internal/transport/http/api/repository_dispatch.gen.go"],
  ["internal.gen.go", "backend/internal/transport/http/api/generated/worker/api.gen.go"],
] as const;

function generate() {
  const temporary = mkdtempSync(join(tempRoot, "line-api-generate-"));
  try {
    const snapshot = join(temporary, "inputs");
    const fingerprint = inputFingerprint(root, snapshot);
    const go = join(root, "scripts/tooling/go.sh");
    const backend = join(root, "backend");
    const proxy = spawnSync(go, ["env", "-json", "GOPROXY", "GOMODCACHE"], {
      cwd: backend,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "inherit"],
    });
    if (proxy.error) throw proxy.error;
    if (proxy.status !== 0) throw new Error("Cannot read Go module configuration");
    const { GOPROXY: upstream, GOMODCACHE: cache } = JSON.parse(proxy.stdout) as {
      GOPROXY: string;
      GOMODCACHE: string;
    };
    const goEnvVars = { ...process.env, GOPROXY: cacheFirstProxy(cache, upstream) };
    const config = join(snapshot, "api/codegen");
    for (const [spec, goConfig, goOutput] of [
      ["openapi.yaml", "go.yaml", "api.gen.go"],
      ["internal_openapi.yaml", "internal_go.yaml", "internal.gen.go"],
    ]) {
      const source = join(snapshot, "api/contract", spec),
        bundle = join(temporary, spec);
      for (const action of ["lint", "bundle"]) {
        const args = ["exec", "redocly", action, "--config", join(config, "redocly.yaml"), source];
        if (action === "bundle") args.push("-o", bundle);
        run("pnpm", args);
      }
      if (spec === "openapi.yaml")
        run("pnpm", ["exec", "openapi-typescript", bundle, "-o", join(temporary, "schema.ts")]);
      run(
        go,
        [
          "run",
          "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2",
          "-config",
          join(config, goConfig),
          "-o",
          join(temporary, goOutput),
          bundle,
        ],
        backend,
        goEnvVars,
      );
    }
    run("pnpm", [
      "exec",
      "openapi-typescript",
      join(snapshot, "api/diagnostics/openapi.yaml"),
      "-o",
      join(temporary, "geolocation.ts"),
    ]);
    writeFileSync(
      join(temporary, "repository_dispatch.gen.go"),
      repositoryDispatch(
        readFileSync(join(snapshot, "api/contract/capabilities.json"), "utf8"),
        readFileSync(join(temporary, "api.gen.go"), "utf8"),
      ),
    );
    publishOutputs(root, temporary, outputs, process.argv.includes("--check"), fingerprint);
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
}

// flock and this process share the same open file description. Holding the fd
// here serializes publication and checks until generation exits, including on errors.
const lock = openSync(join(tempRoot, "api-generate.lock"), "a");
try {
  const acquired = spawnSync("flock", ["-x", "3"], {
    stdio: ["ignore", "inherit", "inherit", lock],
  });
  if (acquired.error) throw acquired.error;
  if (acquired.status !== 0) throw new Error("Cannot lock API generation");
  generate();
} finally {
  closeSync(lock);
}
