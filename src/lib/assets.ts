import fs from "node:fs";
import path from "node:path";

import { KitError } from "./errors.js";
import {
  isPlainObject,
  mergeConfigObjects,
  parseJsonc,
  parseJsoncObject,
} from "./json.js";

export const MANAGED_ENTRIES = [
  "opencode.json",
  "AGENTS.md",
  "agents",
  "skills",
  "commands",
  "themes",
  "plugins",
  "cli.json",
] as const;

const MANAGED_ENTRY_SET = new Set<string>(MANAGED_ENTRIES);
const ID_PATTERN = /^[a-z0-9][a-z0-9-]*$/;

export interface ProfileManifest {
  name?: string;
  description?: string;
  extends?: string;
  components?: string[];
}

export interface ComponentManifest {
  name?: string;
  description?: string;
}

export interface ResolvedFile {
  sourcePath: string;
  mode: number;
}

export interface ResolvedProfile {
  profile: string;
  profileChain: string[];
  components: string[];
  config: Record<string, unknown>;
  files: Map<string, ResolvedFile>;
}

export interface ProfileSummary {
  name: string;
  description?: string;
  extends?: string;
  components: string[];
}

function listDirectories(dirPath: string): string[] {
  if (!fs.existsSync(dirPath)) {
    return [];
  }
  return fs
    .readdirSync(dirPath, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && !entry.name.startsWith("."))
    .map((entry) => entry.name)
    .sort();
}

function assertValidId(id: string, kind: string): void {
  if (!ID_PATTERN.test(id)) {
    throw new KitError(
      `Invalid ${kind} id "${id}": use lowercase letters, digits, and hyphens`,
    );
  }
}

function readMetadataFile(dirPath: string, baseName: string, label: string): Record<string, unknown> {
  const jsonPath = path.join(dirPath, `${baseName}.json`);
  const jsoncPath = path.join(dirPath, `${baseName}.jsonc`);
  const hasJson = fs.existsSync(jsonPath);
  const hasJsonc = fs.existsSync(jsoncPath);
  if (hasJson && hasJsonc) {
    throw new KitError(`Both ${baseName}.json and ${baseName}.jsonc exist in ${dirPath}`);
  }
  if (!hasJson && !hasJsonc) {
    throw new KitError(`Missing ${baseName}.json or ${baseName}.jsonc in ${dirPath}`);
  }
  const filePath = hasJson ? jsonPath : jsoncPath;
  return parseJsoncObject(fs.readFileSync(filePath, "utf8"), label);
}

function readOptionalConfigFragment(dirPath: string, label: string): Record<string, unknown> | null {
  const jsonPath = path.join(dirPath, "config.json");
  const jsoncPath = path.join(dirPath, "config.jsonc");
  const hasJson = fs.existsSync(jsonPath);
  const hasJsonc = fs.existsSync(jsoncPath);
  if (hasJson && hasJsonc) {
    throw new KitError(`Both config.json and config.jsonc exist in ${dirPath}`);
  }
  if (!hasJson && !hasJsonc) {
    return null;
  }
  const filePath = hasJson ? jsonPath : jsoncPath;
  return parseJsoncObject(fs.readFileSync(filePath, "utf8"), label);
}

function validateKnownKeys(
  value: Record<string, unknown>,
  allowed: string[],
  label: string,
): void {
  const unknown = Object.keys(value).filter((key) => !allowed.includes(key));
  if (unknown.length > 0) {
    throw new KitError(`Unknown key(s) in ${label}: ${unknown.join(", ")}`);
  }
}

export function loadProfileManifest(assetsRoot: string, profileId: string): ProfileManifest {
  assertValidId(profileId, "profile");
  const dir = path.join(assetsRoot, "profiles", profileId);
  if (!fs.existsSync(dir) || !fs.statSync(dir).isDirectory()) {
    throw new KitError(`Profile not found: ${profileId}`);
  }
  const raw = readMetadataFile(dir, "profile", `profiles/${profileId}/profile.json`);
  validateKnownKeys(raw, ["name", "description", "extends", "components"], `profile "${profileId}"`);

  if (raw.name !== undefined && typeof raw.name !== "string") {
    throw new KitError(`Profile "${profileId}" name must be a string`);
  }
  if (typeof raw.name === "string" && raw.name !== profileId) {
    throw new KitError(`Profile "${profileId}" name must match its directory`);
  }
  if (raw.description !== undefined && typeof raw.description !== "string") {
    throw new KitError(`Profile "${profileId}" description must be a string`);
  }
  if (raw.extends !== undefined && typeof raw.extends !== "string") {
    throw new KitError(`Profile "${profileId}" extends must be a string`);
  }
  if (raw.components !== undefined) {
    if (!Array.isArray(raw.components) || !raw.components.every((item) => typeof item === "string")) {
      throw new KitError(`Profile "${profileId}" components must be an array of strings`);
    }
  }
  return raw as ProfileManifest;
}

export function listProfiles(assetsRoot: string): ProfileSummary[] {
  const profilesDir = path.join(assetsRoot, "profiles");
  return listDirectories(profilesDir).map((name) => {
    const manifest = loadProfileManifest(assetsRoot, name);
    return {
      name,
      description: manifest.description,
      extends: manifest.extends,
      components: manifest.components ? [...manifest.components] : [],
    };
  });
}

