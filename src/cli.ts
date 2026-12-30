#!/usr/bin/env node

import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import {
  listProfiles,
  resolveProfile,
} from "./lib/assets.js";
import { checkDrift } from "./lib/drift.js";
import { KitError } from "./lib/errors.js";
import {
  doctorProfile,
  installProfile,
  refreshProfile,
  statusProfile,
  uninstallProfile,
} from "./lib/install.js";
import { stringifyConfig } from "./lib/json.js";
import { getAssetsRoot, getPackageVersion } from "./lib/paths.js";
import { directoryIsEmpty, writeResolvedProfile } from "./lib/render.js";
import { loadSchema } from "./lib/schema.js";

type FlagType = "boolean" | "string";

interface ParsedArguments {
  positionals: string[];
  flags: Record<string, string | boolean>;
}

function parseFlags(args: string[], spec: Record<string, FlagType>): ParsedArguments {
  const positionals: string[] = [];
  const flags: Record<string, string | boolean> = {};
  let index = 0;
  while (index < args.length) {
    const arg = args[index];
    if (arg === "--") {
      positionals.push(...args.slice(index + 1));
      break;
    }
    if (arg.startsWith("--")) {
      const equals = arg.indexOf("=");
      const name = equals === -1 ? arg.slice(2) : arg.slice(2, equals);
      const type = spec[name];
      if (!type) {
        throw new KitError(`Unknown option: --${name}`);
      }
      if (type === "boolean") {
        if (equals !== -1) {
          throw new KitError(`Option --${name} does not take a value`);
        }
        flags[name] = true;
        index += 1;
      } else {
        let value: string | undefined;
        if (equals !== -1) {
          value = arg.slice(equals + 1);
        } else {
          value = args[index + 1];
          index += 1;
        }
        if (value === undefined || value === "") {
          throw new KitError(`Option --${name} requires a value`);
        }
        flags[name] = value;
        index += 1;
      }
    } else if (arg === "-h") {
      flags.help = true;
      index += 1;
    } else if (arg === "-v") {
      flags.version = true;
      index += 1;
    } else if (arg.startsWith("-")) {
      throw new KitError(`Unknown option: ${arg}`);
    } else {
      positionals.push(arg);
      index += 1;
    }
  }
  return { positionals, flags };
}

const HELP = `opencode-kit — composable OpenCode profiles and managed configuration

Usage:
  opencode-kit <command> [options]

Commands:
  install [profile]     Resolve and install a profile (default: default)
  profiles              List available profiles
  build <profile>       Render a profile config or write its full tree
  status                Show the active installation and link health
  refresh               Re-render and relink the active profile
  doctor                Validate the active installation and config
  uninstall             Remove symlinks owned by opencode-kit
  drift                 Check skill override snapshots against upstream copies

Install options:
  --force               Back up and replace conflicting paths
  --dry-run             Show planned actions without changing files
  --restart-service     Run opencode service restart after installing
  --config-dir DIR      Use a custom OpenCode config directory

Build options:
  --out DIR             Write the resolved tree instead of printing JSON

Doctor options:
  --schema              Validate against https://opencode.ai/config.json
  --schema-file PATH    Validate against a local JSON schema file
  --json                Print machine-readable JSON

Drift options:
  --record              Record current upstream hashes into the manifest
  --upstream-dir DIR    Directory containing upstream copies (default: ~/.agents/skills)
  --quiet               Suppress the success message

Global options:
  --help, -h            Show this help
  --version, -v         Show the package version
`;

async function runInstall(args: string[]): Promise<number> {
  const { positionals, flags } = parseFlags(args, {
    force: "boolean",
    "dry-run": "boolean",
    "restart-service": "boolean",
    "config-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  if (positionals.length > 1) {
    throw new KitError("install accepts at most one profile name");
  }
  const result = installProfile({
    profile: positionals[0] ?? "default",
    force: flags.force === true,
    dryRun: flags["dry-run"] === true,
    restartService: flags["restart-service"] === true,
    configDir: flags["config-dir"] as string | undefined,
  });
  for (const message of result.messages) {
    console.log(message);
  }
  return 0;
}

async function runProfiles(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, { json: "boolean", help: "boolean" });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  const profiles = listProfiles(getAssetsRoot());
  if (flags.json) {
    process.stdout.write(`${JSON.stringify(profiles, null, 2)}\n`);
    return 0;
  }
  for (const profile of profiles) {
    const inheritance = profile.extends ? ` (extends ${profile.extends})` : "";
    console.log(`${profile.name}${inheritance}`);
    if (profile.description) {
      console.log(`  ${profile.description}`);
    }
    if (profile.components.length > 0) {
      console.log(`  components: ${profile.components.join(", ")}`);
    }
  }
  return 0;
}

