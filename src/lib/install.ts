import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";

import { topLevelEntries, resolveProfile, type ResolvedProfile } from "./assets.js";
import { KitError } from "./errors.js";
import { parseJsonc } from "./json.js";
import { getAssetsRoot, getPackageVersion, resolvePaths, type ResolvedPaths } from "./paths.js";
import { writeResolvedProfile } from "./render.js";
import { validateAgainstSchema } from "./schema.js";

export interface StateLink {
  source: string;
  target: string;
  updatedAt: string;
}

export interface State {
  version: 1;
  profile: string;
  outputDir: string;
  packageVersion: string;
  installedAt: string;
  updatedAt: string;
  links: Record<string, StateLink>;
}

export interface InstallOptions {
  profile: string;
  force?: boolean;
  dryRun?: boolean;
  restartService?: boolean;
  configDir?: string;
  assetsRoot?: string;
  env?: NodeJS.ProcessEnv;
}

export interface InstallResult {
  messages: string[];
  outputDir: string;
  configDir: string;
}

export interface RefreshOptions {
  dryRun?: boolean;
  restartService?: boolean;
  configDir?: string;
  assetsRoot?: string;
  env?: NodeJS.ProcessEnv;
}

type ActionKind =
  | "unchanged"
  | "link"
  | "replace-owned"
  | "backup-link"
  | "remove-owned"
  | "skip-remove";

interface PlanAction {
  kind: ActionKind;
  entry: string;
  source: string;
  target: string;
  backup?: string;
  reason?: string;
}

function lstatSafe(target: string): fs.Stats | null {
  try {
    return fs.lstatSync(target);
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") {
      return null;
    }
    throw error;
  }
}

function readLinkSafe(target: string): string | null {
  try {
    return fs.readlinkSync(target);
  } catch {
    return null;
  }
}

function timestampSlug(date = new Date()): string {
  return date.toISOString().replace(/[-:]/g, "").replace(/\.\d+Z$/, "Z");
}

function uniqueBackupPath(target: string): string {
  const base = `${target}.bak.${timestampSlug()}`;
  let candidate = base;
  let index = 1;
  while (lstatSafe(candidate) !== null) {
    candidate = `${base}.${index}`;
    index += 1;
  }
  return candidate;
}

function symlinkTypeFor(source: string): "dir" | "file" {
  return fs.statSync(source).isDirectory() ? "dir" : "file";
}

export function readState(stateFile: string): State | null {
  if (!fs.existsSync(stateFile)) {
    return null;
  }
  let raw: unknown;
  try {
    raw = JSON.parse(fs.readFileSync(stateFile, "utf8"));
  } catch (error) {
    throw new KitError(`Invalid state file ${stateFile}: ${(error as Error).message}`);
  }
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) {
    throw new KitError(`Invalid state file ${stateFile}: expected a JSON object`);
  }
  const state = raw as Partial<State>;
  if (
    state.version !== 1 ||
    typeof state.profile !== "string" ||
    typeof state.outputDir !== "string" ||
    typeof state.links !== "object" ||
    state.links === null
  ) {
    throw new KitError(`Invalid state file ${stateFile}: missing required fields`);
  }
  return state as State;
}

function writeState(stateFile: string, state: State): void {
  fs.mkdirSync(path.dirname(stateFile), { recursive: true });
  const temporary = `${stateFile}.tmp-${process.pid}-${Date.now()}`;
  fs.writeFileSync(temporary, `${JSON.stringify(state, null, 2)}\n`, "utf8");
  fs.renameSync(temporary, stateFile);
}

function swapOutputDir(staging: string, outputDir: string): void {
  let oldDir: string | null = null;
  if (lstatSafe(outputDir) !== null) {
    oldDir = path.join(
      path.dirname(outputDir),
      `.old-${path.basename(outputDir)}-${process.pid}-${Date.now()}`,
    );
    fs.renameSync(outputDir, oldDir);
  }
  try {
    fs.renameSync(staging, outputDir);
  } catch (error) {
    if (oldDir && lstatSafe(oldDir) !== null) {
      fs.renameSync(oldDir, outputDir);
    }
    throw error;
  }
  if (oldDir) {
    fs.rmSync(oldDir, { recursive: true, force: true });
  }
}

