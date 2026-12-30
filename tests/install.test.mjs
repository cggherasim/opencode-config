import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import { KitError } from "../dist/lib/errors.js";
import {
  doctorProfile,
  installProfile,
  refreshProfile,
  statusProfile,
  uninstallProfile,
} from "../dist/lib/install.js";
import { resolvePaths } from "../dist/lib/paths.js";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const legacyFixture = JSON.parse(
  fs.readFileSync(path.join(repoRoot, "tests", "fixtures", "legacy-personal-config.json"), "utf8"),
);

function setup(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-install-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = {
    ...process.env,
    HOME: path.join(root, "home"),
    XDG_CONFIG_HOME: path.join(root, "config"),
    XDG_DATA_HOME: path.join(root, "data"),
    XDG_STATE_HOME: path.join(root, "state"),
  };
  fs.mkdirSync(env.HOME, { recursive: true });
  return { root, env, paths: resolvePaths({ env }) };
}

function fakeOpencode(root, env, exitCode = 0) {
  const bin = path.join(root, "bin");
  fs.mkdirSync(bin, { recursive: true });
  const log = path.join(root, "opencode.log");
  const script = path.join(bin, "opencode");
  fs.writeFileSync(
    script,
    `#!/usr/bin/env bash\nprintf '%s\\n' "$*" >> "$FAKE_OPENCODE_LOG"\nexit ${exitCode}\n`,
  );
  fs.chmodSync(script, 0o755);
  return {
    log,
    env: { ...env, PATH: `${bin}:${env.PATH}`, FAKE_OPENCODE_LOG: log },
  };
}

test("fresh install links managed entries and passes status/doctor", async (t) => {
  const { env, paths } = setup(t);
  const result = installProfile({ profile: "default", assetsRoot: repoRoot, env });
  assert.ok(result.messages.some((message) => message.includes('Installed profile "default"')));
  const entries = ["opencode.json", "AGENTS.md", "agents", "skills"];
  for (const entry of entries) {
    const target = path.join(paths.configDir, entry);
    assert.equal(fs.lstatSync(target).isSymbolicLink(), true);
    assert.equal(fs.readlinkSync(target), path.join(paths.profilesDir, "default", entry));
    assert.equal(fs.existsSync(target), true);
  }
  assert.equal(fs.existsSync(path.join(paths.configDir, "commands")), false);
  assert.equal(fs.existsSync(paths.stateFile), true);

  const status = statusProfile({ env });
  assert.equal(status.installed, true);
  assert.equal(status.profile, "default");
  assert.deepEqual(status.issues, []);
  assert.deepEqual(
    status.entries.map((entry) => entry.status),
    ["ok", "ok", "ok", "ok"],
  );

  const doctor = await doctorProfile({ env });
  assert.equal(doctor.ok, true);
  assert.ok(doctor.checks.every((check) => check.ok));
});

test("reinstall is idempotent and profile switching relinks owned entries", (t) => {
  const { env, paths } = setup(t);
  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  const initial = JSON.parse(fs.readFileSync(paths.stateFile, "utf8"));
  const rerun = installProfile({ profile: "default", assetsRoot: repoRoot, env });
  assert.ok(rerun.messages.some((message) => message.includes("already installed and up to date")));
  const afterRerun = JSON.parse(fs.readFileSync(paths.stateFile, "utf8"));
  assert.equal(afterRerun.installedAt, initial.installedAt);

  installProfile({ profile: "personal", assetsRoot: repoRoot, env });
  const personalConfig = JSON.parse(
    fs.readFileSync(path.join(paths.configDir, "opencode.json"), "utf8"),
  );
  assert.deepEqual(personalConfig, legacyFixture);
  assert.equal(fs.lstatSync(path.join(paths.configDir, "commands")).isSymbolicLink(), true);
  assert.equal(statusProfile({ env }).profile, "personal");

  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  assert.equal(fs.existsSync(path.join(paths.configDir, "commands")), false);
  const state = JSON.parse(fs.readFileSync(paths.stateFile, "utf8"));
  assert.equal(state.links.commands, undefined);
  assert.equal(statusProfile({ env }).profile, "default");
});

