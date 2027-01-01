# Contributing

## Development setup

Requires Go 1.26.12 or newer.

```bash
gofmt -w .
go mod verify
go mod tidy -diff
go vet ./...
go test ./...
go build ./...
govulncheck ./...
shellcheck install.sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish
```

`govulncheck` is available with
`go install golang.org/x/vuln/cmd/govulncheck@v1.11.0`. Tests use temporary XDG
directories and do not touch your real OpenCode configuration. The test suite
also exercises `install.sh` against a local HTTP release fixture, including
checksum verification and the `wget` fallback.

## Adding or changing modules and presets

1. Add or update files under `modules/<id>/`.
2. Keep `module.json` `name` aligned with the directory name.
3. Use config fragments (`config.json` or `config.jsonc`) for configuration
   changes and `files/` for file overlays.
4. Scripts with a `#!` shebang are installed executable; other files are `0644`.
5. Add or update flat presets under `presets/<id>.json` when a module should be
   included in a shortcut. Keep the `all` preset covering every built-in module.
6. Add or update tests under `internal/...` when behaviour or shipped content
   changes.
7. Run `gofmt -w .`, `go vet ./...`, and `go test ./...`.

## Updating skill overrides

Overrides live in `modules/skill-overrides/files/skills/`. After running
`npx skills update` to refresh upstream copies in `~/.agents/skills`, run from
the repository checkout:

```bash
go run ./cmd/opencode-kit drift
```

If drift is reported, merge the upstream changes into the override directory,
update `modules/skill-overrides/README.md` if local changes changed, run the
tests, then record the new baseline:

```bash
go run ./cmd/opencode-kit drift --record
```

Do not edit `snapshotFiles` in the manifest by hand.

## Updating curated skill packs

`frontend-skills`, `aws-skills`, and `authoring-skills` contain snapshots from
upstream repositories listed in each module's `README.md`. When refreshing one:

1. Update the copied skill directories under `modules/<pack>/files/skills/`.
2. Update the source commits, snapshot date, and license notes in the module
   README.
3. Update `THIRD_PARTY_NOTICES.md` if a license or attribution changes.
4. Run `go test ./...`.

## Updating OpenCode schema snapshots

The compatibility test suite uses checked-in schema snapshots under
`testdata/schemas/`:

- `opencode-config.json` from `https://opencode.ai/config.json`
- `models-dev.json` from `https://models.dev/model-schema.json`

Refresh both snapshots together, update the snapshot date in
`testdata/schemas/README.md`, then run `go test ./...`. If a built-in preset no
longer validates, update the affected module config or document the OpenCode
compatibility change before releasing.

## Releases

Releases are built and published by GoReleaser from `v*` tags.

One-time repository setup:

1. Create `cggherasim/homebrew-tap`.
2. Create `cggherasim/scoop-bucket`.
3. Add repository secrets:
   - `HOMEBREW_TAP_TOKEN` with write access to `homebrew-tap`
   - `SCOOP_BUCKET_TOKEN` with write access to `scoop-bucket`

Tag and push from a commit on `main`:

```bash
# Replace vX.Y.Z with the release tag
git tag vX.Y.Z
git push origin vX.Y.Z
```

The version comes from the Git tag via GoReleaser ldflags; no source version
constant needs to be edited. Local builds report `dev` unless built with an
explicit ldflags version or installed with `go install ...@vX.Y.Z`.

The release workflow:

- validates the `vMAJOR.MINOR.PATCH` tag format and that the tag points to a commit on `main`
- runs formatting, module verification, `go vet`, and `go test -race ./...`
- builds cross-platform archives and `.deb`/`.rpm`/`.apk` packages with checksums
- publishes a GitHub Release with grouped changelog entries and install instructions
- updates the Homebrew tap cask and Scoop manifest
- attests build provenance for release artifacts
- verifies published checksums, the archive binary, `install.sh`, and `go install`

The GoReleaser binary is deliberately pinned to a known-good version in both
`.github/workflows/ci.yml` and `.github/workflows/release.yml`. When upgrading
it, update both files together and run `goreleaser check` plus a snapshot
release locally.

For releases with breaking changes, edit the published release notes to add
upgrade or migration instructions.

Publishing to additional channels such as Winget, AUR, or Chocolatey is a
manual follow-up and requires the relevant external submission process.

## Pull requests

Keep changes focused and describe:

- what changed and why;
- validation performed;
- any compatibility, security, or cost implications.

Never include credentials, tokens, cookies, private URLs, or personal data in
issues, pull requests, tests, fixtures, or release configuration.
