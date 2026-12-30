import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const cli = path.join(repoRoot, "dist", "cli.js");
const fixture = JSON.parse(
  fs.readFileSync(path.join(repoRoot, "tests", "fixtures", "legacy-personal-config.json"), "utf8"),
);

function runCli(args, env = process.env) {
  return spawnSync(process.execPath, [cli, ...args], {
    cwd: repoRoot,
    env,
    encoding: "utf8",
  });
}

function tempEnv(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-cli-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = {
    ...process.env,
    HOME: path.join(root, "home"),
    XDG_CONFIG_HOME: path.join(root, "config"),
    XDG_DATA_HOME: path.join(root, "data"),
    XDG_STATE_HOME: path.join(root, "state"),
  };
  fs.mkdirSync(env.HOME, { recursive: true });
  return { root, env };
}

test("help, version, profiles, and build work", () => {
  assert.equal(runCli(["--help"]).status, 0);
  assert.equal(runCli(["--version"]).stdout.trim(), "0.1.0");

  const profiles = runCli(["profiles", "--json"]);
  assert.equal(profiles.status, 0);
  assert.deepEqual(
    JSON.parse(profiles.stdout).map((profile) => profile.name),
    ["default", "personal"],
  );

  const built = runCli(["build", "personal"]);
  assert.equal(built.status, 0);
  assert.deepEqual(JSON.parse(built.stdout), fixture);

  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-build-"));
  const out = path.join(dir, "out");
  const builtOut = runCli(["build", "default", "--out", out]);
  assert.equal(builtOut.status, 0);
  assert.equal(fs.existsSync(path.join(out, "opencode.json")), true);
  assert.equal(fs.existsSync(path.join(out, "skills", "brainstorming", "SKILL.md")), true);
  const nonEmpty = runCli(["build", "default", "--out", out]);
  assert.notEqual(nonEmpty.status, 0);
  fs.rmSync(dir, { recursive: true, force: true });

  assert.notEqual(runCli(["unknown-command"]).status, 0);
  assert.notEqual(runCli(["build", "nope"]).status, 0);
});

test("CLI install, status, doctor, uninstall lifecycle", (t) => {
  const { env } = tempEnv(t);
  const install = runCli(["install", "default"], env);
  assert.equal(install.status, 0, install.stderr);
  assert.match(install.stdout, /Installed profile "default"/);

  const status = runCli(["status", "--json"], env);
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).profile, "default");

  const doctor = runCli(["doctor", "--json"], env);
  assert.equal(doctor.status, 0, doctor.stderr);
  assert.equal(JSON.parse(doctor.stdout).ok, true);

  const schemaDir = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-schema-cli-"));
  const schemaFile = path.join(schemaDir, "schema.json");
  fs.writeFileSync(schemaFile, JSON.stringify({ type: "object", required: ["$schema"] }));
  const schemaDoctor = runCli(["doctor", "--schema-file", schemaFile], env);
  assert.equal(schemaDoctor.status, 0, schemaDoctor.stderr);
  fs.rmSync(schemaDir, { recursive: true, force: true });

  const uninstall = runCli(["uninstall", "--dry-run"], env);
  assert.equal(uninstall.status, 0);
  assert.match(uninstall.stdout, /Would remove/);
  assert.equal(runCli(["status"], env).status, 0);

  const removed = runCli(["uninstall"], env);
  assert.equal(removed.status, 0);
  assert.match(removed.stdout, /Removed/);
  assert.equal(runCli(["status"], env).status, 1);
});

test("CLI errors are reported with a non-zero exit code", (t) => {
  const { env } = tempEnv(t);
  const result = runCli(["install", "does-not-exist"], env);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /ERROR:/);
  assert.notEqual(runCli(["install", "--bogus"], env).status, 0);
});