test("dry-run makes no changes, conflicts require --force, and --force backs up", (t) => {
  const { root, env, paths } = setup(t);
  const dry = installProfile({
    profile: "default",
    assetsRoot: repoRoot,
    env,
    dryRun: true,
  });
  assert.ok(dry.messages.some((message) => message.startsWith("Would link ")));
  assert.equal(fs.existsSync(paths.configDir), false);
  assert.equal(fs.existsSync(paths.dataDir), false);
  assert.equal(fs.existsSync(paths.stateDir), false);

  fs.mkdirSync(paths.configDir, { recursive: true });
  fs.writeFileSync(path.join(paths.configDir, "AGENTS.md"), "keep me");
  fs.symlinkSync("/etc/hosts", path.join(paths.configDir, "opencode.json"));

  assert.throws(
    () => installProfile({ profile: "default", assetsRoot: repoRoot, env }),
    KitError,
  );
  assert.equal(fs.readFileSync(path.join(paths.configDir, "AGENTS.md"), "utf8"), "keep me");
  assert.equal(fs.readlinkSync(path.join(paths.configDir, "opencode.json")), "/etc/hosts");

  const forced = installProfile({
    profile: "default",
    assetsRoot: repoRoot,
    env,
    force: true,
  });
  assert.ok(forced.messages.some((message) => message.includes("Backed up")));
  assert.equal(fs.lstatSync(path.join(paths.configDir, "AGENTS.md")).isSymbolicLink(), true);
  assert.equal(fs.lstatSync(path.join(paths.configDir, "opencode.json")).isSymbolicLink(), true);
  const backups = fs.readdirSync(paths.configDir).filter((name) => name.includes(".bak."));
  assert.equal(backups.length, 2);
  const agentBackup = backups.find((name) => name.startsWith("AGENTS.md.bak."));
  assert.equal(fs.readFileSync(path.join(paths.configDir, agentBackup), "utf8"), "keep me");
  const configBackup = backups.find((name) => name.startsWith("opencode.json.bak."));
  assert.equal(fs.lstatSync(path.join(paths.configDir, configBackup)).isSymbolicLink(), true);
  assert.equal(fs.readlinkSync(path.join(paths.configDir, configBackup)), "/etc/hosts");
  assert.equal(fs.existsSync(path.join(root, "unused")), false);
});

test("uninstall removes only owned symlinks and supports dry-run", (t) => {
  const { env, paths } = setup(t);
  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  const dry = uninstallProfile({ env, dryRun: true });
  assert.ok(dry.messages.some((message) => message.startsWith("Would remove ")));
  assert.equal(fs.existsSync(path.join(paths.configDir, "AGENTS.md")), true);
  assert.equal(fs.existsSync(paths.stateFile), true);

  fs.unlinkSync(path.join(paths.configDir, "AGENTS.md"));
  fs.writeFileSync(path.join(paths.configDir, "AGENTS.md"), "user file");
  const result = uninstallProfile({ env });
  assert.ok(result.messages.some((message) => message.includes("Skipped")));
  assert.equal(fs.readFileSync(path.join(paths.configDir, "AGENTS.md"), "utf8"), "user file");
  assert.equal(fs.existsSync(path.join(paths.configDir, "opencode.json")), false);
  assert.equal(fs.existsSync(path.join(paths.configDir, "agents")), false);
  assert.equal(fs.existsSync(path.join(paths.configDir, "skills")), false);
  assert.equal(fs.existsSync(paths.stateFile), false);
  assert.equal(fs.existsSync(path.join(paths.profilesDir, "default")), true);
  assert.equal(statusProfile({ env }).installed, false);
});

test("refresh repairs missing links and rejects an empty state", (t) => {
  const { env, paths } = setup(t);
  assert.throws(() => refreshProfile({ assetsRoot: repoRoot, env }), /No opencode-kit installation/);
  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  fs.unlinkSync(path.join(paths.configDir, "AGENTS.md"));
  const refreshed = refreshProfile({ assetsRoot: repoRoot, env });
  assert.ok(refreshed.messages.some((message) => message.includes("Linked")));
  assert.equal(fs.existsSync(path.join(paths.configDir, "AGENTS.md")), true);
  assert.equal(statusProfile({ env }).issues.length, 0);
});

