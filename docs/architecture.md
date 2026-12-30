# Architecture

`opencode-kit` turns a profile into a complete OpenCode configuration tree and
keeps the symlinks into `~/.config/opencode` healthy.

## Resolution pipeline

```text
profile
  -> recursively resolve extends (parent first)
  -> load referenced components in listed order
  -> merge config fragments
  -> overlay files by path
  -> write opencode.json + files into a managed tree
  -> link allow-listed root entries into the OpenCode config directory
  -> write state and validate
```

## Config merge semantics

Config fragments are JSON or JSONC objects (`config.json` or `config.jsonc`):

- objects merge recursively;
- arrays replace the previous array;
- `null` deletes a key;
- primitives replace the previous value.

The rendered `opencode.json` is plain JSON with stable two-space formatting.

## File overlays

Each component or profile may contain a `files/` directory. Files are copied
into the resolved tree relative to `files/`. Later components/profiles override
earlier files at the same path. Symlinks inside `files/` are rejected.

Only these top-level entries are allowed in the resolved tree:

`opencode.json`, `AGENTS.md`, `agents`, `skills`, `commands`, `themes`,
`plugins`, `cli.json`.

File/directory path conflicts and path traversal are rejected during
resolution.

## Managed installs

Resolved profiles are stored under:

```text
$XDG_DATA_HOME/opencode-kit/profiles/<profile>
```

State is stored under:

```text
$XDG_STATE_HOME/opencode-kit/state.json
```

State records the active profile, output directory, package version, timestamps,
and every symlink owned by `opencode-kit`.

Supported root entries present in the resolved tree are symlinked into the
OpenCode config directory (`$XDG_CONFIG_HOME/opencode` by default). Unsupported
entries are never linked.

## Safe replacement

- Existing non-owned paths block installation unless `--force` is used.
- `--force` moves the existing path to a timestamped `*.bak.*` sibling before
  creating the symlink.
- Switching profiles replaces symlinks recorded as owned by `opencode-kit`
  without requiring `--force`.
- Owned symlinks for entries the new profile no longer provides are removed.
- Resolution and preflight checks complete before mutating links.

## Atomic managed output

The resolved tree is rendered into a staging directory next to the target
profile directory, then swapped into place. Old managed output is removed after
the swap succeeds.

## Validation

After installation, links must point to the managed tree and the rendered
`opencode.json` must parse. `status` and `doctor` re-check state, links, targets,
and config parsing; optional schema validation uses the OpenCode JSON schema.
