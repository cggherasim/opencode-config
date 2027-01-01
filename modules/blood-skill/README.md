# Blood skill integration

`modules/blood-skill` installs the upstream Blood skill and a `/blood` command.

## Vendored skill

The files under `files/skills/blood/` are an unmodified snapshot of the upstream
skill directory:

- Source: https://github.com/anomalyco/blood
- Upstream path: `skills/blood/`
- Commit: `363cc03982c7deeea1762f1138e71161fd78a76b`
- Snapshot date: 2026-12-31
- License: MIT (see [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md))

The module manifest and `/blood` command are local OpenCode integration files.

## Using the integration

Install the `blood` preset:

```bash
opencode-kit install blood
```

Then use `/blood` in OpenCode or reference `.blood` files, `package.blood`, or
Blood diagnostics in a prompt. See [`docs/blood.md`](../../docs/blood.md) for the
full quickstart and toolchain setup.

## Refreshing the snapshot

1. Pick an upstream `anomalyco/blood` commit and update the commit above.
2. Replace `files/skills/blood/` with `skills/blood/` from that commit.
3. Update `THIRD_PARTY_NOTICES.md` if the upstream license or copyright changes.
4. Run the Go test suite.

Keep this README and the module manifest outside `files/` so OpenCode only
discovers the skill directory under `files/skills/`.
