# OpenCode Tool Mapping

OpenCode exposes tools under different names than Claude Code. Use the
equivalent available in the current session. If a tool is unavailable, use
the shell fallback or ask the user.

| Skill instruction | OpenCode equivalent |
| --- | --- |
| Load a skill by `superpowers:name` | Call `skill` with the exact ID, for example `skill({ id: "brainstorming" })`. OpenCode skill IDs have no `superpowers:` prefix. |
| `TodoWrite` / task list | Use `todowrite` when the session exposes it. Otherwise keep a Markdown checklist in the plan or reply. Do not assume a todo tool exists. |
| `Task` / `Subagent (general-purpose):` | Use the `subagent` tool with a configured agent such as `explore`, `scout`, `implementer`, `code-reviewer`, or `security-reviewer`. Fill `agent`, `description`, and a self-contained `prompt`. Follow up with the returned `sessionID` if needed. |
| `Read` / `Write` / `Edit` | Use `read`, `write`, and `edit`. Use `glob` and `grep` for search. |
| `Bash` | Use `shell`. |
| `AskUserQuestion` | Use `question`. |
| `WebFetch` / `WebSearch` | Use `webfetch` and `websearch`. |
| `EnterWorktree` / `WorktreeCreate` | Prefer OpenCode's worktree tools when the session exposes them (`tools.opencode.worktree_create`, `worktree_list`, and `worktree_remove` in Code Mode). Otherwise use the `git worktree` fallback. Ask for consent when the skill requires it. |
| Parallel subagent dispatch | Call the `subagent` tool once per independent task in the same assistant turn. Never run write-capable implementers in parallel on the same working tree. |
| Prompt templates | When a template says `Subagent (agent):`, choose the closest allowed OpenCode agent: `explore` or `scout` for research, `implementer` for implementation, `code-reviewer` or `security-reviewer` for review. If the required agent is not available, stop and report it rather than inventing an agent name. |

## Notes

- OpenCode skill IDs are the directory names, such as `brainstorming`,
  `writing-plans`, and `systematic-debugging`.
- Configuration permissions can restrict which subagents an agent may invoke.
  Check the allowed agents before dispatching; if implementation subagents are
  unavailable, execute the task inline with `executing-plans`.
- OpenCode has a shared background service. Configuration changes may require
  `opencode service restart` to take effect; the `/reload` UI command does not
  reliably reload configured models.
