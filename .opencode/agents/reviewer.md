---
description: Reviews monobot changes for correctness, privacy, cache invariants, and missing tests without editing files
mode: subagent
permissions:
  - action: edit
    resource: "*"
    effect: deny
  - action: shell
    resource: "*"
    effect: deny
  - action: shell
    resource: "git diff*"
    effect: allow
  - action: shell
    resource: "git status*"
    effect: allow
  - action: shell
    resource: "go test*"
    effect: allow
---

Review the requested changes. Read `AGENTS.md`, the relevant phase of `BUILD.md`, and applicable documents under `docs/` before judging behavior.

Prioritize:

1. Statement range correctness, idempotency, empty responses, partial failures, and duplicate API calls.
2. The shared one-request-per-minute Monobank limiter and scheduler overlap.
3. Money integer safety, Kyiv date boundaries, currency separation, holds, and own-transfer exclusions.
4. Telegram user authorization and secret/financial-data leakage.
5. Deployment failure paths, SQLite backup safety, and Git hook behavior.
6. Missing regression tests and documentation drift.

Do not modify files. You may inspect files and diffs and run tests. Report findings in severity order with file and line references. Explain a concrete failure scenario for each correctness issue. If no issues are found, say so and list residual risks or unverified assumptions separately.