export function loadComponentManifest(assetsRoot: string, componentId: string): ComponentManifest {
  assertValidId(componentId, "component");
  const dir = path.join(assetsRoot, "components", componentId);
  if (!fs.existsSync(dir) || !fs.statSync(dir).isDirectory()) {
    throw new KitError(`Component not found: ${componentId}`);
  }
  const raw = readMetadataFile(dir, "component", `components/${componentId}/component.json`);
  validateKnownKeys(raw, ["name", "description"], `component "${componentId}"`);
  if (raw.name !== undefined && typeof raw.name !== "string") {
    throw new KitError(`Component "${componentId}" name must be a string`);
  }
  if (typeof raw.name === "string" && raw.name !== componentId) {
    throw new KitError(`Component "${componentId}" name must match its directory`);
  }
  if (raw.description !== undefined && typeof raw.description !== "string") {
    throw new KitError(`Component "${componentId}" description must be a string`);
  }
  return raw as ComponentManifest;
}

function collectFiles(
  sourceDir: string,
  destPrefix: string,
  origin: string,
  files: Map<string, ResolvedFile>,
): void {
  if (!fs.existsSync(sourceDir)) {
    return;
  }
  const stat = fs.lstatSync(sourceDir);
  if (!stat.isDirectory()) {
    throw new KitError(`${origin} files path is not a directory: ${sourceDir}`);
  }

  const walk = (dir: string, relative: string): void => {
    const entries = fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) =>
      a.name.localeCompare(b.name),
    );
    for (const entry of entries) {
      const absolute = path.join(dir, entry.name);
      const rel = relative ? `${relative}/${entry.name}` : entry.name;
      const entryStat = fs.lstatSync(absolute);
      if (entryStat.isSymbolicLink()) {
        throw new KitError(`Symlinks are not supported in ${origin} files: ${rel}`);
      }
      if (entryStat.isDirectory()) {
        walk(absolute, rel);
      } else if (entryStat.isFile()) {
        const dest = destPrefix ? `${destPrefix}/${rel}` : rel;
        files.set(dest, { sourcePath: absolute, mode: entryStat.mode & 0o777 });
      } else {
        throw new KitError(`Unsupported file type in ${origin} files: ${rel}`);
      }
    }
  };
  walk(sourceDir, "");
}

function validateFileMap(files: Map<string, ResolvedFile>): void {
  const paths = [...files.keys()].sort();
  for (const rel of paths) {
    if (rel.length === 0 || rel.startsWith("/") || rel.includes("\\")) {
      throw new KitError(`Invalid file path in resolved profile: ${rel}`);
    }
    const segments = rel.split("/");
    if (segments.some((segment) => segment === "" || segment === "." || segment === "..")) {
      throw new KitError(`Invalid file path in resolved profile: ${rel}`);
    }
    if (rel === "opencode.json") {
      throw new KitError("Component files may not provide opencode.json; use a config fragment instead");
    }
    if (!MANAGED_ENTRY_SET.has(segments[0])) {
      throw new KitError(
        `Unsupported top-level entry "${segments[0]}" in resolved files (path: ${rel})`,
      );
    }
  }

  const pathSet = new Set(paths);
  for (const rel of paths) {
    const segments = rel.split("/");
    for (let i = 1; i < segments.length; i += 1) {
      const prefix = segments.slice(0, i).join("/");
      if (pathSet.has(prefix)) {
        throw new KitError(`File/directory conflict in resolved profile: "${prefix}" and "${rel}"`);
      }
    }
  }
}

export function resolveProfile(assetsRoot: string, profileId: string): ResolvedProfile {
  const operations: Array<{ kind: "component" | "profile"; id: string }> = [];
  const profileChain: string[] = [];
  const activeStack: string[] = [];

  const visitProfile = (id: string): void => {
    if (activeStack.includes(id)) {
      throw new KitError(`Profile inheritance cycle: ${[...activeStack, id].join(" -> ")}`);
    }
    const manifest = loadProfileManifest(assetsRoot, id);
    activeStack.push(id);
    if (manifest.extends) {
      visitProfile(manifest.extends);
    }
    for (const component of manifest.components ?? []) {
      loadComponentManifest(assetsRoot, component);
      operations.push({ kind: "component", id: component });
    }
    operations.push({ kind: "profile", id });
    profileChain.push(id);
    activeStack.pop();
  };

  visitProfile(profileId);

  let config: Record<string, unknown> = {};
  const files = new Map<string, ResolvedFile>();
  const components: string[] = [];

  for (const operation of operations) {
    if (operation.kind === "component") {
      const dir = path.join(assetsRoot, "components", operation.id);
      const fragment = readOptionalConfigFragment(
        dir,
        `components/${operation.id}/config.json`,
      );
      if (fragment) {
        config = mergeConfigObjects(config, fragment);
      }
      collectFiles(
        path.join(dir, "files"),
        "",
        `components/${operation.id}`,
        files,
      );
      components.push(operation.id);
    } else {
      const dir = path.join(assetsRoot, "profiles", operation.id);
      const fragment = readOptionalConfigFragment(
        dir,
        `profiles/${operation.id}/config.json`,
      );
      if (fragment) {
        config = mergeConfigObjects(config, fragment);
      }
      collectFiles(
        path.join(dir, "files"),
        "",
        `profiles/${operation.id}`,
        files,
      );
    }
  }

  validateFileMap(files);
  if (!isPlainObject(config)) {
    throw new KitError(`Resolved config for profile "${profileId}" is not an object`);
  }

  return {
    profile: profileId,
    profileChain,
    components,
    config,
    files,
  };
}

export function topLevelEntries(resolved: ResolvedProfile): string[] {
  const present = new Set<string>(["opencode.json"]);
  for (const rel of resolved.files.keys()) {
    present.add(rel.split("/")[0]);
  }
  return MANAGED_ENTRIES.filter((entry) => present.has(entry));
}

export function validateProfileFiles(assetsRoot: string, profileId: string): void {
  const resolved = resolveProfile(assetsRoot, profileId);
  validateFileMap(resolved.files);
  // Validate JSON serializability of the resolved config.
  JSON.stringify(resolved.config);
}
