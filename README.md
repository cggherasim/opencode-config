# opencode-kit

Composable modules, curated presets, and managed configuration for
[OpenCode](https://opencode.ai/).

`opencode-kit` is a standalone Go CLI. It resolves selected modules or presets
into a complete OpenCode configuration tree, stores it in a managed directory,
and symlinks the supported entries into your global OpenCode config. Switch
configurations safely, inspect what will happen before installing, and check
that links and configuration stay healthy.

[![CI](https://github.com/cggherasim/opencode-kit/actions/workflows/ci.yml/badge.svg)](https://github.com/cggherasim/opencode-kit/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26.12%2B-00ADD8?logo=go&logoColor=white)](go.mod)

## Install

### Homebrew (macOS and Linux)

```bash
brew install cggherasim/tap/opencode-kit
```

### Scoop (Windows)

```powershell
scoop bucket add cggherasim https://github.com/cggherasim/scoop-bucket
scoop install opencode-kit
```

Windows installations use symlinks for managed OpenCode config entries; enable
Developer Mode or use an account permitted to create symlinks.

### Bootstrap script (Linux and macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-kit/main/install.sh | sh
```

Options:

```bash
# Replace vX.Y.Z with a published release tag
curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-kit/main/install.sh | sh -s -- --version vX.Y.Z --dir ~/.local/bin
```

### Go

```bash
go install github.com/cggherasim/opencode-kit/cmd/opencode-kit@latest
```

### Direct downloads

[GitHub Releases](https://github.com/cggherasim/opencode-kit/releases) contain
binaries and packages for:

- Linux: amd64, arm64 (`.tar.gz`, `.deb`, `.rpm`, `.apk`)
- macOS: amd64, arm64 (`.tar.gz`)
- Windows: amd64, arm64 (`.zip`)

Every archive is covered by `checksums.txt`, and published release artifacts
include GitHub build provenance attestations. Verify an archive's attestation
with `gh attestation verify <archive> --repo cggherasim/opencode-kit` when
independent authenticity verification is required.

Release tags use `vMAJOR.MINOR.PATCH`. Install a specific release with
`install.sh --version TAG` or
`go install github.com/cggherasim/opencode-kit/cmd/opencode-kit@TAG`, using a
tag from [Releases](https://github.com/cggherasim/opencode-kit/releases).

## Quick start

```bash
# Interactive preset/module selector
opencode-kit install

# Or install named presets/modules directly
opencode-kit install starter --dry-run
opencode-kit install starter
opencode-kit install blood opencode-go playwright

# Check the installation
opencode-kit status
opencode-kit doctor
```

`install`, `refresh`, and `doctor --fix` automatically restart OpenCode's
shared background service when it is already running and `opencode` is on
`PATH`. Use `--no-restart-service` to disable this or `--restart-service` to
force a restart. When the service is not running, or an automatic restart fails,
the CLI prints a manual restart reminder/warning and keeps the install result.

## What you get

- **Modules** — atomic building blocks with config fragments and file overlays.
- **Presets** — flat shortcuts that expand to ordered module lists, with no
  inheritance or hidden layering.
- **Custom modules and presets** — add them under
  `$XDG_CONFIG_HOME/opencode-kit/` or pass `--user-dir`; user entries override
  built-ins by ID.
- **Deterministic resolution** — JSON/JSONC config fragments deep-merge with
  predictable rules and files overlay in module order.
- **Scaffolding** — `init module` and `init preset` create validated custom
  content that layers over built-ins.
- **Preview and validation** — `--dry-run` previews resolved modules,
  config/file changes, link actions, and restart plans; `diff` previews changes
  against the active installation; `validate` checks config files or rendered
  trees.
- **Self-update** — `update` downloads the matching release, verifies
  `checksums.txt`, and atomically replaces the binary.
- **Managed installs** — resolved output lives in a managed directory; only
  known root entries are symlinked into `~/.config/opencode`.
- **Safe changes** — conflicts stop the install unless `--force` backs up the
  existing path first. Switching selections updates only opencode-kit-owned
  links.
- **Health checks** — `status` (including `--short`), `doctor`, `doctor --fix`,
  inactive user-content validation, optional OpenCode JSON schema validation,
  and skill override drift checks.
- **Shell completions** — generate completions or install them to standard
  user locations with `completion --install`.
- **Stable 1.x contracts** — documented CLI, JSON, state, and manifest
  compatibility for the 1.x series; see [Compatibility](docs/compatibility.md).
- **Batteries included, optional** — safety defaults, neutral agents,
  OpenCode-adapted skill overrides, expanded workflow commands, security review
  commands, built-in formatters, curated frontend/AWS/authoring skill packs,
  Context7 MCP, OpenCode Go model routing, Playwright MCP, and a Blood language
  skill module.

## Modules

Modules are reusable building blocks under `modules/<id>/`:

```text
modules/<id>/
├── module.json         # name + description
├── config.json|jsonc   # optional opencode.json fragment
└── files/              # optional files overlaid into the output tree
```

Built-in modules:

| Module | What it adds |
| --- | --- |
| `safety` | Safe permissions, `AGENTS.md`, expanded watcher ignores, compaction settings, todo tracking, and safe defaults. |
| `agents` | Neutral primary and subagent definitions, including `docs-writer` and read-only reviewers, without provider-specific models. |
| `skill-overrides` | OpenCode-adapted skill overrides with provenance and drift metadata. |
| `security-commands` | `/security-review` and `/threat-model` commands. |
| `workflow-commands` | `/commit`, `/pr`, `/simplify`, `/review`, `/docs`, `/explain`, `/verify`, and `/debug` commands. |
| `formatters` | Enables OpenCode built-in formatters for supported languages after edits. |
| `frontend-skills` | Frontend design, accessibility, UI review, browser testing, React performance, and animation skills. |
| `aws-skills` | AWS auth, CDK, IAM, networking, serverless, S3 security, and Well-Architected review skills. |
| `authoring-skills` | Skills for creating agent skills, building MCP servers, discovering skills, and tightening prose. |
| `context7-mcp` | Remote Context7 MCP server for current library documentation and code examples. |
| `opencode-go-models` | OpenCode Go model routing. |
| `playwright-mcp` | Local Playwright MCP server configuration. |
| `blood-skill` | Upstream Blood skill snapshot and `/blood` command. |

Custom modules live in `$XDG_CONFIG_HOME/opencode-kit/modules/` (or under the
root passed with `--user-dir`):

```text
$XDG_CONFIG_HOME/opencode-kit/modules/<id>/module.json
```

A user module directory replaces the built-in module with the same ID as a
whole unit. Scaffold a new module with:

```bash
opencode-kit init module my-module
opencode-kit init preset my-preset --modules safety,agents,skill-overrides,my-module
```

## Presets

Presets are flat shortcuts under `presets/<id>.json`:

```json
{
  "name": "blood",
  "description": "Workflow workspace with the Blood skill and /blood command.",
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

Built-in presets:

| Preset | Modules |
| --- | --- |
| `starter` | `safety`, `agents`, `skill-overrides` |
| `workflow` | `starter` + `security-commands`, `workflow-commands`, `formatters` |
| `blood` | `workflow` + `blood-skill` |
| `opencode-go` | `workflow` + `opencode-go-models` |
| `playwright` | `workflow` + `playwright-mcp` |
| `frontend` | `workflow` + `playwright-mcp`, `frontend-skills` |
| `aws` | `workflow` + `aws-skills` |
| `authoring` | `workflow` + `authoring-skills` |
| `all` | every built-in module |

Presets are shortcuts only: they have no config, files, or inheritance. Custom
presets live in `$XDG_CONFIG_HOME/opencode-kit/presets/<id>.json`.

List modules and presets:

```bash
opencode-kit modules
opencode-kit presets
```

Install multiple presets or modules in one command:

```bash
opencode-kit install blood opencode-go playwright
opencode-kit install starter my-local-module
```

Presets expand in selection order, extra modules append, and duplicates are
removed while preserving first occurrence. `opencode-kit install` with no names
prompts for one or more presets, then offers optional extra modules.

Inspect the resolved output without writing files:

```bash
opencode-kit build starter
opencode-kit build blood opencode-go playwright
```

Write the full resolved tree to an empty directory:

```bash
opencode-kit build starter --out ./preview
```

## Common combinations

```bash
# Safe starter
opencode-kit install starter

# Starter plus security and workflow commands
opencode-kit install workflow

# Blood development workspace
opencode-kit install blood

# OpenCode Go model routing workspace
opencode-kit install opencode-go

# Playwright MCP workspace
opencode-kit install playwright

# Frontend workspace with Playwright MCP and frontend skills
opencode-kit install frontend

# AWS workspace with curated AWS skills
opencode-kit install aws

# Skill and MCP authoring workspace
opencode-kit install authoring

# Add Context7 documentation lookup to a workflow workspace
opencode-kit install workflow context7-mcp

# Blood + OpenCode Go + Playwright
opencode-kit install blood opencode-go playwright

# All built-in modules
opencode-kit install all

# Custom module added to the starter set
opencode-kit init module my-module
opencode-kit install starter my-module
```

## CLI

```text
opencode-kit install [preset|module...] [--force] [--dry-run] [--restart-service|--no-restart-service] [--config-dir DIR] [--user-dir DIR]
opencode-kit init module <id> [--description TEXT] [--user-dir DIR]
opencode-kit init preset <id> --modules ID,ID... [--description TEXT] [--user-dir DIR]
opencode-kit modules [--json] [--user-dir DIR]
opencode-kit presets [--json] [--user-dir DIR]
opencode-kit build [preset|module...] [--out DIR] [--user-dir DIR]
opencode-kit status [--json] [--short] [--config-dir DIR]
opencode-kit refresh [--dry-run] [--restart-service|--no-restart-service] [--config-dir DIR] [--user-dir DIR]
opencode-kit doctor [--schema | --schema-file PATH] [--json] [--config-dir DIR] [--user-dir DIR] [--fix] [--dry-run] [--restart-service|--no-restart-service]
opencode-kit diff [preset|module...] [--user-dir DIR] [--config-dir DIR] [--json] [--exit-code]
opencode-kit validate PATH [--schema | --schema-file PATH] [--json]
opencode-kit uninstall [--dry-run] [--purge] [--config-dir DIR]
opencode-kit drift [--record] [--quiet] [--upstream-dir DIR] [--modules-dir DIR]
opencode-kit completion <bash|zsh|fish|powershell>
opencode-kit completion --install [--shell SHELL] [--dry-run]
opencode-kit update [--check] [--version TAG] [--dry-run] [--restart-service] [--json]
```

### `install`

1. Resolves selected presets/modules to an ordered deduplicated module list.
2. Previews or performs a preflight conflict check.
3. Validates `opencode.json` and file paths.
4. Renders the complete tree into the managed directory using an atomic swap.
5. Links supported root entries into the OpenCode config directory.
6. Validates links and writes installation state.
7. Restarts the OpenCode background service automatically when it is running.

Re-running `install` without `--user-dir` uses the default user content root.
The installed module list is stored explicitly in state; presets are not stored
as identities.

### Managed entries

Only the following root entries are ever symlinked:

- `opencode.json`
- `AGENTS.md`
- `agents/`
- `skills/`
- `commands/`
- `themes/`
- `plugins/`
- `cli.json`

Entries not present in the selected modules are not linked. If a previous
installation owned an entry that the new selection no longer provides, its
owned symlink is removed.

### Managed paths

| Path | Default |
| --- | --- |
| Config target | `$XDG_CONFIG_HOME/opencode` or `~/.config/opencode` |
| User content | `$XDG_CONFIG_HOME/opencode-kit/{modules,presets}` or `~/.config/opencode-kit/{modules,presets}` |
| Managed output | `$XDG_DATA_HOME/opencode-kit/managed` or `~/.local/share/opencode-kit/managed` |
| State | `$XDG_STATE_HOME/opencode-kit/state.json` or `~/.local/state/opencode-kit/state.json` |

### Backups and force

Without `--force`, an existing file, directory, or foreign symlink at a managed
destination blocks installation. With `--force`, the existing entry is moved to
a timestamped sibling path such as `AGENTS.md.bak.20270101T120000Z` before the
new symlink is created.

`--dry-run` validates the plan without creating or modifying files. It prints
the resolved module list, config/file previews for existing managed trees, link
actions, and the planned service restart.

## Health checks

`opencode-kit status` reports the installed modules, managed tree, custom user
directory, user overrides, matching presets, link statuses, and issues.
`--short` prints a single-line `installed: ...` or `not installed` summary for
scripts. `opencode-kit doctor` validates state, the selected modules, managed
output contents, symlinks, config JSON, user module/preset registries, broken
preset references, and reported user overrides. Add schema
validation with:

```bash
opencode-kit doctor --schema
opencode-kit doctor --schema-file ./local-schema.json
opencode-kit doctor --json
```

`opencode-kit validate PATH` validates any JSON/JSONC config file or rendered
configuration directory, optionally against a schema. `opencode-kit diff`
previews config and file differences against the current installation; add
`--exit-code` for scripting.

`opencode-kit doctor --fix` safely re-renders stale managed content and repairs
missing owned symlinks without overwriting non-owned paths. Use
`doctor --fix --dry-run` to preview repairs; `--restart-service` and
`--no-restart-service` control the post-repair service restart.

`opencode-kit refresh` re-renders and relinks the active modules after upgrading
the CLI or editing user modules.

`opencode-kit uninstall --purge` removes owned symlinks, state, and managed
module data under `$XDG_DATA_HOME/opencode-kit`; user modules and presets in
`$XDG_CONFIG_HOME/opencode-kit` are left untouched. The default `uninstall` keeps
managed data.

Shell completions are generated with `opencode-kit completion bash|zsh|fish|powershell`.
Use `opencode-kit completion --install [--shell SHELL] [--dry-run]` to write the
completion file to the standard user location and print any remaining shell
configuration steps.

`opencode-kit update` installs the latest release binary after verifying its
SHA-256 checksum and preserves executable permissions. Use
`opencode-kit update --check` to check availability, `--version vX.Y.Z` to pin a
release, `--dry-run` to preview without writing, or `--restart-service` to
restart the OpenCode background service after updating. Homebrew/Scoop installs
should normally be updated through their package manager.

## Blood workflow

The `blood` preset adds the upstream Blood skill and `/blood` OpenCode command.
Install the Blood toolchain, then install the OpenCode integration:

```bash
curl -fsSL https://blood-lang.org/install.sh | sh
export PATH="$HOME/.blood/bin:$PATH"

opencode-kit install blood
```

In OpenCode, use `/blood` or ask for work on `.blood` files, `package.blood`, or
Blood diagnostics. See [Blood workflow](docs/blood.md) for the quickstart,
platform requirements, `/blood` usage, and snapshot provenance.

## Skill overrides and drift

Adapted skill overrides live in:

```text
modules/skill-overrides/files/skills/
```

Their provenance and upstream baseline hashes are recorded in
`modules/skill-overrides/manifest.json` and documented in
`modules/skill-overrides/README.md`. Executable bits on override files are
inferred from the `#!` shebang so embedded assets preserve script permissions.

The Blood skill lives in `modules/blood-skill/files/skills/blood/` and is a
snapshot of the upstream [anomalyco/blood](https://github.com/anomalyco/blood)
skill with provenance in `modules/blood-skill/README.md`.

Additional curated skill packs ship in `frontend-skills`, `aws-skills`, and
`authoring-skills`. Each pack keeps its source commits and license notes in its
module README, and third-party notices live in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Maintainers can check for upstream skill drift from the repository checkout:

```bash
opencode-kit drift
opencode-kit drift --record
```

`drift` compares installed upstream copies in `~/.agents/skills` against the
recorded snapshot and exits non-zero when files were added, removed, or changed.
Use `--modules-dir` when running outside the repository root.

## Documentation

- [Architecture](docs/architecture.md)
- [Modules](docs/modules.md)
- [Presets](docs/presets.md)
- [Blood workflow](docs/blood.md)
- [CLI reference](docs/cli.md)
- [Compatibility and stability](docs/compatibility.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Security](docs/security.md)
- [Contributing](docs/contributing.md)
- [Third-party notices](THIRD_PARTY_NOTICES.md)

## Development

Requires Go 1.26.12 or newer.

```bash
gofmt -w .
go vet ./...
go test ./...
go build ./...
goreleaser check
goreleaser release --snapshot --clean --skip=publish
```

Tests use temporary XDG directories and do not touch your real OpenCode
configuration.

## License

MIT. Third-party skill notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
