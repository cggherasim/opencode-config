# CLI reference

All commands accept `--help` and print command-specific options. Commands that
do not take positional arguments reject unexpected values. `--version` prints
the release tag version for release builds, the Go module version for
`go install ...@vX.Y.Z`, or `dev` for local builds.

Commands that resolve profiles or validate installations accept:

- `--assets-dir DIR` — use a custom user assets root instead of
  `$XDG_CONFIG_HOME/opencode-kit` (or the recorded root for `refresh`/`doctor`).
- `--overlay FILE` — merge a JSON/JSONC config fragment (repeatable).

## `install [profile]`

Resolve and install a profile. The default profile is `default`.

Options:

- `--force` — back up and replace conflicting paths.
- `--dry-run` — print planned actions without writing files.
- `--restart-service` — run `opencode service restart` after success.
- `--config-dir DIR` — override the OpenCode config directory.
- `--assets-dir DIR` — use a custom user assets root and record it in state.
- `--overlay FILE` — merge a JSON/JSONC config overlay (repeatable) and record
  the absolute paths in state.

Behavior:

- Existing non-owned paths block installation unless `--force` is used.
- Owned links from the previously installed profile are replaced safely when
  switching profiles.
- Links for entries not present in the new profile are removed if owned.
- Overlays are applied after profile resolution in argument order using merge-patch semantics.
- The managed tree is rendered into a staging directory and swapped into place.
- After success, links and config are validated and state is written.
- Re-running `install` without `--assets-dir`/`--overlay` uses the default user
  assets root and clears recorded overlays.

## `profiles`

List available profiles from built-ins plus user assets. Supports `--json` and
`--assets-dir DIR`.

## `build <profile>`

Without `--out`, prints the resolved `opencode.json` to stdout. With `--out DIR`,
writes the full resolved tree to an empty or non-existent directory.

Options: `--out DIR`, `--assets-dir DIR`, repeatable `--overlay FILE`.

## `status`

Show the active profile, managed output directory, timestamps, link status, and
issues. `--json` emits machine-readable JSON. Exits non-zero if not installed or
if issues exist.

## `refresh`

Re-render and relink the active profile using the currently installed binary.
Recorded assets roots and overlays are reapplied. Useful after upgrading
`opencode-kit` or editing an overlay file.

Options: `--dry-run`, `--restart-service`, `--config-dir DIR`, `--assets-dir DIR`
(overrides the recorded assets root).

## `doctor`

Validate state, recorded assets/overlays/profile, managed tree contents, owned
symlinks, and config JSON. The managed tree must match what the current binary
renders for the installed profile and overlays.

Options:

- `--schema` — fetch and validate against `https://opencode.ai/config.json`.
- `--schema-file PATH` — validate against a local JSON schema file.
- `--json` — print checks as JSON.
- `--config-dir DIR` — override the OpenCode config directory.
- `--assets-dir DIR` — override the recorded assets root for this check.
- `--fix` — safely repair repairable issues (stale managed content, missing or
  incorrect owned symlinks) without overwriting non-owned paths.
- `--dry-run` — used with `--fix`, shows planned repairs without changing files.

With `--fix --json`, the output contains `repaired`, `dryRun`, `messages`, and
the final `doctor` result. `--fix` preserves recorded assets and overlays.

Exits non-zero when any check fails, a repair conflict is encountered, or the
final doctor checks remain unhealthy.

## `diff [profile]`

Compare the active managed tree with a target profile resolution.

- With no profile, compares the active profile (including its recorded assets
  root and overlays) against the managed tree.
- With a profile, compares the managed tree against that profile. Overlays
  apply only when passed with `--overlay`; `--assets-dir` overrides the assets
  root.
- Reports `opencode.json` unified diff and added/removed/changed/mode-changed
  files.

Options:

- `--assets-dir DIR`
- `--overlay FILE` (repeatable)
- `--config-dir DIR`
- `--json` — structured `DiffResult` with `hasDifferences`, `configChanged`,
  `configDiff`, and `files`.
- `--exit-code` — exit `1` when differences exist.

## `validate PATH`

Validate a JSON/JSONC config file or a rendered configuration directory.

- Files must parse as a JSON/JSONC object.
- Directories must contain `opencode.json`, use only allow-listed top-level
  entries, and contain no symlinks.

Options:

- `--schema` — validate against `https://opencode.ai/config.json`.
- `--schema-file PATH` — validate against a local JSON schema file.
- `--json` — print structured result.

Exits non-zero when validation fails.

## `uninstall`

Remove symlinks recorded as owned by `opencode-kit` and remove the state file.
Foreign files, regular directories, and non-owned symlinks are left alone.
Managed profile data under the data directory is kept unless `--purge` is used.

Options:

- `--dry-run` — show planned removals without changing files.
- `--purge` — also remove managed data under `$XDG_DATA_HOME/opencode-kit`,
  including all managed profile output. User assets under
  `$XDG_CONFIG_HOME/opencode-kit` are never touched.
- `--config-dir DIR` — override the OpenCode config directory.

## `update`

Update the standalone binary from GitHub Releases.

Options:

- `--check` — resolve the target version and report whether an update is
  available without downloading an archive or changing the binary.
- `--version TAG` — install a specific `vMAJOR.MINOR.PATCH` release instead of
  the latest release.
- `--dry-run` — fetch the release checksum metadata and print the archive URL,
  SHA-256, and destination without downloading the archive or changing files.
- `--json` — print structured update results (`currentVersion`, `targetVersion`,
  `updateAvailable`, `updated`, `dryRun`, `archive`, `url`, `checksum`,
  `executable`, `messages`).

Behavior:

- Downloads the matching `tar.gz` (Linux/macOS) or `zip` (Windows) asset for the
  current OS/architecture.
- Verifies the archive against `checksums.txt` before extracting the binary.
- Replaces the current executable atomically while preserving its permissions.
- Does not modify OpenCode configuration or managed profile data.
- Exits non-zero on network, checksum, archive, or filesystem errors.
- Package-manager installs should normally be updated through Homebrew or Scoop.

## `completion SHELL`

Print a shell completion script for `bash`, `zsh`, `fish`, or `powershell`.

```bash
opencode-kit completion bash > ~/.local/share/bash-completion/completions/opencode-kit
opencode-kit completion zsh > ~/.zsh/completions/_opencode-kit
opencode-kit completion fish > ~/.config/fish/completions/opencode-kit.fish
```

## `drift`

Maintainer command for skill overrides. Compares installed upstream copies
(default `~/.agents/skills`) with the snapshot hashes in
`components/skills-overrides/manifest.json`.

Options:

- `--record` — update the manifest hashes from current upstream copies.
- `--upstream-dir DIR` — override upstream skill directory.
- `--assets-dir DIR` — repository checkout containing `components/` (default: current directory).
- `--quiet` — suppress the no-drift success message.

Exits non-zero when drift is found.

## Exit codes

- `0` — success
- `1` — validation error, conflict, not installed, unhealthy doctor/status
  check, drift detected, `diff --exit-code` with differences, or `validate`
  failure
