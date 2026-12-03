import { createHash } from "node:crypto";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, relative } from "node:path";
import { pathToFileURL } from "node:url";

const inputDirectories = ["api/contract", "api/codegen", "api/diagnostics"];

// Use the exact same bytes for linting, bundling and both language generators.
export function inputFingerprint(root: string, snapshot?: string): string {
  const hash = createHash("sha256");
  for (const dir of inputDirectories) {
    const entries = readdirSync(join(root, dir), { recursive: true, withFileTypes: true });
    const files = entries
      .filter(
        (entry) =>
          entry.isFile() &&
          (entry.name.endsWith(".yaml") ||
            (dir === "api/contract" && entry.name === "capabilities.json")),
      )
      .map((entry) => relative(root, join(entry.parentPath, entry.name)))
      .sort();
    for (const file of files) {
      const content = readFileSync(join(root, file));
      hash.update(JSON.stringify([file, content.length])).update(content);
      if (snapshot) {
        const dest = join(snapshot, file);
        mkdirSync(dirname(dest), { recursive: true });
        writeFileSync(dest, content);
      }
    }
  }
  return hash.digest("hex");
}

export function cacheFirstProxy(cache: string, upstream: string): string {
  const local = pathToFileURL(join(cache, "cache/download")).href;
  return upstream.split(/[,|]/, 1)[0] === local ? upstream : local + "," + upstream;
}

export function publishOutputs(
  root: string,
  temporary: string,
  outputs: readonly (readonly [string, string])[],
  check: boolean,
  fingerprint: string,
) {
  const verify = () => {
    if (inputFingerprint(root) !== fingerprint)
      throw new Error(
        "API generator inputs changed during generation. Retry with the current contracts.",
      );
  };
  verify();
  const changed = outputs.filter(
    ([file, target]) =>
      !existsSync(join(root, target)) ||
      !readFileSync(join(temporary, file)).equals(readFileSync(join(root, target))),
  );
  if (check && changed.length) throw new Error("Generated file is stale: " + changed[0][1]);
  const published: { target: string; backup?: string }[] = [];
  try {
    for (const [file, target] of changed) {
      const dest = join(root, target);
      mkdirSync(dirname(dest), { recursive: true });
      const backup = existsSync(dest) ? join(temporary, file + ".previous") : undefined;
      if (backup) copyFileSync(dest, backup);
      renameSync(join(temporary, file), dest);
      published.push({ target: dest, backup });
    }
    verify();
  } catch (error) {
    for (const { target, backup } of published.reverse()) {
      if (backup) renameSync(backup, target);
      else rmSync(target, { force: true });
    }
    throw error;
  }
}
