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

## Custom profiles and components

Built-in profiles and components are embedded in the binary. User assets are
loaded from `$XDG_CONFIG_HOME/opencode-kit/` by default:

```text
$XDG_CONFIG_HOME/opencode-kit/
├── profiles/<id>/
└── components/<id>/
```

User assets layer over the embedded assets. A user profile or component
directory with the same ID as a built-in replaces that directory as a unit, so
stale files from the lower layer are not inherited. Referencing built-in
components from a custom profile and custom components from a built-in or
custom profile both work. `--assets-dir DIR` selects a different user assets
root for `profiles`, `build`, `install`, `refresh`, `doctor`, and `diff`.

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

## Local config overlays

`--overlay FILE` accepts a repeatable JSON or JSONC object fragment applied
after profile resolution using the same merge rules (`null` deletes keys).
Overlays affect `opencode.json` only; use custom components/profiles for file
overlays. `install` records absolute overlay paths in state, and `refresh` and
`doctor` reuse them. Editing or removing an overlay file causes `doctor` to
report managed-content drift until `refresh` succeeds.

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

1. Create `$XDG_CONFIG_HOME/opencode-kit/profiles/<id>/profile.json` (or under
   the root passed with `--assets-dir`).
2. List built-in or user components in order.
3. Optionally add a profile-level `config.jsonc` or `files/` overlay.
4. Verify with:

```bash
opencode-kit profiles
opencode-kit build <id>
opencode-kit build <id> --out /tmp/opencode-kit-preview
opencode-kit validate /tmp/opencode-kit-preview
```
