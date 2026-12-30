import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

import { KitError } from "./errors.js";

const IGNORED_NAMES = new Set(["__pycache__", ".DS_Store"]);
const IGNORED_SUFFIXES = new Set([".pyc", ".pyo"]);

export interface DriftOptions {
  assetsRoot: string;
  upstreamDir: string;
  record?: boolean;
  quiet?: boolean;
}

export interface DriftSkill {
  name: string;
  missing: string[];
  added: string[];
  changed: string[];
}

export interface DriftResult {
  drift: DriftSkill[];
  messages: string[];
  recorded: string[];
  ok: boolean;
}

interface ManifestSkill {
  source?: string;
  sourceUrl?: string;
  upstreamPath?: string;
  localChanges?: string;
  snapshotFiles?: Record<string, string>;
}

interface DriftManifest {
  version: number;
  capturedAt?: string;
  skills: Record<string, ManifestSkill>;
}

function iterFiles(dir: string): Array<{ relative: string; path: string }> {
  const output: Array<{ relative: string; path: string }> = [];
  const walk = (current: string, prefix: string): void => {
    const entries = fs.readdirSync(current, { withFileTypes: true }).sort((a, b) =>
      a.name.localeCompare(b.name),
    );
    for (const entry of entries) {
      if (IGNORED_NAMES.has(entry.name)) {
        continue;
      }
      const full = path.join(current, entry.name);
      const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
      if (entry.isDirectory()) {
        walk(full, rel);
      } else if (entry.isFile()) {
        if (IGNORED_SUFFIXES.has(path.extname(entry.name))) {
          continue;
        }
        output.push({ relative: rel, path: full });
      }
    }
  };
  walk(dir, "");
  return output;
}

function hashFiles(dir: string): Map<string, string> {
  const hashes = new Map<string, string>();
  for (const file of iterFiles(dir)) {
    const digest = crypto.createHash("sha256").update(fs.readFileSync(file.path)).digest("hex");
    hashes.set(file.relative, digest);
  }
  return hashes;
}

function compare(
  expected: Record<string, string>,
  actual: Map<string, string>,
): { missing: string[]; added: string[]; changed: string[] } {
  const expectedKeys = new Set(Object.keys(expected));
  const actualKeys = new Set(actual.keys());
  const missing = [...expectedKeys].filter((key) => !actualKeys.has(key)).sort();
  const added = [...actualKeys].filter((key) => !expectedKeys.has(key)).sort();
  const changed = [...expectedKeys]
    .filter((key) => actualKeys.has(key) && expected[key] !== actual.get(key))
    .sort();
  return { missing, added, changed };
}

export function checkDrift(options: DriftOptions): DriftResult {
  const manifestPath = path.join(options.assetsRoot, "components", "skills-overrides", "manifest.json");
  const overridesDir = path.join(options.assetsRoot, "components", "skills-overrides", "files", "skills");
  if (!fs.existsSync(manifestPath)) {
    throw new KitError(`Skill drift manifest not found: ${manifestPath}`);
  }
  let manifest: DriftManifest;
  try {
    manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8")) as DriftManifest;
  } catch (error) {
    throw new KitError(`Invalid drift manifest ${manifestPath}: ${(error as Error).message}`);
  }
  if (!manifest || typeof manifest !== "object" || typeof manifest.skills !== "object" || manifest.skills === null) {
    throw new KitError(`Invalid drift manifest ${manifestPath}: missing skills map`);
  }

  const overrideNames = fs.existsSync(overridesDir)
    ? fs
        .readdirSync(overridesDir, { withFileTypes: true })
        .filter((entry) => entry.isDirectory() && !entry.name.startsWith("."))
        .map((entry) => entry.name)
        .sort()
    : [];
  const manifestNames = Object.keys(manifest.skills).sort();
  const missingEntries = overrideNames.filter((name) => !manifestNames.includes(name));
  const missingOverrides = manifestNames.filter((name) => !overrideNames.includes(name));
  if (missingEntries.length > 0 || missingOverrides.length > 0) {
    const parts: string[] = [];
    if (missingEntries.length) parts.push(`override directories missing from manifest: ${missingEntries.join(", ")}`);
    if (missingOverrides.length) parts.push(`manifest entries missing override directories: ${missingOverrides.join(", ")}`);
    throw new KitError(parts.join("; "));
  }

  const hashesByName = new Map<string, Map<string, string>>();
  for (const name of manifestNames) {
    const upstream = path.join(options.upstreamDir, name);
    if (!fs.existsSync(upstream) || !fs.statSync(upstream).isDirectory()) {
      throw new KitError(`Upstream skill directory not found: ${upstream}`);
    }
    hashesByName.set(name, hashFiles(upstream));
  }

  const messages: string[] = [];
  if (options.record) {
    for (const name of manifestNames) {
      const hashes = hashesByName.get(name)!;
      manifest.skills[name].snapshotFiles = Object.fromEntries(
        [...hashes.entries()].sort(([a], [b]) => a.localeCompare(b)),
      );
      messages.push(`Recorded ${name} (${hashes.size} files)`);
    }
    fs.writeFileSync(manifestPath, `${JSON.stringify(manifest, null, 2)}\n`, "utf8");
    return { drift: [], messages, recorded: manifestNames, ok: true };
  }

  const drift: DriftSkill[] = [];
  for (const name of manifestNames) {
    const expected = manifest.skills[name].snapshotFiles ?? {};
    const actual = hashesByName.get(name)!;
    const { missing, added, changed } = compare(expected, actual);
    if (missing.length || added.length || changed.length) {
      drift.push({ name, missing, added, changed });
    }
  }

  if (drift.length > 0) {
    messages.push(
      `${drift.length} skill(s) differ from the recorded upstream snapshot. Review and refresh the override, then run with --record.`,
    );
    return { drift, messages, recorded: [], ok: false };
  }
  if (!options.quiet) {
    messages.push(`No skill drift detected across ${manifestNames.length} overrides.`);
  }
  return { drift: [], messages, recorded: [], ok: true };
}
