---
description: Reproduce and systematically debug a bug or failing test
agent: build
---

Investigate the issue: $ARGUMENTS

If no issue is given, inspect the current failures or working tree changes.
Use the systematic-debugging skill when available. Reproduce the failure, gather
evidence, isolate the root cause, add or update a regression test, apply the
smallest correct fix, and rerun the relevant checks. Do not weaken tests, guess
at fixes, or expand scope beyond the bug.
