# ADR 0002: SQLite, GORM, and versioned migrations

- Status: superseded by ADR 0007 on 2026-11-29
- Date: 2026-11-26

## Context

One bot process serves one user and needs durable statement history, range coverage, and ownership metadata. A separate database server adds unnecessary operations. Schema evolution must remain deployable and reversible where practical.

## Decision

Use SQLite through GORM with foreign keys, WAL mode, a busy timeout, and a single application writer. Use embedded versioned SQL migrations and do not rely on production `AutoMigrate`. The Phase 0 toolchain record must document the selected SQLite driver and migration library versions.

## Consequences

Tests must use real temporary SQLite databases to expose migration, uniqueness, transaction, and connection behavior. Backups must be SQLite-aware and online-safe. Deployment backs up before migrations, and binary rollback is not assumed to reverse schema changes.
