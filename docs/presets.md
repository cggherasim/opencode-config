# Presets

Presets are flat named shortcuts that expand to ordered module lists.

## Layout

```text
presets/<id>.json
```

```json
{
  "name": "blood",
  "order": 30,
  "description": "Blood development workspace with the Blood skill, security commands, and workflow commands.",
  "modules": [
    "safety",
    "agents",
    "skill-overrides",
    "security-commands",
    "workflow-commands",
    "formatters",
    "blood-skill"
  ]
}
```

`name` must match the file name. Optional `order` is a non-negative integer used
to sort presets for listings and the interactive selector; built-ins use
`starter` 10, `workflow` 20, `blood` 30, `opencode-go` 40, `playwright` 50,
`frontend` 60, `aws` 70, `authoring` 80, and `all` 90. Presets without `order`
sort after ordered presets by name. Presets have no `extends`, config fragments, or file overlays; all behavior lives in
modules. Preset modules must be listed explicitly in order.

## Built-in presets

| Preset | Modules |
| --- | --- |
| `starter` | `safety`, `agents`, `skill-overrides` |
| `workflow` | `safety`, `agents`, `skill-overrides`, `security-commands`, `workflow-commands`, `formatters` |
| `blood` | `workflow` modules + `blood-skill` |
| `opencode-go` | `workflow` modules + `opencode-go-models` |
| `playwright` | `workflow` modules + `playwright-mcp` |
| `frontend` | `workflow` modules + `playwright-mcp` + `frontend-skills` |
| `aws` | `workflow` modules + `aws-skills` |
| `authoring` | `workflow` modules + `authoring-skills` |
| `all` | every built-in module, including skill packs, formatters, MCP servers, Blood, OpenCode Go models, and Playwright MCP |

`all` is validated by tests to include every built-in module.

## Custom presets

Custom presets live under `$XDG_CONFIG_HOME/opencode-kit/presets/` (or under the
root passed with `--user-dir`). User presets override built-in presets with the
same ID. The interactive selector lists presets in `order`/name order and a
blank selection defaults to `starter`.

## Selection and resolution

```bash
opencode-kit install starter
opencode-kit install blood opencode-go playwright
opencode-kit install starter my-local-module
```

- Presets expand to their module list in selection order.
- Extra module names are appended in command-line order.
- Duplicate modules are removed while preserving first occurrence.
- A name matching both a module and a preset is rejected as ambiguous.
- Unknown names are rejected with an error.
- Installing with no names opens the interactive selector.

Example: `blood opencode-go playwright` resolves to:

```text
safety
agents
skill-overrides
security-commands
workflow-commands
formatters
blood-skill
opencode-go-models
playwright-mcp
```

## Common combinations

```bash
opencode-kit install starter
opencode-kit install workflow
opencode-kit install blood
opencode-kit install opencode-go
opencode-kit install playwright
opencode-kit install frontend
opencode-kit install aws
opencode-kit install authoring
opencode-kit install workflow context7-mcp
opencode-kit install blood opencode-go playwright
opencode-kit install all
```

## Resolution order

1. Modules are applied in the selected order.
2. Each module's config fragment merges into the config object.
3. Each module's `files/` overlay applies by path.

Config fragments are JSON or JSONC. Objects merge recursively; arrays replace;
`null` deletes a key. Files overlay by relative path; later modules win. Only
allow-listed top-level entries are accepted (`opencode.json`, `AGENTS.md`,
`agents`, `skills`, `commands`, `themes`, `plugins`, `cli.json`). Files named
`opencode.json` are rejected; use a config fragment instead.

## Creating a preset

1. Create `$XDG_CONFIG_HOME/opencode-kit/presets/<id>.json` or run
   `opencode-kit init preset <id> --modules ID,ID...`.
2. List existing module IDs in the desired order.
3. Verify with:

```bash
opencode-kit presets
opencode-kit modules
opencode-kit build <id>
opencode-kit build <id> --out /tmp/opencode-kit-preview
opencode-kit validate /tmp/opencode-kit-preview
```
