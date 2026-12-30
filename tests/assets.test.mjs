import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  listProfiles,
  resolveProfile,
  topLevelEntries,
} from "../dist/lib/assets.js";
import { KitError } from "../dist/lib/errors.js";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixture = JSON.parse(
  fs.readFileSync(path.join(repoRoot, "tests", "fixtures", "legacy-personal-config.json"), "utf8"),
);

function tempDir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-assets-"));
}

function writeComponent(root, name, { manifest, config, files }) {
  const dir = path.join(root, "components", name);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(
    path.join(dir, "component.json"),
    JSON.stringify(manifest ?? { name, description: `${name} component` }),
  );
  if (config !== undefined) {
    fs.writeFileSync(path.join(dir, "config.json"), JSON.stringify(config));
  }
  if (files) {
    for (const [relative, content] of Object.entries(files)) {
      const target = path.join(dir, "files", relative);
      fs.mkdirSync(path.dirname(target), { recursive: true });
      fs.writeFileSync(target, content);
    }
  }
}

function writeProfile(root, name, manifest, extra = {}) {
  const dir = path.join(root, "profiles", name);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, "profile.json"), JSON.stringify({ name, ...manifest }));
  if (extra.config !== undefined) {
    fs.writeFileSync(path.join(dir, "config.jsonc"), extra.config);
  }
  if (extra.files) {
    for (const [relative, content] of Object.entries(extra.files)) {
      const target = path.join(dir, "files", relative);
      fs.mkdirSync(path.dirname(target), { recursive: true });
      fs.writeFileSync(target, content);
    }
  }
}

test("listProfiles returns default and personal profiles", () => {
  const profiles = listProfiles(repoRoot);
  assert.deepEqual(
    profiles.map((profile) => profile.name),
    ["default", "personal"],
  );
  const personal = profiles.find((profile) => profile.name === "personal");
  assert.equal(personal.extends, "default");
  assert.ok(personal.components.includes("model-go-deepseek"));
  assert.ok(personal.components.includes("workflow-commands"));
});

test("default profile is a neutral secure starter", () => {
  const resolved = resolveProfile(repoRoot, "default");
  assert.deepEqual(resolved.components, ["safety", "agents", "skills-overrides"]);
  assert.equal(resolved.config.model, undefined);
  const agents = resolved.config.agents;
  assert.equal(typeof agents, "object");
  for (const agent of Object.values(agents)) {
    assert.equal(Object.prototype.hasOwnProperty.call(agent, "model"), false);
  }
  assert.equal(agents.title, undefined);
  assert.equal(agents.compaction, undefined);
  assert.ok(resolved.files.has("AGENTS.md"));
  assert.ok(resolved.files.has("agents/code-reviewer.md"));
  assert.ok(resolved.files.has("agents/security-reviewer.md"));
  assert.ok(resolved.files.has("skills/brainstorming/SKILL.md"));
  assert.deepEqual(topLevelEntries(resolved), ["opencode.json", "AGENTS.md", "agents", "skills"]);
});

test("personal profile reproduces the legacy config and adds commands", () => {
  const resolved = resolveProfile(repoRoot, "personal");
  assert.deepEqual(resolved.profileChain, ["default", "personal"]);
  assert.deepEqual(resolved.config, fixture);
  assert.ok(resolved.components.includes("security"));
  assert.ok(resolved.components.includes("workflow-commands"));
  assert.ok(resolved.files.has("commands/commit.md"));
  assert.ok(resolved.files.has("commands/security-review.md"));
  assert.ok(resolved.files.has("commands/threat-model.md"));
  assert.deepEqual(topLevelEntries(resolved), [
    "opencode.json",
    "AGENTS.md",
    "agents",
    "skills",
    "commands",
  ]);
});

test("component overlays, profile overlays, JSONC fragments, and null deletion", () => {
  const root = tempDir();
  writeComponent(root, "base", {
    config: { a: 1, nested: { x: 1, y: 2 }, list: [1, 2], remove: "yes" },
    files: { "AGENTS.md": "base instructions", "commands/a.md": "base command" },
  });
  writeComponent(root, "overlay", {
    config: { nested: { y: 3, z: 4 }, list: [9], remove: null },
    files: { "AGENTS.md": "overlay instructions", "skills/demo/SKILL.md": "demo" },
  });
  writeProfile(
    root,
    "parent",
    { components: ["base", "overlay"] },
  );
  writeProfile(
    root,
    "child",
    { extends: "parent" },
    {
      config: `{
        // profile overlay
        "nested": { "z": 5 },
        "child": true,
      }`,
      files: { "commands/b.md": "child command" },
    },
  );

  const resolved = resolveProfile(root, "child");
  assert.deepEqual(resolved.config, {
    a: 1,
    nested: { x: 1, y: 3, z: 5 },
    list: [9],
    child: true,
  });
  const read = (rel) => fs.readFileSync(resolved.files.get(rel).sourcePath, "utf8");
  assert.equal(read("AGENTS.md"), "overlay instructions");
  assert.equal(read("commands/a.md"), "base command");
  assert.equal(read("commands/b.md"), "child command");
  assert.equal(read("skills/demo/SKILL.md"), "demo");
});

test("invalid profiles and components are rejected", () => {
  const root = tempDir();
  writeProfile(root, "a", { extends: "b" });
  writeProfile(root, "b", { extends: "a" });
  assert.throws(() => resolveProfile(root, "a"), /cycle/i);

  writeProfile(root, "missing", { components: ["does-not-exist"] });
  assert.throws(() => resolveProfile(root, "missing"), /Component not found/);

  writeComponent(root, "bad-root", {
    files: { "README.md": "not allowed at root" },
  });
  writeProfile(root, "bad", { components: ["bad-root"] });
  assert.throws(() => resolveProfile(root, "bad"), /Unsupported top-level entry/);

  const mismatch = path.join(root, "components", "wrong");
  fs.mkdirSync(mismatch, { recursive: true });
  fs.writeFileSync(
    path.join(mismatch, "component.json"),
    JSON.stringify({ name: "other", description: "mismatch" }),
  );
  writeProfile(root, "uses-wrong", { components: ["wrong"] });
  assert.throws(() => resolveProfile(root, "uses-wrong"), /match/i);

  const profileDir = path.join(root, "profiles", "bad-meta");
  fs.mkdirSync(profileDir, { recursive: true });
  fs.writeFileSync(path.join(profileDir, "profile.json"), JSON.stringify({ unknown: true }));
  assert.throws(() => resolveProfile(root, "bad-meta"), /Unknown key/);
});

test("symlinks inside component files are rejected", () => {
  const root = tempDir();
  const component = path.join(root, "components", "linked");
  fs.mkdirSync(path.join(component, "files"), { recursive: true });
  fs.writeFileSync(
    path.join(component, "component.json"),
    JSON.stringify({ name: "linked", description: "linked" }),
  );
  fs.symlinkSync("/etc/hosts", path.join(component, "files", "AGENTS.md"));
  writeProfile(root, "linked", { components: ["linked"] });
  assert.throws(() => resolveProfile(root, "linked"), KitError);
});
