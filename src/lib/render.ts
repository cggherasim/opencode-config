import fs from "node:fs";
import path from "node:path";

import type { ResolvedProfile } from "./assets.js";
import { KitError } from "./errors.js";
import { stringifyConfig } from "./json.js";

export function writeResolvedProfile(resolved: ResolvedProfile, outDir: string): void {
  const root = path.resolve(outDir);
  fs.mkdirSync(root, { recursive: true });

  fs.writeFileSync(path.join(root, "opencode.json"), stringifyConfig(resolved.config), "utf8");

  for (const [relative, file] of [...resolved.files.entries()].sort(([a], [b]) =>
    a.localeCompare(b),
  )) {
    const destination = path.resolve(root, relative);
    if (!destination.startsWith(`${root}${path.sep}`)) {
      throw new KitError(`Resolved file escapes output directory: ${relative}`);
    }
    fs.mkdirSync(path.dirname(destination), { recursive: true });
    fs.copyFileSync(file.sourcePath, destination);
    fs.chmodSync(destination, file.mode);
  }
}

export function directoryIsEmpty(dirPath: string): boolean {
  return fs.readdirSync(dirPath).length === 0;
}