function runServiceRestart(messages: string[], env?: NodeJS.ProcessEnv): void {
  const result = spawnSync("opencode", ["service", "restart"], {
    encoding: "utf8",
    env: env ?? process.env,
  });
  if (result.error) {
    if ((result.error as NodeJS.ErrnoException).code === "ENOENT") {
      messages.push(
        "opencode was not found on PATH; restart OpenCode manually to load the updated configuration.",
      );
      return;
    }
    throw new KitError(`Failed to run opencode service restart: ${result.error.message}`);
  }
  if (result.status !== 0) {
    const detail = (result.stderr || result.stdout || "").trim();
    throw new KitError(
      `opencode service restart failed${detail ? `: ${detail}` : ` with exit code ${result.status}`}`,
    );
  }
  messages.push("Restarted OpenCode's shared background service.");
}

function validateInstalledLinks(paths: ResolvedPaths, entries: string[], outputDir: string): void {
  for (const entry of entries) {
    const target = path.join(paths.configDir, entry);
    const source = path.join(outputDir, entry);
    const stat = lstatSafe(target);
    if (!stat || !stat.isSymbolicLink()) {
      throw new KitError(`Validation failed: ${target} is not a symlink`);
    }
    if (readLinkSafe(target) !== source) {
      throw new KitError(`Validation failed: ${target} does not point to ${source}`);
    }
    if (!fs.existsSync(source)) {
      throw new KitError(`Validation failed: target missing for ${target}`);
    }
  }
  const configPath = path.join(paths.configDir, "opencode.json");
  parseJsonc(fs.readFileSync(configPath, "utf8"), `resolved config ${configPath}`);
}

function buildPlan(
  paths: ResolvedPaths,
  resolved: ResolvedProfile,
  outputDir: string,
  previous: State | null,
  force: boolean,
): { actions: PlanAction[]; conflicts: string[]; entries: string[] } {
  const entries = topLevelEntries(resolved);
  const previousLinks = previous?.links ?? {};
  const present = new Set(entries);
  const actions: PlanAction[] = [];
  const conflicts: string[] = [];

  for (const entry of entries) {
    const source = path.join(outputDir, entry);
    const target = path.join(paths.configDir, entry);
    const stat = lstatSafe(target);
    if (!stat) {
      actions.push({ kind: "link", entry, source, target });
      continue;
    }
    if (stat.isSymbolicLink()) {
      const current = readLinkSafe(target);
      if (current === source) {
        actions.push({ kind: "unchanged", entry, source, target });
      } else if (previousLinks[entry] && current === previousLinks[entry].source) {
        actions.push({ kind: "replace-owned", entry, source, target });
      } else if (force) {
        actions.push({
          kind: "backup-link",
          entry,
          source,
          target,
          backup: uniqueBackupPath(target),
        });
      } else {
        conflicts.push(`${target} exists and is not the expected symlink`);
      }
      continue;
    }
    if (force) {
      actions.push({
        kind: "backup-link",
        entry,
        source,
        target,
        backup: uniqueBackupPath(target),
      });
    } else {
      conflicts.push(`${target} exists and is not a symlink`);
    }
  }

  for (const [entry, previousLink] of Object.entries(previousLinks)) {
    if (present.has(entry)) {
      continue;
    }
    const stat = lstatSafe(previousLink.target);
    if (!stat) {
      continue;
    }
    if (stat.isSymbolicLink() && readLinkSafe(previousLink.target) === previousLink.source) {
      actions.push({
        kind: "remove-owned",
        entry,
        source: previousLink.source,
        target: previousLink.target,
      });
    } else {
      actions.push({
        kind: "skip-remove",
        entry,
        source: previousLink.source,
        target: previousLink.target,
        reason: "path is no longer an opencode-kit owned symlink",
      });
    }
  }

  return { actions, conflicts, entries };
}

