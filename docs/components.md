# Components

Components are reusable building blocks under `components/<id>/`.

## Layout

```text
components/<id>/
├── component.json       # required metadata: name, description
├── config.json          # optional opencode.json fragment
├── config.jsonc         # optional JSONC fragment (use one config file only)
└── files/               # optional file overlay
```

`component.json`:

```json
{
  "name": "safety",
  "description": "Safe defaults for permissions, instructions, and compaction."
}
```

`name` must match the directory name and use lowercase letters, digits, and
hyphens. Custom components live under `$XDG_CONFIG_HOME/opencode-kit/components/`
(or a root selected with `--assets-dir`) and layer over built-in components.

## Included components

### `safety`

Base OpenCode settings: permissions, `AGENTS.md`, watcher rules, compaction,
snapshots, and subagent depth.

### `agents`

Neutral agent definitions and reviewer instructions. No provider-specific model
fields are included, so the profile can choose models separately.

### `skills-overrides`

OpenCode-adapted third-party skill overrides with provenance and drift metadata.
Its manifest is in `components/skills-overrides/manifest.json`.

### `model-go-deepseek`

OpenCode Go DeepSeek routing used by the `maintainer` profile.

### `mcp-playwright`

Local Playwright MCP server configuration.

### `security`

Optional security command files:

- `/security-review` — uses the read-only `security-reviewer` agent.
- `/threat-model` — uses the `plan` agent to produce a focused threat model.

### `workflow-commands`

Optional command files:

- `/commit` — review changes and create focused commits.
- `/pr` — prepare or update a pull request.
- `/simplify` — simplify recent changes without changing behavior.

## Writing a component

1. Create `components/<id>/component.json`.
2. Add `config.json` or `config.jsonc` if the component contributes config.
3. Add `files/` if it contributes files. Only allowed root entries are
   permitted. Files beginning with `#!` are installed executable; other files
   use `0644`.
4. Reference it from a profile in `profiles/*/profile.json`.
5. Add tests if you change resolver behaviour or ship new file content.

Keep components small and single-purpose. Provider-specific models belong in a
model component; reusable instructions and agents belong in neutral components.
