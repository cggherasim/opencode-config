# Architecture

`opencode-kit` is a Go CLI that turns a profile into a complete OpenCode
configuration tree and keeps the symlinks into `~/.config/opencode` healthy.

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

Built-in components and profiles are embedded into the binary with `go:embed`.
Tests and maintainer tooling can pass an `os.DirFS` repository root instead.
User assets from `$XDG_CONFIG_HOME/opencode-kit/` (or `--assets-dir`) layer over
the embedded filesystem. Profile and component directories shadow lower layers
as whole units, and `profiles` lists the union of profile directories.

After profile resolution, repeatable `--overlay FILE` JSON/JSONC fragments are
merged onto `opencode.json`. Overlays only change config; file overrides belong
in profiles/components.

## Config merge semantics

Config fragments are JSON or JSONC objects (`config.json` or `config.jsonc`):

- objects merge recursively;
- arrays replace the previous array;
- `null` deletes a key;
- primitives replace the previous value.

JSONC parsing uses `tailscale/hujson`; numbers are retained as `json.Number`.
The rendered `opencode.json` is plain JSON with stable two-space formatting and
sorted object keys.

## File overlays

Each component or profile may contain a `files/` directory. Files are copied
into the resolved tree relative to `files/`. Later components/profiles override
earlier files at the same path. Symlinks inside `files/` are rejected.
Executable mode is preserved by convention: files starting with `#!` are
installed `0755`, all other files are `0644`.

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
and every symlink owned by `opencode-kit`. Optional `assetsDir` and `overlays`
fields record a custom user assets root and absolute overlay file paths. The
format remains compatible with version 1 state written by earlier releases;
existing states without those fields resolve built-ins plus default user assets
and no overlays.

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
and config parsing. `doctor` also verifies that the recorded profile exists in the embedded/user
assets, that recorded overlays apply, and that the managed tree contents and
modes match the current resolved output. `doctor --fix` reuses the install
planner to re-render stale content and repair owned/missing links without
overwriting non-owned paths. `diff` compares the managed tree with a target
profile resolution and `validate` checks arbitrary config files or rendered
trees. Optional schema validation uses the OpenCode JSON schema and resolves
external `$ref` schemas such as `models.dev`.
