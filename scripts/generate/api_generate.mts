import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, copyFileSync, mkdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
const root = fileURLToPath(new URL("../../", import.meta.url));
const tempRoot = resolve(root, ".cache/tmp");
mkdirSync(tempRoot, { recursive: true });
const temporary = mkdtempSync(join(tempRoot, "line-api-generate-"));
const check = process.argv.includes("--check");
function run(command: string, args: string[], cwd = root) {
  const result = spawnSync(command, args, { cwd, stdio: "inherit" });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`${command} failed (${result.status})`);
}
try {
  run("pnpm", [
    "exec",
    "redocly",
    "lint",
    "--config",
    "api/codegen/redocly.yaml",
    "api/contract/openapi.yaml",
  ]);
  run("pnpm", [
    "exec",
    "redocly",
    "bundle",
    "--config",
    "api/codegen/redocly.yaml",
    "api/contract/openapi.yaml",
    "-o",
    join(temporary, "openapi.yaml"),
  ]);
  run("pnpm", [
    "exec",
    "openapi-typescript",
    join(temporary, "openapi.yaml"),
    "-o",
    join(temporary, "schema.ts"),
  ]);
  run(
    join(root, "scripts/tooling/go.sh"),
    [
      "run",
      "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2",
      "-config",
      resolve(root, "api/codegen/go.yaml"),
      "-o",
      join(temporary, "api.gen.go"),
      join(temporary, "openapi.yaml"),
    ],
    join(root, "backend"),
  );
  run("pnpm", [
    "exec",
    "redocly",
    "lint",
    "--config",
    "api/codegen/redocly.yaml",
    "api/contract/internal_openapi.yaml",
  ]);
  run("pnpm", [
    "exec",
    "redocly",
    "bundle",
    "--config",
    "api/codegen/redocly.yaml",
    "api/contract/internal_openapi.yaml",
    "-o",
    join(temporary, "internal_openapi.yaml"),
  ]);
  run(
    join(root, "scripts/tooling/go.sh"),
    [
      "run",
      "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2",
      "-config",
      resolve(root, "api/codegen/internal_go.yaml"),
      "-o",
      join(temporary, "internal.gen.go"),
      join(temporary, "internal_openapi.yaml"),
    ],
    join(root, "backend"),
  );
  run("pnpm", [
    "exec",
    "openapi-typescript",
    "api/diagnostics/openapi.yaml",
    "-o",
    join(temporary, "geolocation.ts"),
  ]);
  for (const [file, target] of [
    ["geolocation.ts", "api/client/src/generated/geolocation.ts"],
    ["schema.ts", "api/client/src/generated/schema.ts"],
    ["api.gen.go", "backend/internal/transport/http/api/generated/public/api.gen.go"],
    ["internal.gen.go", "backend/internal/transport/http/api/generated/worker/api.gen.go"],
  ]) {
    if (check) {
      if (!readFileSync(join(temporary, file)).equals(readFileSync(join(root, target))))
        throw new Error(`Generated file is stale: ${target}`);
    } else {
      mkdirSync(dirname(join(root, target)), { recursive: true });
      copyFileSync(join(temporary, file), join(root, target));
    }
  }
} finally {
  rmSync(temporary, { recursive: true, force: true });
}
