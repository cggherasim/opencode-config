# Modules

Modules are reusable building blocks under `modules/<id>/`.

## Layout

```text
modules/<id>/
├── module.json         # required metadata: name, description
├── config.json         # optional opencode.json fragment
├── config.jsonc        # optional JSONC fragment (use one config file only)
└── files/              # optional file overlay
```

`module.json`:

```json
{
  "name": "safety",
  "description": "Safe defaults for permissions, instructions, and compaction."
}
```

`name` must match the directory name and use lowercase letters, digits, and
hyphens. Custom modules live under
`$XDG_CONFIG_HOME/opencode-kit/modules/` (or a root selected with `--user-dir`)
and layer over built-in modules. A user module directory replaces the built-in
module with the same ID as a whole unit.

## Included modules

### `safety`

Base OpenCode settings: permissions, `AGENTS.md`, watcher rules, compaction,
snapshots, and subagent depth.

### `agents`

Neutral agent definitions and reviewer instructions. No provider-specific model
fields are included, so configurations can choose models separately.

### `skill-overrides`

OpenCode-adapted third-party skill overrides with provenance and drift metadata.
Its manifest is in `modules/skill-overrides/manifest.json`.

### `security-commands`

Optional security command files:

- `/security-review` — uses the read-only `security-reviewer` agent.
- `/threat-model` — uses the `plan` agent to produce a focused threat model.

### `workflow-commands`

Optional command files:

- `/commit` — review changes and create focused commits.
- `/pr` — prepare or update a pull request.
- `/simplify` — simplify recent changes without changing behavior.

### `opencode-go-models`

OpenCode Go model routing used by the `opencode-go` preset.

### `playwright-mcp`

Local Playwright MCP server configuration.

### `blood-skill`

Snapshot of the upstream [anomalyco/blood](https://github.com/anomalyco/blood)
skill plus a `/blood` command. See `modules/blood-skill/README.md` for snapshot
provenance.

## Writing a module

1. Create `$XDG_CONFIG_HOME/opencode-kit/modules/<id>/module.json` (or run
   `opencode-kit init module <id>`), or add under `modules/<id>/` for built-ins.
2. Add `config.json` or `config.jsonc` if the module contributes config.
3. Add `files/` if it contributes files. Only allowed root entries are
   permitted. Files beginning with `#!` are installed executable; other files
   use `0644`.
4. Create or update a preset in `presets/<id>.json` if the module should be
   available as part of a shortcut.
5. Add tests if you change resolver behavior or ship new file content.

Keep modules small and single-purpose. Provider-specific models belong in a
model module; reusable instructions and agents belong in neutral modules.