function describePlanAction(action: PlanAction, dryRun: boolean): string | null {
  const prefix = dryRun ? "Would" : "";
  switch (action.kind) {
    case "unchanged":
      return null;
    case "link":
      return dryRun ? `Would link ${action.target} -> ${action.source}` : `Linked ${action.target} -> ${action.source}`;
    case "replace-owned":
      return dryRun
        ? `Would replace owned link ${action.target} -> ${action.source}`
        : `Replaced owned link ${action.target} -> ${action.source}`;
    case "backup-link":
      return dryRun
        ? `Would back up ${action.target} -> ${action.backup} and link -> ${action.source}`
        : `Backed up ${action.target} -> ${action.backup} and linked -> ${action.source}`;
    case "remove-owned":
      return dryRun ? `Would remove ${action.target}` : `Removed ${action.target}`;
    case "skip-remove":
      return `Skipped removing ${action.target} (${action.reason})`;
    default:
      return prefix ? `${prefix} ${action.kind}` : null;
  }
}

export function installProfile(options: InstallOptions): InstallResult {
  const paths = resolvePaths({ configDir: options.configDir, env: options.env });
  const assetsRoot = options.assetsRoot ?? getAssetsRoot();
  const resolved = resolveProfile(assetsRoot, options.profile);
  const outputDir = path.join(paths.profilesDir, resolved.profile);
  const previous = readState(paths.stateFile);
  const { actions, conflicts, entries } = buildPlan(
    paths,
    resolved,
    outputDir,
    previous,
    options.force === true,
  );

  if (conflicts.length > 0) {
    throw new KitError(
      `Installation blocked by existing paths:\n${conflicts.map((item) => `  - ${item}`).join("\n")}\nUse --force to back up and replace them.`,
    );
  }

  const messages: string[] = [];
  const dryRun = options.dryRun === true;

  if (dryRun) {
    const planned = actions
      .map((action) => describePlanAction(action, true))
      .filter((message): message is string => message !== null);
    if (planned.length === 0) {
      messages.push(`Profile "${resolved.profile}" is already installed and up to date.`);
    } else {
      messages.push(...planned);
    }
    if (options.restartService) {
      messages.push("Would run: opencode service restart");
    }
    return { messages, outputDir, configDir: paths.configDir };
  }

  fs.mkdirSync(paths.profilesDir, { recursive: true });
  let staging: string | null = null;
  try {
    staging = fs.mkdtempSync(path.join(paths.profilesDir, ".staging-"));
    const stagingDir = staging;
    writeResolvedProfile(resolved, stagingDir);
    swapOutputDir(stagingDir, outputDir);
    staging = null;
  } finally {
    if (staging && fs.existsSync(staging)) {
      fs.rmSync(staging, { recursive: true, force: true });
    }
  }

  fs.mkdirSync(paths.configDir, { recursive: true });

  const now = new Date().toISOString();
  const warnings: string[] = [];
  for (const action of actions) {
    if (action.kind === "unchanged") {
      continue;
    }
    if (action.kind === "backup-link") {
      if (!action.backup) {
        throw new KitError(`Internal error: missing backup path for ${action.target}`);
      }
      fs.renameSync(action.target, action.backup);
      const described = describePlanAction(action, false);
      if (described) messages.push(described);
      fs.symlinkSync(action.source, action.target, symlinkTypeFor(action.source));
    } else if (action.kind === "replace-owned") {
      fs.unlinkSync(action.target);
      fs.symlinkSync(action.source, action.target, symlinkTypeFor(action.source));
      const described = describePlanAction(action, false);
      if (described) messages.push(described);
    } else if (action.kind === "link") {
      fs.symlinkSync(action.source, action.target, symlinkTypeFor(action.source));
      const described = describePlanAction(action, false);
      if (described) messages.push(described);
    } else if (action.kind === "remove-owned") {
      fs.unlinkSync(action.target);
      const described = describePlanAction(action, false);
      if (described) messages.push(described);
    } else if (action.kind === "skip-remove") {
      const described = describePlanAction(action, false);
      if (described) {
        warnings.push(described);
      }
    }
  }
  if (actions.every((action) => action.kind === "unchanged") && warnings.length === 0) {
    messages.push(`Profile "${resolved.profile}" is already installed and up to date.`);
  }
  messages.push(...warnings);

  validateInstalledLinks(paths, entries, outputDir);

  const links: Record<string, StateLink> = {};
  for (const entry of entries) {
    links[entry] = {
      source: path.join(outputDir, entry),
      target: path.join(paths.configDir, entry),
      updatedAt: now,
    };
  }
  const state: State = {
    version: 1,
    profile: resolved.profile,
    outputDir,
    packageVersion: getPackageVersion(assetsRoot),
    installedAt: previous?.installedAt ?? now,
    updatedAt: now,
    links,
  };
  writeState(paths.stateFile, state);

  if (options.restartService) {
    runServiceRestart(messages, options.env);
  }

  messages.push(`Installed profile "${resolved.profile}".`);
  return { messages, outputDir, configDir: paths.configDir };
}

