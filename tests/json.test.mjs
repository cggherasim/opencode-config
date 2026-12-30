import assert from "node:assert/strict";
import test from "node:test";

import { deepMerge, parseJsonc, parseJsoncObject } from "../dist/lib/json.js";
import { KitError } from "../dist/lib/errors.js";

test("parseJsonc accepts comments and trailing commas", () => {
  const value = parseJsoncObject(`{
    // comment
    "a": 1,
    "b": ["x", "y",],
  }`);
  assert.deepEqual(value, { a: 1, b: ["x", "y"] });
});

test("parseJsonc rejects invalid JSONC", () => {
  assert.throws(() => parseJsonc(`{"a": }`, "test"), KitError);
});

test("deepMerge merges objects, replaces arrays, and deletes null keys", () => {
  const base = {
    a: 1,
    nested: { x: 1, y: 2 },
    list: [1, 2],
    removeMe: "value",
  };
  const overlay = {
    nested: { y: 3, z: 4 },
    list: [9],
    removeMe: null,
    added: true,
  };
  const merged = deepMerge(base, overlay);
  assert.deepEqual(merged, {
    a: 1,
    nested: { x: 1, y: 3, z: 4 },
    list: [9],
    added: true,
  });
  assert.deepEqual(base.nested, { x: 1, y: 2 });
  assert.deepEqual(base.list, [1, 2]);
});
