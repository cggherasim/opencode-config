# CLI reference

All commands accept `--help` and print command-specific options. Commands that
do not take positional arguments reject unexpected values. `--version` prints
the release tag version for release builds, the Go module version for
`go install ...@vX.Y.Z`, or `dev` for local builds.

Commands that resolve modules/presets accept `--user-dir DIR` to use a custom
root containing `modules/` and `presets/` instead of
`$XDG_CONFIG_HOME/opencode-kit`.

## `install [preset|module...]`

Resolve and install one or more presets or modules. With no names, an
interactive selector prompts for one or more presets, then optional extra
modules.

Options:

- `--force` — back up and replace conflicting paths.
- `--dry-run` — print resolved modules, managed-tree config/file previews, link
  actions, and restart plan without writing files.
- `--restart-service` — force `opencode service restart` after success.
- `--no-restart-service` — do not restart the OpenCode background service.
- `--config-dir DIR` — override the OpenCode config directory.
- `--user-dir DIR` — use a custom user modules/presets root.

Behavior:

- Presets expand to ordered module lists; extra modules append; duplicates are
  removed preserving first occurrence.
- Unknown or ambiguous names (matching both a module and a preset) fail.
- Existing non-owned paths block installation unless `--force` is used.
- Owned links from a previous installation are replaced safely.
- Links for entries not present in the new selection are removed if owned.
- The managed tree is rendered into a staging directory and swapped into place.
- State version 2 records the resolved module list and optional custom user
  directory.
- State version 2 is required; older state versions fail with an unsupported
  version error.
- By default the OpenCode background service is restarted only when `opencode`
  is on `PATH` and `opencode service status` reports it running. Otherwise a
  manual restart reminder is printed. An automatic restart failure prints a
  warning instead of failing the install; explicit `--restart-service` still
  reports restart failure as an error.

## `init <module|preset> <id>`

Create a validated scaffold under the user content root
(`$XDG_CONFIG_HOME/opencode-kit` or `--user-dir`).

```bash
opencode-kit init module my-module --description "My module"
opencode-kit init preset my-preset --modules safety,agents,skill-overrides,my-module
```

Options:

- `--description TEXT` — set description (default: generated)
- `--modules LIST` — comma-separated module IDs, required for presets
- `--user-dir DIR` — use a custom user modules/presets root

Refuses to overwrite an existing module or preset and rejects invalid IDs,
duplicate module entries, and references to unknown modules.

## `modules`

List available built-in and user modules. Options: `--json`, `--user-dir DIR`.

## `presets`

List available built-in and user presets, including their module lists. Options:
`--json`, `--user-dir DIR`.

## `build [preset|module...]`

Without `--out`, prints the resolved `opencode.json` to stdout. With `--out DIR`,
writes the full resolved tree to an empty or non-existent directory.

Options: `--out DIR`, `--user-dir DIR`.

## `status`

Show the active module list, managed output directory, timestamps, link status,
and issues. Also reports recorded custom `userDir`, built-in modules/presets
overridden by user content, and preset names whose expansion matches the
installed module list.

Options:

- `--json` — emit machine-readable JSON including `userDir`, `overrides`, and
  `presets`.
- `--short` — print `installed: <modules>` or `not installed` on one line.

Exits non-zero if not installed or if issues exist.

## `refresh`

Re-render and relink the recorded module list using the currently installed
binary. Options: `--dry-run`, `--restart-service`, `--no-restart-service`,
`--config-dir DIR`, `--user-dir DIR` (overrides the recorded custom user
directory). The background service is restarted by default when running.

## `doctor`

Validate state, recorded modules, managed tree contents, owned symlinks, and
config JSON. The managed tree must match what the current binary renders for the
recorded module list. Also validates all available user modules and presets,
reports broken preset module references/preset-module name collisions, and
reports which built-in modules/presets are overridden by user content. Content
validation runs even when no installation is active.

Options:

- `--schema` — fetch and validate against `https://opencode.ai/config.json`.
- `--schema-file PATH` — validate against a local JSON schema file.
- `--json` — print checks as JSON.
- `--config-dir DIR` — override the OpenCode config directory.
- `--user-dir DIR` — override the recorded user content directory.
- `--fix` — safely re-render stale managed content and repair owned/missing
  links without overwriting non-owned paths.
- `--dry-run` — used with `--fix`, shows planned repairs without changing files.
- `--restart-service` — force a service restart after a repair.
- `--no-restart-service` — do not restart the service after a repair.

`doctor --fix` auto-restarts a running OpenCode background service after
repairing, warning instead of failing if the automatic restart fails. With
`--fix --json`, output contains `repaired`, `dryRun`, `messages`, and the final
`doctor` result. Exits non-zero when checks fail, a repair conflicts, or the
final checks remain unhealthy.

## `diff [preset|module...]`

Compare the active managed tree with a target module/preset selection.

