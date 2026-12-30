import fs from "node:fs";

import { Ajv2020, type ValidateFunction } from "ajv/dist/2020.js";

import { KitError } from "./errors.js";
import { parseJsonc } from "./json.js";

async function fetchJson(url: string, label: string): Promise<unknown> {
  let response: Response;
  try {
    response = await fetch(url, { signal: AbortSignal.timeout(15000) });
  } catch (error) {
    throw new KitError(`Could not fetch ${label} from ${url}: ${(error as Error).message}`);
  }
  if (!response.ok) {
    throw new KitError(`Could not fetch ${label} from ${url}: HTTP ${response.status}`);
  }
  return parseJsonc(await response.text(), `${label} ${url}`);
}

export async function loadSchema(source: string): Promise<unknown> {
  if (/^https?:\/\//i.test(source)) {
    return fetchJson(source, "schema");
  }
  const filePath = source.startsWith("file://") ? new URL(source) : source;
  let text: string;
  try {
    text = fs.readFileSync(filePath, "utf8");
  } catch (error) {
    throw new KitError(`Could not read schema file ${source}: ${(error as Error).message}`);
  }
  return parseJsonc(text, `schema ${source}`);
}

function collectExternalRefs(schema: unknown, output: Set<string>): void {
  if (typeof schema !== "object" || schema === null) {
    return;
  }
  if (Array.isArray(schema)) {
    for (const item of schema) collectExternalRefs(item, output);
    return;
  }
  for (const [key, value] of Object.entries(schema as Record<string, unknown>)) {
    if (key === "$ref" && typeof value === "string" && /^https?:\/\//i.test(value)) {
      output.add(value.split("#")[0]);
    } else {
      collectExternalRefs(value, output);
    }
  }
}

async function addExternalSchemas(
  ajv: Ajv2020,
  schema: unknown,
  loaded: Set<string>,
): Promise<void> {
  const refs = new Set<string>();
  collectExternalRefs(schema, refs);
  for (const base of refs) {
    if (loaded.has(base)) continue;
    loaded.add(base);
    const external = await fetchJson(base, "referenced schema");
    ajv.addSchema(external as object, base);
    await addExternalSchemas(ajv, external, loaded);
  }
}

export async function validateAgainstSchema(
  config: unknown,
  schema: unknown,
): Promise<{ valid: boolean; errors: string[] }> {
  if (typeof schema !== "object" || schema === null || Array.isArray(schema)) {
    throw new KitError("Schema must be a JSON object");
  }
  let validate: ValidateFunction;
  try {
    const ajv = new Ajv2020({ allErrors: true, strict: false });
    await addExternalSchemas(ajv, schema, new Set());
    validate = ajv.compile(schema as object);
  } catch (error) {
    if (error instanceof KitError) throw error;
    throw new KitError(`Invalid JSON schema: ${(error as Error).message}`);
  }
  const valid = validate(config) === true;
  const errors = valid
    ? []
    : (validate.errors ?? []).map(
        (error) => `${error.instancePath || "/"} ${error.message ?? "is invalid"}`,
      );
  return { valid, errors };
}
