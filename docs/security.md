# Security

`opencode-kit` manages files in your OpenCode configuration directory. Treat
built-in and user-provided modules and presets (`--user-dir`) as trusted local
configuration.

## Trust boundaries

- `opencode.json` can define permissions, MCP servers, and plugins.
- `AGENTS.md` and agent files control agent instructions.
- `commands/` entries can include shell blocks that OpenCode runs when a
  command is expanded.
- `plugins/` entries can execute code.
- `skills/` entries contain instructions and helper scripts.
- remote MCP modules such as `context7-mcp` connect to external services.

Review community modules, third-party skill packs, and remote MCP servers before
enabling them.
Do not install modules or presets from untrusted sources.

## Managed writes

The CLI:

- links only allow-listed root entries;
- rejects path traversal and symlinks inside module file trees;
- blocks overwriting non-owned paths unless `--force` is used;
- backs up replaced paths to timestamped sibling paths;
- records owned symlinks in state and removes only owned links on uninstall;
- validates links and config parsing before/after install;
- runs `opencode service restart` without a shell when requested.

## Release integrity

Release archives and packages are published with `checksums.txt`, and GitHub
artifact attestations are generated for release assets. `install.sh` and
`opencode-kit update` verify the archive SHA-256 checksum before extracting or
installing the binary. Checksums detect corruption and same-channel tampering,
but are not independent proof of authenticity. Verify build provenance with
`gh attestation verify <archive> --repo cggherasim/opencode-kit`, or install
through a trusted package manager. Pin a specific `--version` tag when
reproducible installs matter.

## Permission guardrails

The built-in `safety` module reduces accidental destructive actions with
ordered permission rules, but it is not a security sandbox. Shell commands
execute with the user's filesystem, process, and network authority, and command
patterns are best-effort guardrails. Do not rely on permission rules alone when
handling untrusted repositories or sensitive credentials.

## Secrets

Never commit API keys, tokens, cookies, private keys, environment files, or
OpenCode authentication state. Use environment references such as
`{env:MCP_API_KEY}` in configuration instead of literal secrets.

`opencode-kit` does not manage provider credentials or `auth.json`.

## Reporting

See [SECURITY.md](../SECURITY.md) for reporting vulnerabilities. Do not include
live credentials or private data in public issues.
