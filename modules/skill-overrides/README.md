# Skill overrides

These are snapshot copies of third-party skills with local OpenCode
adaptations. They live under `modules/skill-overrides/files/skills/`; when
the modules are installed, the CLI links the resolved `skills/` directory as
`~/.config/opencode/skills`, which takes precedence over the upstream copies in
`~/.agents/skills`.

Captured: 2027-01-01

| Skill | Upstream source | Upstream path | Local changes |
| --- | --- | --- | --- |
| `brainstorming` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/brainstorming` | OpenCode tiered workflow and subagent prompt; plain skill IDs. |
| `dispatching-parallel-agents` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/dispatching-parallel-agents` | OpenCode implementer examples; plain skill IDs. |
| `executing-plans` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/executing-plans` | OpenCode subagent guidance and tool-reference note; plain skill IDs. |
| `finishing-a-development-branch` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/finishing-a-development-branch` | None; copied from upstream. |
| `receiving-code-review` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/receiving-code-review` | None; copied from upstream. |
| `requesting-code-review` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/requesting-code-review` | OpenCode code-reviewer dispatch guidance and template label. |
| `session-handoff` | [softaworks/agent-toolkit](https://github.com/softaworks/agent-toolkit) | `skills/session-handoff` | Shortened description; `.opencode/handoffs` paths in docs and scripts. |
| `subagent-driven-development` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/subagent-driven-development` | OpenCode implementer/code-reviewer agents; inline fallback; plain skill IDs. |
| `systematic-debugging` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/systematic-debugging` | Plain skill IDs only. |
| `test-driven-development` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/test-driven-development` | Plain skill IDs only. |
| `using-git-worktrees` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/using-git-worktrees` | OpenCode native worktree tool guidance. |
| `using-superpowers` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/using-superpowers` | OpenCode platform reference, softened trigger, plain skill IDs. |
| `verification-before-completion` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/verification-before-completion` | None; copied from upstream. |
| `writing-plans` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/writing-plans` | Plain skill IDs; OpenCode explore reviewer template. |
| `writing-skills` | [obra/superpowers](https://github.com/obra/superpowers) | `skills/writing-skills` | OpenCode skill paths and tool reference; plain skill IDs. |

## Updating overrides

1. Run `npx skills update` to update the upstream copies in `~/.agents/skills`.
2. From the repository checkout, run:
   ```bash
   go run ./cmd/opencode-kit drift
   ```
3. If drift is reported, merge the upstream change into the matching
   `modules/skill-overrides/files/skills/<id>/` directory and rerun the Go
   test suite.
4. Record the new baseline:
   ```bash
   go run ./cmd/opencode-kit drift --record
   ```

Do not edit `snapshotFiles` in `modules/skill-overrides/manifest.json` by
hand. Keep documentation and manifests outside the resolved `skills/` directory
so OpenCode does not treat them as flat root-level skills.