- With no names, compares the recorded module list and user directory against
  the managed tree.
- With names, compares the managed tree against the target selection. Presets
  and modules expand as they do for `install`.
- Reports `opencode.json` unified diff and added/removed/changed/mode-changed
  files.

Options:

- `--user-dir DIR`
- `--config-dir DIR`
- `--json` — structured result with `modules`, `currentModules`,
  `hasDifferences`, `configChanged`, `configDiff`, and `files`.
- `--exit-code` — exit `1` when differences exist.

## `validate PATH`

Validate a JSON/JSONC config file or rendered configuration directory.

- Files must parse as a JSON/JSONC object.
- Directories must contain `opencode.json`, use only allow-listed top-level
  entries, and contain no symlinks.

Options: `--schema`, `--schema-file PATH`, `--json`.

## `uninstall`

Remove symlinks recorded as owned by `opencode-kit` and remove the state file.
Foreign files, regular directories, and non-owned symlinks are left alone.

Options:

- `--dry-run` — show planned removals without changing files.
- `--purge` — also remove managed module data under
  `$XDG_DATA_HOME/opencode-kit`. User modules/presets under
  `$XDG_CONFIG_HOME/opencode-kit` are never touched.
- `--config-dir DIR`.

## `completion SHELL`

Print a shell completion script for `bash`, `zsh`, `fish`, or `powershell`.

### Install completion

```bash
opencode-kit completion --install
opencode-kit completion --install --shell fish
opencode-kit completion --install --shell bash --dry-run
```

Options:

- `--install` — write the completion file to the shell's standard user location.
- `--shell SHELL` — select the shell when it cannot be detected from `$SHELL`.
- `--dry-run` — print the destination and configuration instructions without
  writing files.

Install locations:

- Bash: `$XDG_DATA_HOME/bash-completion/completions/opencode-kit`
- Zsh: `~/.zsh/completions/_opencode-kit` (prints `fpath` instructions)
- Fish: `$XDG_CONFIG_HOME/fish/completions/opencode-kit.fish`
- PowerShell: `$XDG_DATA_HOME/opencode-kit/completions/opencode-kit.ps1` (prints a `$PROFILE` dot-source instruction)

Existing files with identical content report up to date; existing files are
replaced atomically when the generated script differs.

## `update`

Update the standalone binary from GitHub Releases.

Options:

- `--check` — resolve target version and report availability without downloading
  an archive or modifying the binary.
- `--version TAG` — install a specific `vMAJOR.MINOR.PATCH` release.
- `--dry-run` — print archive URL, SHA-256, and destination without changing
  files.
- `--restart-service` — restart the OpenCode background service after updating.
  Disabled by default.
- `--json` — print structured update results.

Downloads the matching `tar.gz` (Linux/macOS) or `zip` (Windows) archive,
verifies `checksums.txt`, and atomically replaces the executable while
preserving permissions. Package-manager installs should normally be updated
through Homebrew or Scoop.

## `drift`

Maintainer command for skill overrides. Compares installed upstream copies
(default `~/.agents/skills`) with snapshot hashes in
`modules/skill-overrides/manifest.json`.

Options:

- `--record` — update manifest hashes from current upstream copies.
- `--upstream-dir DIR` — override upstream skill directory.
- `--modules-dir DIR` — repository checkout containing `modules/` (default:
  current directory).
- `--quiet` — suppress the no-drift success message.

Exits non-zero when drift is found.

## Exit codes

- `0` — success
- `1` — validation error, conflict, not installed, unhealthy doctor/status
  check, drift detected, `diff --exit-code` with differences, or `validate`
  failure

## JSON output

JSON responses are intended as stable machine-readable interfaces. Fields marked
optional may be omitted when empty; new fields may be added in minor releases.

- `modules --json`: array of `{name, description?}`.
- `presets --json`: array of `{name, description?, modules, order?}`.
- `status --json`: `installed`, `modules?`, `outputDir?`, `packageVersion?`,
  `updatedAt?`, `userDir?`, `overrides?`, `presets?`, `entries`
  (`[{entry, source, target, status}]`), and `issues`.
- `doctor --json`: `ok` and `checks` (`[{name, ok, detail?}]`).
- `doctor --fix --json`: `repaired`, `dryRun`, `messages?`, and `doctor`.
- `diff --json`: `modules`, `currentModules?`, `hasDifferences`,
  `configChanged`, `configDiff?`, and `files`
  (`[{path, change, modeFrom?, modeTo?}]`).
- `validate --json`: `path`, `kind`, `ok`, `configPath?`, and `errors?`.
- `update --json`: `currentVersion`, `targetVersion`, `updateAvailable`,
  `updated`, `dryRun`, `archive?`, `url?`, `checksum?`, `executable?`, and
  `messages?`.

See [Compatibility](compatibility.md) for the 1.x stability policy.
