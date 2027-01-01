# Troubleshooting

Start with:

```bash
opencode-kit status
opencode-kit doctor
```

For script-friendly status, use `opencode-kit status --short`. Add `--schema` to
`doctor` to validate the rendered config against the current OpenCode schema,
or `--schema-file` to use a local schema snapshot offline.

## Installation is blocked by existing paths

`opencode-kit` refuses to overwrite files, directories, or foreign symlinks at
managed destinations. Inspect the listed paths first. If they are safe to
replace, rerun with `--force`; the existing entries are moved to timestamped
`*.bak.*` siblings before new links are created.

## A managed link is missing or points somewhere else

Run:

```bash
opencode-kit doctor --fix --dry-run
opencode-kit doctor --fix
```

Repair re-renders stale managed content and restores missing owned links without
overwriting non-owned paths. If a path is no longer owned by `opencode-kit`,
repair refuses to replace it; restore or move the path manually.

## The OpenCode background service was not restarted

`install`, `refresh`, and `doctor --fix` restart a running OpenCode background
service automatically. If `opencode` is not on `PATH`, the service is stopped,
or the automatic restart fails, the CLI prints a warning/reminder and keeps the
install result. Restart OpenCode manually with:

```bash
opencode service restart
```

Use `--restart-service` to require a restart, or `--no-restart-service` to
disable automatic restarts.

## User modules or presets are missing

Custom content lives under `$XDG_CONFIG_HOME/opencode-kit/`
(`~/.config/opencode-kit/` by default) or the directory passed with `--user-dir`.
Check:

```bash
opencode-kit modules
opencode-kit presets
```

`doctor` validates the whole user registry even when no installation is active
and reports invalid manifests, broken preset references, collisions, and
overrides.

## Schema validation cannot reach the network

Use a local schema with:

```bash
opencode-kit validate ./opencode.json --schema-file ./opencode-schema.json
opencode-kit doctor --schema-file ./opencode-schema.json
```

## Windows reports a symlink permission error

Managed OpenCode entries are symlinks. On Windows, enable Developer Mode or use
an account with permission to create symlinks, then rerun the command. The
installer reports a hint when symlink creation fails.

## Shell completion is not loading

OpenCode-kit generates completions for Bash, Zsh, Fish, and PowerShell:

```bash
opencode-kit completion --install
```

Bash-completion loads command completions lazily. Open a new shell, or test the
registration explicitly:

```bash
bash -ic '_completion_loader opencode-kit; complete -p opencode-kit'
```

## Self-update versus package managers

`opencode-kit update` replaces the standalone binary after verifying its
checksum. Homebrew, Scoop, and system packages should normally be updated
through their package manager instead.

## State or configuration appears corrupted

`doctor` reports malformed state, invalid config JSON, and stale managed content.
To start over while preserving custom user content, run:

```bash
opencode-kit uninstall --purge
opencode-kit install starter
```

`uninstall --purge` removes owned links, state, and managed output; user modules
and presets under `$XDG_CONFIG_HOME/opencode-kit/` are left untouched.
