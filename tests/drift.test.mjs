import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";

import { checkDrift } from "../dist/lib/drift.js";
import { KitError } from "../dist/lib/errors.js";

function sha256(text) {
  return crypto.createHash("sha256").update(text).digest("hex");
}

test("drift detection reports changes and record updates the manifest", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-drift-"));
  const component = path.join(root, "components", "skills-overrides");
  fs.mkdirSync(path.join(component, "files", "skills", "demo"), { recursive: true });
  fs.writeFileSync(path.join(component, "files", "skills", "demo", "SKILL.md"), "local demo");
  const manifestPath = path.join(component, "manifest.json");
  fs.writeFileSync(
    manifestPath,
    JSON.stringify({
      version: 1,
      skills: {
        demo: {
          source: "example/demo",
          upstreamPath: "skills/demo",
          localChanges: "test",
          snapshotFiles: { "SKILL.md": sha256("upstream demo") },
        },
      },
    }),
  );
  const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
  assert.equal(manifest.skills.demo.snapshotFiles["SKILL.md"], sha256("upstream demo"));

  const upstream = path.join(root, "upstream");
  fs.mkdirSync(path.join(upstream, "demo"), { recursive: true });
  fs.writeFileSync(path.join(upstream, "demo", "SKILL.md"), "upstream demo");
  const clean = checkDrift({ assetsRoot: root, upstreamDir: upstream, quiet: true });
  assert.equal(clean.ok, true);
  assert.deepEqual(clean.messages, []);

  fs.writeFileSync(path.join(upstream, "demo", "SKILL.md"), "upstream changed");
  fs.writeFileSync(path.join(upstream, "demo", "NEW.md"), "new file");
  const drifted = checkDrift({ assetsRoot: root, upstreamDir: upstream });
  assert.equal(drifted.ok, false);
  assert.equal(drifted.drift.length, 1);
  assert.deepEqual(drifted.drift[0].changed, ["SKILL.md"]);
  assert.deepEqual(drifted.drift[0].added, ["NEW.md"]);

  const recorded = checkDrift({ assetsRoot: root, upstreamDir: upstream, record: true });
  assert.equal(recorded.ok, true);
  assert.deepEqual(recorded.recorded, ["demo"]);
  assert.equal(checkDrift({ assetsRoot: root, upstreamDir: upstream, quiet: true }).ok, true);

  fs.rmSync(path.join(upstream, "demo"), { recursive: true, force: true });
  assert.throws(
    () => checkDrift({ assetsRoot: root, upstreamDir: upstream }),
    KitError,
  );
});
