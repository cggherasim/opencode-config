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

Base OpenCode settings: permissions, `AGENTS.md`, expanded watcher ignores,
compaction with retained recent context, snapshots, todo tracking, and subagent
depth.

### `agents`

Neutral agent definitions and reviewer instructions, including `build`,
`deep-build`, `plan`, `explore`, `scout`, `implementer`, `docs-writer`,
`code-reviewer`, and `security-reviewer`. No provider-specific model fields are
included, so configurations can choose models separately.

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
- `/pr` — run validation and prepare or update a pull request.
- `/simplify` — simplify recent changes without changing behavior.
- `/review` — run the read-only `code-reviewer` agent on changes.
- `/docs` — update Markdown documentation with the `docs-writer` agent.
- `/explain` — explain code or behavior in a read-only background session.
- `/verify` — run repository-required validation and report exact outcomes.
- `/debug` — reproduce and systematically debug a bug or failing test.

### `formatters`

Enables OpenCode's built-in formatters. OpenCode runs a formatter after edits
only when its executable or project dependency is available.

### `frontend-skills`

Curated frontend skills:

- `frontend-design` — distinctive visual design guidance.
- `accessibility` — WCAG 2.2 audit and remediation guidance.
- `web-design-guidelines` — Web Interface Guidelines review.
- `webapp-testing` — Playwright-based local web app testing.
- `vercel-react-best-practices` — React and Next.js performance rules.
- `improve-animations` — motion review, audit, and fix workflows.

Provenance and license details are in `modules/frontend-skills/README.md`.

### `aws-skills`

Curated AWS skills:

- `aws-auth` — Cognito authentication and authorization.
- `aws-cdk` — CDK authoring, deployment, and troubleshooting.
- `aws-iam` — IAM roles, policies, trust, and condition operators.
- `aws-networking` — Route 53, CloudFront, Transit Gateway, Direct Connect,
  VPN, WAF, and Shield.
- `aws-serverless` — Lambda, API Gateway, EventBridge, Step Functions, and
  event-driven architecture.
- `aws-well-architected-review` — evidence-backed Well-Architected reviews and
  guardrails.
- `securing-s3-buckets` — secure S3 creation, audit, encryption, and remediations.

Provenance and license details are in `modules/aws-skills/README.md`.

### `authoring-skills`

Skills for creating and extending agent tooling:

- `skill-creator` — create, edit, evaluate, and optimize skills.
- `mcp-builder` — build high-quality MCP servers.
- `find-skills` — discover and install skills from the ecosystem.
- `stop-slop` — remove predictable AI writing patterns from prose.

Provenance and license details are in `modules/authoring-skills/README.md`.

### `context7-mcp`

Configures the remote Context7 MCP server
(`https://mcp.context7.com/mcp`) for current library documentation and code
examples. It is optional and not included in workflow-based presets; install it
explicitly or use `all`.

### `opencode-go-models`

OpenCode Go model routing used by the `opencode-go` preset.

### `playwright-mcp`

Local Playwright MCP server configuration, pinned to
`@playwright/mcp@0.0.88` for reproducible execution. Update the pin deliberately
when upgrading the Playwright MCP tooling.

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
