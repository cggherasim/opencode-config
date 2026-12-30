# Contributing

## Development setup

Requires Node.js 22 or newer.

```bash
npm ci
npm run typecheck
npm test
```

`npm test` builds `src/` to `dist/` and runs the test suite with Node's test
runner. Tests use temporary XDG directories and do not touch your real OpenCode
configuration.

## Adding or changing components

1. Add or update files under `components/<id>/`.
2. Keep `component.json` `name` aligned with the directory name.
3. Use config fragments for JSON/JSONC changes and `files/` for file overlays.
4. Add or update tests in `tests/` when behaviour or shipped content changes.
5. Run `npm run typecheck && npm test`.

## Updating skill overrides

Overrides live in `components/skills-overrides/files/skills/`. After running
`npx skills update` to refresh upstream copies in `~/.agents/skills`:

```bash
npm run build
node dist/cli.js drift
```

If drift is reported, merge the upstream changes into the override directory,
update `components/skills-overrides/README.md` if local changes changed, run the
tests, then record the new baseline:

```bash
node dist/cli.js drift --record
```

Do not edit `snapshotFiles` in the manifest by hand.

## Releases

- Update the version in `package.json` and `package-lock.json`.
- Commit the change and push a matching `vX.Y.Z` tag.
- The release workflow runs typecheck and tests, publishes to npm with
  provenance, and creates a GitHub release.

Publishing and tagging are maintainer actions and require repository secrets.

## Pull requests

Keep changes focused and describe:

- what changed and why;
- validation performed;
- any compatibility, security, or cost implications.

Never include credentials, tokens, cookies, private URLs, or personal data in
issues, pull requests, tests, or fixtures.
