# CLI reference

All commands accept `--help` and print command-specific options. Commands that
do not take positional arguments reject unexpected values. `--version` prints
the release tag version for release builds, the Go module version for
`go install ...@vX.Y.Z`, or `dev` for local builds.

## `install [profile]`

Resolve and install a profile. The default profile is `default`.

Options:

- `--force` — back up and replace conflicting paths.
- `--dry-run` — print planned actions without writing files.
- `--restart-service` — run `opencode service restart` after success.
- `--config-dir DIR` — override the OpenCode config directory.

Behavior:

- Existing non-owned paths block installation unless `--force` is used.
- Owned links from the previously installed profile are replaced safely when
  switching profiles.
- Links for entries not present in the new profile are removed if owned.
- The managed tree is rendered into a staging directory and swapped into place.
- After success, links and config are validated and state is written.

## `profiles`

List available profiles, optionally with `--json`.

## `build <profile>`

Without `--out`, prints the resolved `opencode.json` to stdout. With `--out DIR`,
writes the full resolved tree to an empty or non-existent directory.

## `status`

Show the active profile, managed output directory, timestamps, link status, and
issues. `--json` emits machine-readable JSON. Exits non-zero if not installed or
if issues exist.

## `refresh`

Re-render and relink the active profile using the currently installed binary.
Useful after upgrading `opencode-kit`.

Options: `--dry-run`, `--restart-service`, `--config-dir DIR`.

## `doctor`

Validate state, the recorded profile, managed tree contents, owned symlinks,
and config JSON. The managed tree must match what the current binary renders
for the installed profile.

Options:

- `--schema` — fetch and validate against `https://opencode.ai/config.json`.
- `--schema-file PATH` — validate against a local JSON schema file.
- `--json` — print checks as JSON.
- `--config-dir DIR` — override the OpenCode config directory.

Exits non-zero when any check fails.

## `uninstall`

Remove symlinks recorded as owned by `opencode-kit` and remove the state file.
Foreign files, regular directories, and non-owned symlinks are left alone.
Managed profile data under the data directory is kept.

Options: `--dry-run`, `--config-dir DIR`.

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
- non-zero — validation error, conflict, not installed, unhealthy doctor/status
  check, or drift detected