export function refreshProfile(options: RefreshOptions): InstallResult {
  const paths = resolvePaths({ configDir: options.configDir, env: options.env });
  const state = readState(paths.stateFile);
  if (!state) {
    throw new KitError("No opencode-kit installation found; run `opencode-kit install <profile>` first");
  }
  return installProfile({
    profile: state.profile,
    force: false,
    dryRun: options.dryRun,
    restartService: options.restartService,
    configDir: paths.configDir,
    assetsRoot: options.assetsRoot,
    env: options.env,
  });
}

export interface LinkStatus {
  entry: string;
  source: string;
  target: string;
  status: "ok" | "missing" | "wrong-target" | "missing-source";
}

export interface StatusResult {
  installed: boolean;
  profile?: string;
  outputDir?: string;
  packageVersion?: string;
  updatedAt?: string;
  entries: LinkStatus[];
  issues: string[];
}

export function statusProfile(options: { configDir?: string; env?: NodeJS.ProcessEnv } = {}): StatusResult {
  const paths = resolvePaths({ configDir: options.configDir, env: options.env });
  const state = readState(paths.stateFile);
  if (!state) {
    return { installed: false, entries: [], issues: ["opencode-kit is not installed"] };
  }
  const issues: string[] = [];
  const entries: LinkStatus[] = [];
  if (!fs.existsSync(state.outputDir) || !fs.statSync(state.outputDir).isDirectory()) {
    issues.push(`Managed output directory is missing: ${state.outputDir}`);
  }
  for (const [entry, link] of Object.entries(state.links).sort(([a], [b]) => a.localeCompare(b))) {
    const stat = lstatSafe(link.target);
    if (!stat) {
      entries.push({ entry, source: link.source, target: link.target, status: "missing" });
      issues.push(`Missing link: ${link.target}`);
      continue;
    }
    if (!stat.isSymbolicLink()) {
      entries.push({ entry, source: link.source, target: link.target, status: "wrong-target" });
      issues.push(`Not a symlink: ${link.target}`);
      continue;
    }
    const actual = readLinkSafe(link.target);
    if (actual !== link.source) {
      entries.push({ entry, source: link.source, target: link.target, status: "wrong-target" });
      issues.push(`Symlink target changed: ${link.target} -> ${actual ?? "(unreadable)"}`);
      continue;
    }
    if (!fs.existsSync(link.source)) {
      entries.push({ entry, source: link.source, target: link.target, status: "missing-source" });
      issues.push(`Managed source missing: ${link.source}`);
      continue;
    }
    entries.push({ entry, source: link.source, target: link.target, status: "ok" });
  }
  return {
    installed: true,
    profile: state.profile,
    outputDir: state.outputDir,
    packageVersion: state.packageVersion,
    updatedAt: state.updatedAt,
    entries,
    issues,
  };
}

export interface DoctorOptions {
  configDir?: string;
  env?: NodeJS.ProcessEnv;
  schema?: unknown;
  schemaLabel?: string;
}

