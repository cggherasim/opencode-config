import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";

import { loadSchema, validateAgainstSchema } from "../dist/lib/schema.js";

test("schema validation reports valid and invalid configs", async () => {
  const schema = {
    type: "object",
    required: ["model"],
    properties: { model: { type: "string" } },
  };
  assert.deepEqual(await validateAgainstSchema({ model: "x" }, schema), { valid: true, errors: [] });
  const invalid = await validateAgainstSchema({ model: 1 }, schema);
  assert.equal(invalid.valid, false);
  assert.ok(invalid.errors.length > 0);
});

test("loadSchema reads a local schema file", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "opencode-kit-schema-"));
  const file = path.join(dir, "schema.json");
  fs.writeFileSync(file, '{ "type": "object" }');
  assert.deepEqual(await loadSchema(file), { type: "object" });
  fs.rmSync(dir, { recursive: true, force: true });
});
