import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { KitError } from "./errors.js";

export interface ResolvedPaths {
  home: string;
  configBase: string;
  dataBase: string;
  stateBase: string;
  configDir: string;
  dataDir: string;
  profilesDir: string;
  stateDir: string;
  stateFile: string;
}

export interface PathOptions {
  configDir?: string;
  env?: NodeJS.ProcessEnv;
}

function xdgBase(env: NodeJS.ProcessEnv, name: string, fallback: string): string {
  const value = env[name];
  if (value && path.isAbsolute(value)) {
    return path.resolve(value);
  }
  return fallback;
}

export function resolvePaths(options: PathOptions = {}): ResolvedPaths {
  const env = options.env ?? process.env;
  const home = env.HOME && path.isAbsolute(env.HOME) ? env.HOME : os.homedir();
  const configBase = xdgBase(env, "XDG_CONFIG_HOME", path.join(home, ".config"));
  const dataBase = xdgBase(env, "XDG_DATA_HOME", path.join(home, ".local", "share"));
  const stateBase = xdgBase(env, "XDG_STATE_HOME", path.join(home, ".local", "state"));
  const configDir = options.configDir
    ? path.resolve(options.configDir)
    : path.join(configBase, "opencode");
  const dataDir = path.join(dataBase, "opencode-kit");
  const stateDir = path.join(stateBase, "opencode-kit");

  return {
    home,
    configBase,
    dataBase,
    stateBase,
    configDir,
    dataDir,
    profilesDir: path.join(dataDir, "profiles"),
    stateDir,
    stateFile: path.join(stateDir, "state.json"),
  };
}

export function getAssetsRoot(): string {
  return path.resolve(fileURLToPath(new URL("../../", import.meta.url)));
}

export function getPackageVersion(assetsRoot: string): string {
  const packagePath = path.join(assetsRoot, "package.json");
  try {
    const data = JSON.parse(fs.readFileSync(packagePath, "utf8")) as { version?: unknown };
    if (typeof data.version === "string" && data.version.length > 0) {
      return data.version;
    }
  } catch (error) {
    throw new KitError(`Could not read package version from ${packagePath}: ${(error as Error).message}`);
  }
  throw new KitError(`Package version missing in ${packagePath}`);
}
