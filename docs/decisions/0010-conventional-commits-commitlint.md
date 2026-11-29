# ADR 0010: Conventional commits with a local commitlint hook

- Status: accepted
- Date: 2026-11-29

## Context

The user requested commitlint for commit-message validation. The canonical implementation is the Node.js `@commitlint/cli`; the repository is otherwise Go-only, so the dependency must not leak into builds or deployment.

## Decision

Track `.githooks/commit-msg`, which runs the project-local commitlint against `commitlint.config.js` (`@commitlint/config-conventional`). `@commitlint/cli` and `@commitlint/config-conventional` are exact-pinned development dependencies in `package.json` with a committed `package-lock.json`; install with `npm ci`. `node_modules/` is Git-ignored and never required on the VPS. The hook fails loudly when commitlint is missing. Enabling `core.hooksPath` still requires explicit user approval, and no Git configuration was changed by this decision.
