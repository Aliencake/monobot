# ADR 0005: Git-hook deployment to Debian systemd

- Status: accepted
- Date: 2026-11-26

## Context

The application will run on a Debian VPS. The requested workflow uses Git hooks rather than an external CI/CD platform, plus a local pre-commit lint/build check.

## Decision

Track a `.githooks/pre-commit` that exports the staged index and checks formatting, lints, runs race-enabled tests, and builds that exact content. Provide a bare-repository `post-receive` template that serializes pushes, deploys only `main`, and builds a clean `git archive`: test/build, online SQLite backup, stop the writer, `-migrate-only`, atomic release activation, then narrowly authorized systemd start. Store secrets and state outside Git and require an explicit absolute production database path.

## Consequences

Hook code is trusted executable code and must be reviewed before installation. Filesystem and service stop/start permissions need deliberate VPS setup. Build/backup failures leave the running release untouched; migration failures leave the old release selected and service stopped for schema-aware recovery. Enabling hooks or changing the VPS remains an explicit user-approved operation.