test("restart-service runs opencode and handles missing/failing binary", (t) => {
  const { root, env: baseEnv } = setup(t);
  const fake = fakeOpencode(root, baseEnv, 0);
  const result = installProfile({
    profile: "default",
    assetsRoot: repoRoot,
    env: fake.env,
    restartService: true,
  });
  assert.ok(result.messages.some((message) => message.includes("Restarted OpenCode")));
  assert.equal(fs.readFileSync(fake.log, "utf8").trim(), "service restart");

  const dryRoot = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-restart-dry-"));
  t.after(() => fs.rmSync(dryRoot, { recursive: true, force: true }));
  const dryBase = {
    ...baseEnv,
    HOME: path.join(dryRoot, "home"),
    XDG_CONFIG_HOME: path.join(dryRoot, "config"),
    XDG_DATA_HOME: path.join(dryRoot, "data"),
    XDG_STATE_HOME: path.join(dryRoot, "state"),
  };
  const dryFake = fakeOpencode(dryRoot, dryBase);
  const dry = installProfile({
    profile: "default",
    assetsRoot: repoRoot,
    env: dryFake.env,
    dryRun: true,
    restartService: true,
  });
  assert.ok(dry.messages.some((message) => message.includes("Would run: opencode service restart")));
  assert.equal(fs.existsSync(dryFake.log), false);

  const failRoot = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-restart-fail-"));
  t.after(() => fs.rmSync(failRoot, { recursive: true, force: true }));
  const failBase = {
    ...baseEnv,
    HOME: path.join(failRoot, "home"),
    XDG_CONFIG_HOME: path.join(failRoot, "config"),
    XDG_DATA_HOME: path.join(failRoot, "data"),
    XDG_STATE_HOME: path.join(failRoot, "state"),
  };
  const failFake = fakeOpencode(failRoot, failBase, 1);
  assert.throws(
    () =>
      installProfile({
        profile: "default",
        assetsRoot: repoRoot,
        env: failFake.env,
        restartService: true,
      }),
    /opencode service restart failed/,
  );

  const missingRoot = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-restart-missing-"));
  t.after(() => fs.rmSync(missingRoot, { recursive: true, force: true }));
  const emptyBin = path.join(missingRoot, "empty-bin");
  fs.mkdirSync(emptyBin);
  const missing = installProfile({
    profile: "default",
    assetsRoot: repoRoot,
    env: {
      ...baseEnv,
      HOME: path.join(missingRoot, "home"),
      XDG_CONFIG_HOME: path.join(missingRoot, "config"),
      XDG_DATA_HOME: path.join(missingRoot, "data"),
      XDG_STATE_HOME: path.join(missingRoot, "state"),
      PATH: emptyBin,
    },
    restartService: true,
  });
  assert.ok(missing.messages.some((message) => message.includes("was not found on PATH")));
});

test("doctor detects broken links and validates against a supplied schema", async (t) => {
  const { env, paths } = setup(t);
  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  const ok = await doctorProfile({
    env,
    schema: { type: "object", required: ["$schema"] },
    schemaLabel: "fixture",
  });
  assert.equal(ok.ok, true);

  const failSchema = await doctorProfile({
    env,
    schema: { type: "object", required: ["definitelyMissing"] },
    schemaLabel: "fixture",
  });
  assert.equal(failSchema.ok, false);
  assert.ok(failSchema.checks.some((check) => check.name.includes("config schema") && !check.ok));

  fs.unlinkSync(path.join(paths.configDir, "AGENTS.md"));
  const broken = statusProfile({ env });
  assert.ok(broken.issues.some((issue) => issue.includes("Missing link")));
  const doctor = await doctorProfile({ env });
  assert.equal(doctor.ok, false);
});

test("doctor detects invalid config JSON", async (t) => {
  const { env, paths } = setup(t);
  installProfile({ profile: "default", assetsRoot: repoRoot, env });
  const source = path.join(paths.profilesDir, "default", "opencode.json");
  fs.chmodSync(source, 0o644);
  fs.writeFileSync(source, "{ invalid");
  const doctor = await doctorProfile({ env });
  assert.equal(doctor.ok, false);
  assert.ok(doctor.checks.some((check) => check.name === "config JSON" && !check.ok));
});
