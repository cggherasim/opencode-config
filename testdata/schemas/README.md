# OpenCode schema snapshots

These files are local snapshots used by the test suite to validate built-in
module and preset configurations without network access:

- `opencode-config.json` — snapshot of https://opencode.ai/config.json
- `models-dev.json` — snapshot of https://models.dev/model-schema.json

Snapshot date: 2027-01-01.

Refresh both files together when updating the compatibility baseline, then run
`go test ./...`. If the OpenCode schema changes incompatibly, update the
built-in modules/presets or document the compatibility change before release.
