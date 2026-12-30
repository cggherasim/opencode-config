import { parse, printParseErrorCode, type ParseError } from "jsonc-parser";

import { KitError } from "./errors.js";

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function parseJsonc(text: string, label = "JSON"): unknown {
  const errors: ParseError[] = [];
  const value = parse(text, errors, {
    allowTrailingComma: true,
    disallowComments: false,
  });
  if (errors.length > 0) {
    const first = errors[0];
    throw new KitError(
      `Invalid ${label}: ${printParseErrorCode(first.error)} at offset ${first.offset}`,
    );
  }
  return value;
}

export function parseJsoncObject(text: string, label = "JSON"): Record<string, unknown> {
  const value = parseJsonc(text, label);
  if (!isPlainObject(value)) {
    throw new KitError(`${label} must contain a JSON object at the top level`);
  }
  return value;
}

export function cloneJson<T>(value: T): T {
  return structuredClone(value);
}

export function deepMerge(base: unknown, overlay: unknown): unknown {
  if (overlay === null) {
    return undefined;
  }
  if (!isPlainObject(overlay)) {
    return cloneJson(overlay);
  }

  const result: Record<string, unknown> = isPlainObject(base) ? cloneJson(base) : {};
  for (const [key, value] of Object.entries(overlay)) {
    if (value === null) {
      delete result[key];
      continue;
    }
    const merged = deepMerge(result[key], value);
    if (merged === undefined) {
      delete result[key];
    } else {
      result[key] = merged;
    }
  }
  return result;
}

export function mergeConfigObjects(
  base: Record<string, unknown>,
  overlay: Record<string, unknown>,
): Record<string, unknown> {
  const merged = deepMerge(base, overlay);
  if (!isPlainObject(merged)) {
    return {};
  }
  return merged;
}

export function stringifyConfig(config: Record<string, unknown>): string {
  return `${JSON.stringify(config, null, 2)}\n`;
}
