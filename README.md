# opencode-kit

Composable profiles, reusable components, and managed configuration for
[OpenCode](https://opencode.ai/).

`opencode-kit` is a standalone Go CLI. It resolves a profile into a complete
OpenCode configuration tree, stores it in a managed directory, and symlinks the
supported entries into your global OpenCode config. Switch profiles safely,
inspect what will happen before installing, and check that links and
configuration stay healthy.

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

### Bootstrap script

```bash
curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-kit/main/install.sh | sh
```

Options:

```bash
curl -fsSL https://raw.githubusercontent.com/cggherasim/opencode-kit/main/install.sh | sh -s -- --version v0.1.0 --dir ~/.local/bin
```

### Go

```bash
go install github.com/cggherasim/opencode-kit/cmd/opencode-kit@latest
```

### Direct downloads

GitHub Releases contain binaries and packages for:

- Linux: amd64, arm64 (`.tar.gz`, `.deb`, `.rpm`, `.apk`)
- macOS: amd64, arm64 (`.tar.gz`)
- Windows: amd64, arm64 (`.zip`)

Every archive is covered by `checksums.txt`, and published release artifacts
include GitHub build provenance attestations.

Release tags use `vMAJOR.MINOR.PATCH`. Install a specific release with
`install.sh --version v0.2.0` or
`go install github.com/cggherasim/opencode-kit/cmd/opencode-kit@v0.2.0`.

## Quick start

```bash
# Preview the default profile without changing files
opencode-kit install default --dry-run

# Install the secure starter profile
opencode-kit install default

# Switch to the maintainer profile
opencode-kit install maintainer --dry-run
opencode-kit install maintainer

# Check the installation
opencode-kit status
opencode-kit doctor
```

After installing, restart OpenCode so it loads the updated configuration. If
you use OpenCode's shared background service, pass `--restart-service` to the
install command or run `opencode service restart`.

## What you get

- **Layered profiles** — built-in and user profiles extend other profiles and
  compose reusable components into a complete config tree.
- **Custom assets** — add profiles and components under
  `$XDG_CONFIG_HOME/opencode-kit/` or pass `--assets-dir`; user assets override
  built-ins by profile/component ID.
- **Local config overlays** — merge local JSON/JSONC fragments with repeatable
  `--overlay FILE` flags, recorded in state and reapplied by `refresh`.
- **Deterministic resolution** — JSON/JSONC config fragments deep-merge with
  predictable rules and files overlay by path.
- **Preview and validation** — `diff` previews profile/config changes and
  `validate` checks arbitrary config files or rendered trees.
- **Self-update** — `update` downloads the matching release, verifies
  `checksums.txt`, and atomically replaces the binary.
- **Managed installs** — resolved output lives in a managed directory; only
  known root entries are symlinked into `~/.config/opencode`.
- **Safe changes** — conflicts stop the install unless `--force` backs up the
  existing path first. Profile switches update only opencode-kit-owned links.
- **Health checks** — `status`, `doctor`, optional OpenCode JSON schema
  validation, and skill override drift checks.
- **Batteries included, optional** — the repository ships safe starter
  components, workflow commands, security review commands, and a maintainer
  profile with OpenCode Go DeepSeek routing.

## Profiles

| Profile | Includes | Purpose |
| --- | --- | --- |
| `default` | `safety`, `agents`, `skills-overrides` | Secure starter with safe permissions, neutral agents, and adapted skill overrides. No provider-specific models. |
| `maintainer` | extends `default` + `model-go-deepseek`, `mcp-playwright`, `security`, `workflow-commands` | Maintainer profile with OpenCode Go DeepSeek routing, Playwright MCP, security commands, and workflow commands. |

List them with:

```bash
opencode-kit profiles
```

Inspect the resolved output without writing files:

```bash
opencode-kit build default
opencode-kit build maintainer
```

Write the full resolved tree to an empty directory:

```bash
opencode-kit build default --out ./preview
```

### Custom profiles and components

User assets live under `$XDG_CONFIG_HOME/opencode-kit/` by default:

```text
opencode-kit/
├── profiles/<id>/profile.json
└── components/<id>/component.json
```

They are layered over the built-in assets. A user profile or component
directory replaces the built-in directory with the same ID. Use
`--assets-dir DIR` on `profiles`, `build`, `install`, `refresh`, `doctor`, or
`diff` to select a different user assets root.

## Components

Components are reusable building blocks under `components/<id>/`:

```text
components/<id>/
├── component.json      # name + description
├── config.json|jsonc   # optional opencode.json fragment
└── files/              # optional files overlaid into the output tree
```

Included components:

| Component | What it adds |
| --- | --- |
| `safety` | Safe permissions, `AGENTS.md`, watcher/snapshot/compaction settings, and safe defaults. |
| `agents` | Neutral agent definitions and reviewer instructions without provider-specific models. |
| `skills-overrides` | OpenCode-adapted skill overrides with provenance and drift metadata. |
| `model-go-deepseek` | OpenCode Go model routing for the maintainer profile. |
| `mcp-playwright` | Local Playwright MCP server configuration. |
| `security` | `/security-review` and `/threat-model` commands. |
| `workflow-commands` | `/commit`, `/pr`, and `/simplify` commands. |

## CLI

```text
opencode-kit install [profile] [--force] [--dry-run] [--restart-service] [--config-dir DIR] [--assets-dir DIR] [--overlay FILE]...
opencode-kit profiles [--json] [--assets-dir DIR]
opencode-kit build <profile> [--out DIR] [--assets-dir DIR] [--overlay FILE]...
opencode-kit status [--json] [--config-dir DIR]
opencode-kit refresh [--dry-run] [--restart-service] [--config-dir DIR] [--assets-dir DIR]
opencode-kit doctor [--schema | --schema-file PATH] [--json] [--config-dir DIR] [--assets-dir DIR] [--fix] [--dry-run]
opencode-kit diff [profile] [--assets-dir DIR] [--overlay FILE]... [--config-dir DIR] [--json] [--exit-code]
opencode-kit validate PATH [--schema | --schema-file PATH] [--json]
opencode-kit uninstall [--dry-run] [--purge] [--config-dir DIR]
opencode-kit drift [--record] [--quiet] [--upstream-dir DIR] [--assets-dir DIR]
opencode-kit completion <bash|zsh|fish|powershell>
opencode-kit update [--check] [--version TAG] [--dry-run] [--json]
```

### `install`

1. Resolves the selected profile (default: `default`).
2. Previews or performs a preflight conflict check.
3. Validates `opencode.json` and file paths.
4. Renders the complete tree into the managed profiles directory using an
   atomic swap.
5. Links supported root entries into the OpenCode config directory.
6. Validates links and writes installation state.
7. Optionally runs `opencode service restart`.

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

Entries not present in the resolved profile are not linked. If a previous
profile owned an entry that the new profile no longer provides, its owned
symlink is removed.

### Managed paths

| Path | Default |
| --- | --- |
| Config target | `$XDG_CONFIG_HOME/opencode` or `~/.config/opencode` |
| User assets | `$XDG_CONFIG_HOME/opencode-kit/{profiles,components}` or `~/.config/opencode-kit/{profiles,components}` |
| Resolved profiles | `$XDG_DATA_HOME/opencode-kit/profiles/<profile>` or `~/.local/share/opencode-kit/profiles/<profile>` |
| State | `$XDG_STATE_HOME/opencode-kit/state.json` or `~/.local/state/opencode-kit/state.json` |

### Overlays and previewing

`--overlay FILE` accepts a JSON or JSONC object and can be repeated. Overlays
apply after profile resolution in argument order using the same merge rules as
config fragments (`null` deletes keys). Installed overlays and any custom
`--assets-dir` are recorded in state so `refresh` and `doctor` reproduce the
same output.

```bash
opencode-kit build maintainer --overlay ./local.jsonc
opencode-kit diff maintainer --overlay ./local.jsonc
opencode-kit install maintainer --overlay ./local.jsonc
opencode-kit diff --exit-code
opencode-kit validate ./preview
```

### Backups and force

Without `--force`, an existing file, directory, or foreign symlink at a managed
destination blocks installation. With `--force`, the existing entry is moved to
a timestamped sibling path such as `AGENTS.md.bak.20261230T153000Z` before the
new symlink is created.

`--dry-run` validates the plan and prints planned actions without creating or
modifying any files.

## Health checks

`opencode-kit status` reports the active profile, managed tree, link statuses,
and any issues. `opencode-kit doctor` validates state, the selected profile,
managed output contents, symlinks, and config JSON. Add schema validation with:

```bash
opencode-kit doctor --schema
opencode-kit doctor --schema-file ./local-schema.json
opencode-kit doctor --json
```

`opencode-kit validate PATH` validates any JSON/JSONC config file or rendered
configuration directory, optionally against a schema. `opencode-kit diff`
previews config and file differences before switching profiles or modifying
overlays; add `--exit-code` for scripting.

`opencode-kit doctor --fix` safely re-renders stale managed content and repairs
missing owned symlinks without overwriting non-owned paths. Use
`doctor --fix --dry-run` to preview repairs.

`opencode-kit refresh` re-renders and relinks the active profile after upgrading
the CLI.

`opencode-kit uninstall --purge` removes owned symlinks, state, and managed
profile data under `$XDG_DATA_HOME/opencode-kit`; user assets in
`$XDG_CONFIG_HOME/opencode-kit` are left untouched. The default `uninstall` keeps
managed profile data.

Shell completions are generated with `opencode-kit completion bash|zsh|fish|powershell`.

`opencode-kit update` installs the latest release binary after verifying its
SHA-256 checksum and preserves executable permissions. Use
`opencode-kit update --check` to check availability, `--version vX.Y.Z` to pin a
release, or `--dry-run` to preview without writing. Homebrew/Scoop installs
should normally be updated through their package manager.

## Skill overrides and drift

Adapted skill overrides live in:

```text
components/skills-overrides/files/skills/
```

Their provenance and upstream baseline hashes are recorded in
`components/skills-overrides/manifest.json` and documented in
`components/skills-overrides/README.md`. Executable bits on override files are
inferred from the `#!` shebang so embedded assets preserve script permissions.

Maintainers can check for upstream drift from the repository checkout:

```bash
opencode-kit drift
opencode-kit drift --record
```

`drift` compares installed upstream copies in `~/.agents/skills` against the
recorded snapshot and exits non-zero when files were added, removed, or changed.
Use `--assets-dir` when running outside the repository root.

## Documentation

- [Architecture](docs/architecture.md)
- [Profiles](docs/profiles.md)
- [Components](docs/components.md)
- [CLI reference](docs/cli.md)
- [Security](docs/security.md)
- [Contributing](docs/contributing.md)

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
