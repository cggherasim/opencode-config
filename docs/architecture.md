# Architecture

`opencode-kit` is a Go CLI that resolves an ordered set of modules or presets
into a complete OpenCode configuration tree and keeps the symlinks into
`~/.config/opencode` healthy.

## Resolution pipeline

```text
preset/module names
  -> expand presets to ordered module IDs
  -> deduplicate preserving first occurrence
  -> load module config fragments and files in order
  -> merge config and overlay files by path
  -> write tree into a managed directory
  -> link allow-listed root entries into the OpenCode config directory
  -> write state and validate
```

Built-in modules and presets are embedded into the binary with `go:embed`.
Tests and maintainer tooling can pass an `os.DirFS` repository root instead.
User content from `$XDG_CONFIG_HOME/opencode-kit/` (or `--user-dir`) layers over
the embedded filesystem. Module directories shadow lower layers as whole units,
and `modules`/`presets` list the union across layers. Presets are flat JSON
module lists; they have no inheritance, config, or files.

## Config merge semantics

Module config fragments are JSON or JSONC objects (`config.json` or
`config.jsonc`):

- objects merge recursively;
- arrays replace the previous array;
- `null` deletes a key;
- primitives replace the previous value.

JSONC parsing uses `tailscale/hujson`; numbers are retained as `json.Number`.
The rendered `opencode.json` is plain JSON with stable two-space formatting and
sorted object keys.

## File overlays

Each module may contain a `files/` directory. Files are copied into the resolved
tree relative to `files/`. Later modules override earlier files at the same path.
Symlinks inside `files/` are rejected. Executable mode is preserved by
convention: files starting with `#!` are installed `0755`, all other files are
`0644`.

Only these top-level entries are allowed in the resolved tree:

`opencode.json`, `AGENTS.md`, `agents`, `skills`, `commands`, `themes`,
`plugins`, `cli.json`.

File/directory path conflicts and path traversal are rejected during resolution.

## Managed installs

Resolved module sets are stored under:

```text
$XDG_DATA_HOME/opencode-kit/managed
```

State is stored under:

```text
$XDG_STATE_HOME/opencode-kit/state.json
```

State version 2 records the ordered module list, managed output directory,
package version, timestamps, optional custom `userDir`, and every symlink owned
by `opencode-kit`. `install` can recover legacy version 1 profile state by
adopting/removing links recorded in its `links` map and writing state version 2;
other commands report a reinstall instruction.

Supported root entries present in the resolved tree are symlinked into the
OpenCode config directory (`$XDG_CONFIG_HOME/opencode` by default). Unsupported
entries are never linked.

## Safe replacement

- Existing non-owned paths block installation unless `--force` is used.
- `--force` moves the existing path to a timestamped `*.bak.*` sibling before
  creating the symlink.
- Switching module selections replaces symlinks recorded as owned by
  `opencode-kit` without requiring `--force`.
- Owned symlinks for entries the new selection no longer provides are removed.
- Resolution and preflight checks complete before mutating links.

## Atomic managed output

The resolved tree is rendered into a staging directory next to the managed
target directory, then swapped into place. Old managed output is removed after
the swap succeeds.

## Validation and repair

After installation, links must point to the managed tree and the rendered
`opencode.json` must parse. `status` and `doctor` re-check state, links, targets,
module resolution, and config parsing. `doctor --fix` reuses the install planner
to re-render stale content and repair owned/missing links without overwriting
non-owned paths. `diff` compares the managed tree with a target module/preset
selection and `validate` checks arbitrary config files or rendered trees.
Optional schema validation uses the OpenCode JSON schema and resolves external
`$ref` schemas such as `models.dev`.