async function runBuild(args: string[]): Promise<number> {
  const { positionals, flags } = parseFlags(args, {
    out: "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  if (positionals.length !== 1) {
    throw new KitError("Usage: opencode-kit build <profile> [--out DIR]");
  }
  const assetsRoot = getAssetsRoot();
  const resolved = resolveProfile(assetsRoot, positionals[0]);
  const out = flags.out as string | undefined;
  if (!out) {
    process.stdout.write(stringifyConfig(resolved.config));
    return 0;
  }
  const outDir = path.resolve(out);
  if (fs.existsSync(outDir)) {
    if (!fs.statSync(outDir).isDirectory()) {
      throw new KitError(`Output path exists and is not a directory: ${outDir}`);
    }
    if (!directoryIsEmpty(outDir)) {
      throw new KitError(`Output directory is not empty: ${outDir}`);
    }
  }
  writeResolvedProfile(resolved, outDir);
  console.log(`Built profile "${resolved.profile}" in ${outDir}`);
  return 0;
}

async function runStatus(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, {
    json: "boolean",
    "config-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  const result = statusProfile({
    configDir: flags["config-dir"] as string | undefined,
  });
  if (flags.json) {
    process.stdout.write(`${JSON.stringify(result, null, 2)}\n`);
  } else if (!result.installed) {
    console.log("Not installed.");
  } else {
    console.log(`Profile: ${result.profile}`);
    console.log(`Managed tree: ${result.outputDir}`);
    console.log(`Updated: ${result.updatedAt}`);
    for (const entry of result.entries) {
      console.log(`  ${entry.status === "ok" ? "ok" : "FAIL"}  ${entry.entry} -> ${entry.target}`);
    }
    for (const issue of result.issues) {
      console.log(`Issue: ${issue}`);
    }
  }
  return result.installed && result.issues.length === 0 ? 0 : 1;
}

async function runRefresh(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, {
    "dry-run": "boolean",
    "restart-service": "boolean",
    "config-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  const result = refreshProfile({
    dryRun: flags["dry-run"] === true,
    restartService: flags["restart-service"] === true,
    configDir: flags["config-dir"] as string | undefined,
  });
  for (const message of result.messages) {
    console.log(message);
  }
  return 0;
}

async function runDoctor(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, {
    schema: "boolean",
    "schema-file": "string",
    json: "boolean",
    "config-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  if (flags.schema && flags["schema-file"]) {
    throw new KitError("Use either --schema or --schema-file, not both");
  }
  let schema: unknown;
  let schemaLabel: string | undefined;
  if (flags.schema) {
    schemaLabel = "https://opencode.ai/config.json";
    schema = await loadSchema(schemaLabel);
  } else if (flags["schema-file"]) {
    schemaLabel = path.resolve(flags["schema-file"] as string);
    schema = await loadSchema(schemaLabel);
  }
  const result = await doctorProfile({
    schema,
    schemaLabel,
    configDir: flags["config-dir"] as string | undefined,
  });
  if (flags.json) {
    process.stdout.write(`${JSON.stringify(result, null, 2)}\n`);
  } else {
    for (const check of result.checks) {
      console.log(`${check.ok ? "ok" : "FAIL"}  ${check.name}${check.detail ? `: ${check.detail}` : ""}`);
    }
  }
  return result.ok ? 0 : 1;
}

async function runUninstall(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, {
    "dry-run": "boolean",
    "config-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  const result = uninstallProfile({
    dryRun: flags["dry-run"] === true,
    configDir: flags["config-dir"] as string | undefined,
  });
  for (const message of result.messages) {
    console.log(message);
  }
  return 0;
}

async function runDrift(args: string[]): Promise<number> {
  const { flags } = parseFlags(args, {
    record: "boolean",
    quiet: "boolean",
    "upstream-dir": "string",
    help: "boolean",
  });
  if (flags.help) {
    process.stdout.write(HELP);
    return 0;
  }
  const upstreamDir = flags["upstream-dir"]
    ? path.resolve(flags["upstream-dir"] as string)
    : path.join(os.homedir(), ".agents", "skills");
  const result = checkDrift({
    assetsRoot: getAssetsRoot(),
    upstreamDir,
    record: flags.record === true,
    quiet: flags.quiet === true,
  });
  for (const skill of result.drift) {
    console.log(`DRIFT: ${skill.name}`);
    for (const item of skill.missing) console.log(`  missing from upstream: ${item}`);
    for (const item of skill.added) console.log(`  added upstream: ${item}`);
    for (const item of skill.changed) console.log(`  changed upstream: ${item}`);
  }
  for (const message of result.messages) {
    console.log(message);
  }
  return result.ok ? 0 : 1;
}

async function main(): Promise<number> {
  const args = process.argv.slice(2);
  if (args.length === 0) {
    process.stdout.write(HELP);
    return 1;
  }
  if (args[0] === "--help" || args[0] === "-h" || args[0] === "help") {
    process.stdout.write(HELP);
    return 0;
  }
  if (args[0] === "--version" || args[0] === "-v") {
    console.log(getPackageVersion(getAssetsRoot()));
    return 0;
  }
  const [command, ...rest] = args;
  switch (command) {
    case "install":
      return runInstall(rest);
    case "profiles":
      return runProfiles(rest);
    case "build":
      return runBuild(rest);
    case "status":
      return runStatus(rest);
    case "refresh":
      return runRefresh(rest);
    case "doctor":
      return runDoctor(rest);
    case "uninstall":
      return runUninstall(rest);
    case "drift":
      return runDrift(rest);
    default:
      throw new KitError(`Unknown command: ${command}`);
  }
}

main()
  .then((code) => {
    process.exitCode = code;
  })
  .catch((error: unknown) => {
    if (error instanceof KitError) {
      console.error(`ERROR: ${error.message}`);
    } else {
      console.error(error);
    }
    process.exitCode = 1;
  });
