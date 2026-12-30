# Profiles

Profiles are complete configurations assembled from components.

## Layout

```text
profiles/<id>/
├── profile.json        # required metadata and composition
├── config.json|jsonc   # optional profile-level config overlay
└── files/              # optional profile-level file overlay
```

Example:

```json
{
  "name": "maintainer",
  "description": "Maintainer profile with DeepSeek routing and Playwright MCP.",
  "extends": "default",
  "components": ["model-go-deepseek", "mcp-playwright", "security", "workflow-commands"]
}
```

`name` must match the directory name.

## Resolution order

1. Parent profile (if `extends` is set), resolved recursively.
2. Components listed by the parent, then by the child.
3. Each profile's own config fragment and file overlay after its components.

Cycles are rejected with a descriptive error. Components and profiles apply in
a deterministic order.

## Config and file merging

- Config fragments are JSON or JSONC.
- Objects merge recursively; arrays replace; `null` deletes a key.
- Files overlay by relative path; later sources win.
- Only allow-listed top-level entries are accepted (`opencode.json`,
  `AGENTS.md`, `agents`, `skills`, `commands`, `themes`, `plugins`, `cli.json`).
- Files named `opencode.json` are rejected; use config fragments instead.

## Built-in profiles

### `default`

```json
{
  "components": ["safety", "agents", "skills-overrides"]
}
```

Secure starter with no provider-specific model assumptions. MCP and extra
commands remain opt-in.

### `maintainer`

Extends `default` and adds:

- `model-go-deepseek` — OpenCode Go DeepSeek routing.
- `mcp-playwright` — local Playwright MCP server.
- `security` — security review commands.
- `workflow-commands` — commit/PR/simplify commands.

The resolved `opencode.json` for this profile matches the maintainer's previous
configuration; the `commands/` additions come from the optional components. The
Go renderer sorts object keys when writing `opencode.json`; the resulting
configuration is semantically identical to the previous fixture.

## Creating a profile

1. Create `profiles/<id>/profile.json`.
2. List components in order.
3. Optionally add a profile-level `config.jsonc` or `files/` overlay.
4. Verify with:

```bash
opencode-kit build <id>
opencode-kit build <id> --out /tmp/opencode-kit-preview
```
