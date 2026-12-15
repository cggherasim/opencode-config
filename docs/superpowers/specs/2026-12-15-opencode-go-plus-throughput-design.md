# OpenCode Go Plus Throughput Configuration

Date: 2026-12-15
Status: Approved design, pending written-spec review

## Goal

I will update the user's global OpenCode configuration to balance response speed, coding quality, and Go Plus allowance consumption. I will preserve the existing security rules, agent behavior, watcher rules, MCP behavior, and uncommitted user work.

The user has an OpenCode Go Plus subscription and permits contributor models. The approved model routing does not require contributor endpoints.

## Current findings

- `/home/dreaku/.config/opencode/opencode.json` links to `/home/dreaku/.config/opencode-config/opencode/opencode.json`.
- The configured default, `opencode-go/kimi-k2.7-code`, does not appear in the user's available OpenCode Go catalog.
- The file uses supported V1 syntax alongside fields that V2 ignores.
- V2 ignores top-level `subagent_depth` and `compaction.prune`.
- V2 accepts the `lsp` setting but does not run language servers or expose LSP tools.
- The working tree already contains uncommitted changes to `opencode/opencode.json`. I will preserve those changes and will not commit them with the design document.

## Sources

I checked these OpenCode V2 sources on 2026-12-15:

- https://opencode.ai/docs/config/
- https://opencode.ai/docs/models/
- https://opencode.ai/docs/agents/
- https://opencode.ai/docs/compaction/
- https://opencode.ai/docs/warming/
- https://opencode.ai/docs/providers/
- https://opencode.ai/docs/migrate-v1/
- https://opencode.ai/docs/console/go/
- https://opencode.ai/inference/go/v1/models

## Model routing

| Agent or purpose | Model reference | Go Plus monthly allowance |
| --- | --- | ---: |
| Root default | `opencode-go/deepseek-v4.1-flash` | $200 |
| `build` | `opencode-go/deepseek-v4.1-flash#high` | $200 |
| `deep-build` | `opencode-go/kimi-k3.1-pro#high` | $120 |
| `plan` | `opencode-go/step-5#medium` | $180 |
| `explore` | `opencode-go/glm-5.3-flash#low` | $180 |
| `scout` | `opencode-go/glm-5.3-flash#low` | $180 |
| `title` | `opencode-go/glm-5.3-flash#low` | $180 |
| `compaction` | `opencode-go/glm-5.3-flash#high` | $180 |
| `code-reviewer` | `opencode-go/deepseek-v4-pro#high` | $60 |
| `security-reviewer` | `opencode-go/glm-5.4#high` | $60 |

V2 does not retain a variant on the root `model` setting. I will keep the root reference variant-free and set `#high` on the `build` agent.

DeepSeek V4.1 Flash has a 2x price multiplier on weekdays from 01:00 to 04:00 UTC and from 06:00 to 10:00 UTC. DeepSeek V4 Pro uses the same schedule. I will not add automatic time-based routing because the V2 documentation does not provide that feature.

The Go documentation requires the workspace's Global region setting for DeepSeek V4.1 Flash and V4 Pro. I will not change workspace privacy settings. If the workspace blocks either configured DeepSeek model, I will stop and ask the user before choosing a substitute.

## Throughput settings

I will keep automatic compaction and background compaction enabled. I will preserve the current 12,000-token compaction buffer as `compaction.buffer: 12000` and leave the retained-context token budget at the V2 default.

I will route compaction summaries to `opencode-go/glm-5.3-flash#high`. If OpenCode cannot resolve that model, its documented fallback uses the session model.

I will leave session warming disabled. Warming sends real provider requests that can consume tokens, allowance, and rate limits.

I will move `subagent_depth: 1` to `experimental.subagent_depth: 1` so V2 applies the intended limit.

## Native V2 conversion

I will convert `opencode/opencode.json` without changing unrelated behavior:

- Replace `small_model` with `agents.title.model`.
- Replace `autoupdate` with `update: "notify"`.
- Replace `snapshot` with `snapshots`.
- Replace singular `agent` with `agents`.
- Within each agent, replace `prompt` with `system`, `disable` with `disabled`, and V1 `permission` maps with ordered V2 `permissions` arrays.
- Replace top-level `permission` with an ordered `permissions` array, preserving rule order and the last-match-wins behavior.
- Move the Playwright server under `mcp.servers` and replace `enabled: true` with `disabled: false`.
- Replace `compaction.reserved` with `compaction.buffer` and remove the ignored `compaction.prune` field.
- Remove the unsupported `lsp` configuration field.
- Move the subagent depth setting under `experimental`.

I will convert the frontmatter in these files to native V2 permissions arrays:

- `opencode/agents/code-reviewer.md`
- `opencode/agents/security-reviewer.md`

I will preserve their Markdown instructions, descriptions, and modes, plus their effective step limits and permissions after merging file-based and JSON-based definitions.

I will not change `cli.json`, watcher patterns, shell permissions, external-directory permissions, package versions, or Playwright launch arguments.

## Error handling

I will stop if JSON parsing fails, V2 normalization reports an unsupported setting that I expected to work, an agent disappears, or a configured model or variant cannot resolve. I will not weaken permissions to resolve a validation failure.

If a DeepSeek model fails because of workspace region policy, I will report the restriction and ask before changing the design. If a live smoke test fails for another reason, I will report the error rather than claiming that the configuration works.

## Validation

I will use these checks after editing:

1. Parse `opencode/opencode.json` as JSON.
2. Run `git diff --check` for whitespace errors.
3. Run `opencode debug config` and inspect the normalized configuration.
4. Run `opencode debug agents` and confirm the expected agents, models, variants, modes, and step limits.
5. Check every configured model and variant against the available OpenCode Go catalog.
6. Inspect the final diff for unintended permission, privacy, MCP, watcher, or instruction changes.
7. Confirm that the source no longer contains the ignored top-level `subagent_depth`, `compaction.prune`, or top-level `lsp` setting.

I will not run live model benchmarks in the initial validation because they consume Go Plus allowance. I can offer a separate benchmark after the configuration passes local validation.

## Success criteria

- OpenCode loads the configuration without unexpected V2 migration warnings.
- The default build agent resolves to DeepSeek V4.1 Flash with the `high` variant.
- The escalation, planning, lightweight, title, compaction, and reviewer agents resolve to the approved models and variants.
- Automatic and background compaction remain enabled, with the existing 12,000-token buffer.
- Warming remains disabled.
- Existing permission effects and user instructions remain intact.
- The final report identifies every changed file and any validation that remains for the user.
