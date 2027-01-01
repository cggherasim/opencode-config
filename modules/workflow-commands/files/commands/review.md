---
description: Review current changes for correctness, regressions, missing tests, and maintainability
agent: code-reviewer
---

Review the target: $ARGUMENTS

If the target above is empty, review the current working tree diff and the
relevant surrounding code. Focus on concrete correctness, regression,
test-coverage, and maintainability issues. Report findings in severity order
with file and line references, concrete failure scenarios, and the smallest
reasonable fix. Do not modify files.