export interface DoctorCheck {
  name: string;
  ok: boolean;
  detail?: string;
}

export interface DoctorResult {
  ok: boolean;
  checks: DoctorCheck[];
}

export async function doctorProfile(options: DoctorOptions = {}): Promise<DoctorResult> {
  const paths = resolvePaths({ configDir: options.configDir, env: options.env });
  const checks: DoctorCheck[] = [];
  const add = (name: string, ok: boolean, detail?: string): void => {
    checks.push({ name, ok, detail });
  };

  let state: State | null = null;
  try {
    state = readState(paths.stateFile);
    add("state file", state !== null, state ? paths.stateFile : "not installed");
  } catch (error) {
    add("state file", false, (error as Error).message);
    return { ok: false, checks };
  }
  if (!state) {
    return { ok: false, checks };
  }

  const outputOk = fs.existsSync(state.outputDir) && fs.statSync(state.outputDir).isDirectory();
  add("managed tree", outputOk, state.outputDir);

  for (const [entry, link] of Object.entries(state.links).sort(([a], [b]) => a.localeCompare(b))) {
    const stat = lstatSafe(link.target);
    if (!stat || !stat.isSymbolicLink()) {
      add(`link ${entry}`, false, stat ? `${link.target} is not a symlink` : `${link.target} is missing`);
      continue;
    }
    const actual = readLinkSafe(link.target);
    if (actual !== link.source) {
      add(`link ${entry}`, false, `${link.target} points to ${actual ?? "(unreadable)"}`);
      continue;
    }
    if (!fs.existsSync(link.source)) {
      add(`link ${entry}`, false, `missing target ${link.source}`);
      continue;
    }
    add(`link ${entry}`, true, link.target);
  }

  let parsedConfig: unknown = null;
  const configLink = state.links["opencode.json"];
  const configPath = configLink?.source ?? path.join(state.outputDir, "opencode.json");
  try {
    parsedConfig = parseJsonc(fs.readFileSync(configPath, "utf8"), configPath);
    add("config JSON", true, configPath);
  } catch (error) {
    add("config JSON", false, (error as Error).message);
  }

  if (options.schema !== undefined) {
    if (parsedConfig === null) {
      add("config schema", false, "skipped because config JSON could not be parsed");
    } else {
      const result = await validateAgainstSchema(parsedConfig, options.schema);
      add(
        options.schemaLabel ? `config schema (${options.schemaLabel})` : "config schema",
        result.valid,
        result.valid ? undefined : result.errors.slice(0, 10).join("; "),
      );
    }
  }

  return { ok: checks.every((check) => check.ok), checks };
}

export interface UninstallOptions {
  dryRun?: boolean;
  configDir?: string;
  env?: NodeJS.ProcessEnv;
}

export function uninstallProfile(options: UninstallOptions = {}): { messages: string[]; removed: number } {
  const paths = resolvePaths({ configDir: options.configDir, env: options.env });
  const state = readState(paths.stateFile);
  if (!state) {
    return { messages: ["opencode-kit is not installed."], removed: 0 };
  }
  const messages: string[] = [];
  let removed = 0;
  const dryRun = options.dryRun === true;
  for (const [entry, link] of Object.entries(state.links).sort(([a], [b]) => a.localeCompare(b))) {
    const stat = lstatSafe(link.target);
    if (!stat) {
      messages.push(`Already missing: ${link.target}`);
      continue;
    }
    if (!stat.isSymbolicLink() || readLinkSafe(link.target) !== link.source) {
      messages.push(`Skipped ${link.target} (${entry}): no longer an opencode-kit symlink`);
      continue;
    }
    if (dryRun) {
      messages.push(`Would remove ${link.target}`);
    } else {
      fs.unlinkSync(link.target);
      messages.push(`Removed ${link.target}`);
    }
    removed += 1;
  }
  if (dryRun) {
    messages.push("Would remove state file and leave managed profile data in place.");
  } else {
    fs.rmSync(paths.stateFile, { force: true });
    messages.push(`Removed state file ${paths.stateFile}`);
  }
  return { messages, removed };
}
