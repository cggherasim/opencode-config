# Compatibility and stability

`opencode-kit` 1.x treats the CLI, generated files, and machine-readable output
as stable interfaces. This page documents the supported environments and the
compatibility promises for 1.x releases.

## Supported platforms

| Platform | Architectures | Distribution |
| --- | --- | --- |
| Linux | amd64, arm64 | `.tar.gz`, `.deb`, `.rpm`, `.apk`, `install.sh`, Go install |
| macOS | amd64, arm64 | `.tar.gz`, Homebrew cask, `install.sh`, Go install |
| Windows | amd64, arm64 | `.zip`, Scoop, Go install |

The bootstrap installer (`install.sh`) supports Linux and macOS. Windows
installations use symlinks for managed OpenCode config entries; enable Windows
Developer Mode or use an account with permission to create symlinks.

Shell completions are generated for Bash, Zsh, Fish, and PowerShell.

## OpenCode compatibility

The built-in modules and presets target the OpenCode V2 configuration schema.
Every built-in preset is validated against checked-in OpenCode and
`models.dev` schema snapshots in `testdata/schemas/` during the test suite.
Refresh those snapshots when updating the supported OpenCode baseline.

- OpenCode V1 configuration and opencode-kit state version 1 are not supported.
- OpenCode itself may add or change schema fields; schema mismatches are treated
  as compatibility issues. Use `opencode-kit doctor --schema` or
  `opencode-kit validate --schema` to check a configuration against the current
  OpenCode schema.
- `opencode-kit` state version 2 is required. State written by releases from
  v0.4.0 onward is accepted.

## 1.x stability guarantees

Within the 1.x series:

- Existing CLI commands, flags, and documented exit-code behavior remain
  compatible. New optional flags and commands may be added in minor releases.
- JSON output keeps existing documented field names and meanings. New fields
  may be added in minor releases; fields are not removed or renamed without a
  major release.
- Module manifests (`module.json`), preset manifests (`presets/<id>.json`), and
  config merge semantics remain compatible. Objects merge recursively, arrays
  replace earlier values, and `null` deletes a key.
- State version 2, managed paths, the managed-entry allowlist, and symlink
  ownership rules remain compatible.
- Bundled module, preset, command, agent, and skill content may be updated in
  minor releases. Material content changes are called out in release notes.

Breaking changes to any contract above require a new major version.

## Upgrading from 0.x

- Releases from 0.4.0 onward use the module/preset layout and state version 2;
  those installations can upgrade directly to 1.x.
- State version 1 is intentionally unsupported. Recreate the installation with
  `opencode-kit install` if an old state file is present.
- After upgrading the binary, run `opencode-kit doctor`; use
  `opencode-kit refresh` if user content or built-in modules changed, and use
  `opencode-kit install <preset>` when you want to adopt newly added presets or
  modules.

## Support policy

The latest stable release is the supported release. Report bugs with the
`opencode-kit --version` output, operating system, OpenCode version, relevant
command output, and reproduction steps. Report security issues privately as
described in [SECURITY.md](../SECURITY.md).
