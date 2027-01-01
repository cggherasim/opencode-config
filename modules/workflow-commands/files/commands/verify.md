---
description: Run repository-required validation for current changes
agent: build
---

Identify and run the repository-required validation for $ARGUMENTS or, if no
target is given, for the current changes. Use project instructions, package
metadata, lockfiles, and CI configuration to choose commands. Run the narrowest
relevant checks first, then required tests, builds, and static analysis. Report
each command and its outcome, distinguish executed checks from remaining gaps,
and do not claim success without fresh output.
