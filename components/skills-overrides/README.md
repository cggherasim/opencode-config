# Skill overrides

These are snapshot copies of third-party skills with local OpenCode
adaptations. They live under `components/skills-overrides/files/skills/`; when
the profile is installed, the CLI links the resolved `skills/` directory as
`~/.config/opencode/skills`, which takes precedence over the upstream copies in
`~/.agents/skills`.

Captured: 2026-12-30

| Skill | Upstream source | Upstream path | Local changes |
| --- | --- | --- | --- |
| `brainstorming` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/brainstorming` | OpenCode tiered workflow and subagent prompt; plain skill IDs. |
| `dispatching-parallel-agents` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/dispatching-parallel-agents` | OpenCode implementer examples; plain skill IDs. |
| `executing-plans` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/executing-plans` | OpenCode subagent guidance and tool-reference note; plain skill IDs. |
| `requesting-code-review` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/requesting-code-review` | OpenCode code-reviewer dispatch guidance and template label. |
| `session-handoff` | [softaworks/agent-toolkit](https://github.com/softaworks/agent-toolkit) | `skills/session-handoff` | Shortened description; `.opencode/handoffs` paths in docs and scripts. |
| `subagent-driven-development` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/subagent-driven-development` | OpenCode implementer/code-reviewer agents; inline fallback; plain skill IDs. |
| `systematic-debugging` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/systematic-debugging` | Plain skill IDs only. |
| `test-driven-development` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/test-driven-development` | Plain skill IDs only. |
| `using-git-worktrees` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/using-git-worktrees` | OpenCode native worktree tool guidance. |
| `using-superpowers` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/using-superpowers` | OpenCode platform reference, softened trigger, plain skill IDs. |
| `writing-plans` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/writing-plans` | Plain skill IDs; OpenCode explore reviewer template. |

## Updating overrides

1. Run `npx skills update` to update the upstream copies in `~/.agents/skills`.
2. Run `opencode-kit drift` (or `npm run check:drift` for maintainers) from the repository root.
3. If drift is reported, merge the upstream change into the matching
<<<<<<<< HEAD:components/skills-overrides/README.md
   `components/skills-overrides/files/skills/<id>/` directory and rerun the test suite.
4. Run `opencode-kit drift --record` to update `components/skills-overrides/manifest.json`
   with the new upstream baseline hashes.
========
   `opencode/skills/<id>/` directory and rerun the installer tests.
4. Run `python3 scripts/check-skill-drift.py --record` to update
   `opencode/skill-overrides/manifest.json` with the new upstream baseline
   hashes.
>>>>>>>> origin/main:opencode/skill-overrides/README.md

Do not edit `snapshotFiles` in `manifest.json` by hand. Keep documentation and
manifests outside `opencode/skills/` so OpenCode does not treat them as
flat root-level skills.
