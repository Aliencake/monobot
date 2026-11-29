---
name: Debian Git-hook deployment
description: Use when editing pre-commit/commit-msg/post-receive hooks, systemd configuration, SQLite backups, migrations during deployment, or Debian operations documentation.
---

Read `../../../docs/deployment.md`, `../../../docs/security.md`, and ADR `../../../docs/decisions/0005-git-hook-systemd-deployment.md`.

## Workflow

1. Distinguish tracked templates from installed hooks/system configuration. Do not enable hooks or write outside the repository without explicit user approval.
2. Keep pre-commit checks strict and run them against a temporary export of the staged index: formatting, lint, and build. Missing tools fail loudly. The commit-msg hook runs project-local commitlint (conventional commits, ADR 0010) and fails loudly when `npm ci` has not installed it; Node.js is never required on the VPS.
3. Deploy only the intended `main` ref and never deploy deletion. Post-receive cannot undo deletion; use pre-receive if deletion must actually be rejected.
4. Serialize the whole deployment with `flock` and build a clean `git archive` of the exact commit as a non-root user. Never use a shared dirty worktree.
5. Load only the trusted protected environment file without printing it; require an explicit absolute production `DATABASE_PATH`.
6. Back up SQLite online with a private umask before migrations; never plain-copy a live WAL database.
7. Stop the sole application writer before `-migrate-only`. A migration failure must leave the old release selected and service stopped for schema-aware recovery, not blindly restart old code.
8. Activate the release atomically, then start and verify systemd. Return nonzero on every failed critical step without masking errors.
9. Validate shell syntax with `bash -n`, review permissions/quoting, test concurrent pushes, and update rollback instructions for schema compatibility.

Never run builds as root, grant broad sudo, put secrets in the unit/repository, or claim that binary rollback reverses a migration. Test the deployment lifecycle outside production before relying on it.
